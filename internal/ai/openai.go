package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/quietseek/markgo/internal/acp"
	"github.com/quietseek/markgo/internal/settings"
)

const (
	maxToolRounds   = 6
	maxContextChars = 120_000
)

type openAIToolFn struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func openAIDocTools() []map[string]any {
	return []map[string]any{
		{
			"type": "function",
			"function": map[string]any{
				"name":        "read_document",
				"description": "读取当前正在编辑的 Markdown 文档最新内容，或读取工作区中指定路径的文档。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "可选。留空则读取当前编辑器中的文档。",
						},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        "edit_document",
				"description": "对当前文档进行精准局部替换。修改不会直接覆盖文件，而是展示给用户逐处审阅确认。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"old_text": map[string]any{
							"type":        "string",
							"description": "文档中需要被替换的原文片段（须与文档内容精确匹配）。",
						},
						"new_text": map[string]any{
							"type":        "string",
							"description": "替换后的新文本。",
						},
					},
					"required": []string{"old_text", "new_text"},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        "write_document",
				"description": "提出完整重写当前文档的修改建议。修改会展示给用户逐处审阅确认后才会生效。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"content": map[string]any{
							"type":        "string",
							"description": "修改后的完整 Markdown 文档内容。",
						},
					},
					"required": []string{"content"},
				},
			},
		},
	}
}

func buildChatSystemPrompt(docPath string, withTools bool) string {
	lines := []string{
		"你是 MarkGo 编辑器内置的 AI 写作助手，使用用户的语言回答，保持 Markdown 格式清晰规范。",
	}
	if docPath != "" {
		lines = append(lines, "当前文档路径："+docPath)
	}
	if withTools {
		lines = append(lines,
			"当用户明确要求修改、润色、重写或编辑当前文档时，请优先使用 edit_document（局部修改）或 write_document（大范围重写）工具提交修改建议；系统会以差异审阅形式交由用户确认。",
			"仅当用户是在提问、讨论或头脑风暴时，直接文本回复即可，不要随意调用写工具。",
		)
	}
	return strings.Join(lines, "\n")
}

func (m *Manager) promptOpenAI(p *settings.AgentProfile, input acp.PromptInput) (string, error) {
	if err := validateOpenAIProfile(p); err != nil {
		m.host.Emit(acp.Event{Type: "status", Status: string(acp.StatusError), Error: err.Error()})
		return "", err
	}
	m.host.Emit(acp.Event{
		Type:   "status",
		Status: string(acp.StatusReady),
		Info: &acp.AgentInfo{
			Name:        p.Name,
			Version:     strings.TrimSpace(p.Model),
			LoadSession: true,
		},
	})
	channel := input.Channel
	if channel == "" {
		channel = "chat"
	}

	// 准备会话 ID（chat 频道绑定到 conversationId，方便持久化历史）
	sessionID := input.SessionID
	if channel == "chat" {
		if sessionID == "" && input.ConversationID != "" {
			sessionID = "openai:" + input.ConversationID
		}
		if sessionID == "" {
			sessionID = m.nextID("openai")
		}
		if input.SessionCreated != nil && input.SessionID == "" {
			if err := input.SessionCreated(sessionID); err != nil {
				return "", err
			}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	if prev := m.cancels[channel]; prev != nil {
		prev()
	}
	m.cancels[channel] = cancel
	if channel == "chat" && input.Fresh {
		delete(m.sessions, sessionID)
	}
	var historyMsgs []chatMsg
	if channel == "chat" {
		historyMsgs = append(historyMsgs, m.sessions[sessionID]...)
	}
	m.mu.Unlock()

	defer func() {
		cancel()
		m.mu.Lock()
		delete(m.cancels, channel)
		m.mu.Unlock()
	}()

	// 若内存会话为空但历史库有记录（如刷新页面后继续对话），先补载
	if channel == "chat" && !input.Fresh && len(historyMsgs) == 0 && input.ConversationID != "" && m.host.History != nil {
		if store, err := m.host.History(); err == nil {
			if saved, err := store.Messages(input.ConversationID); err == nil {
				for _, msg := range saved {
					historyMsgs = append(historyMsgs, chatMsg{Role: msg.Role, Content: msg.Content})
				}
			}
		}
	}

	userContent := buildUserPrompt(input)
	withTools := channel == "chat" && p.ToolsEnabled() && input.DocPath != ""

	msgs := make([]chatMsg, 0, len(historyMsgs)+2)
	if channel == "chat" {
		msgs = append(msgs, chatMsg{Role: "system", Content: buildChatSystemPrompt(input.DocPath, withTools)})
	}
	msgs = append(msgs, historyMsgs...)
	msgs = append(msgs, chatMsg{Role: "user", Content: userContent})

	// 记录当前文档最新内容供工具读取
	if input.DocPath != "" && input.DocContent != nil {
		m.SetActiveDoc(&input.DocPath, *input.DocContent)
	}

	// 持久化本轮用户消息（仅保存干净的用户输入，避免把全文上下文重复写进历史展示）
	if channel == "chat" && input.ConversationID != "" && m.host.History != nil {
		if store, err := m.host.History(); err == nil {
			_ = store.AppendMessage(input.ConversationID, "user", input.Text, "", input.Selection)
		}
	}

	var tools []map[string]any
	if withTools {
		tools = openAIDocTools()
	}

	var finalText strings.Builder
	var finalThought strings.Builder

	log.Printf("[AI] prompt start model=%s baseUrl=%s channel=%s tools=%v msgs=%d",
		strings.TrimSpace(p.Model), effectiveBaseURL(p.BaseURL), channel, withTools, len(msgs))

	for round := 0; round < maxToolRounds; round++ {
		roundStart := time.Now()
		roundText, roundThought, toolCalls, stopReason, err := m.streamOpenAIRound(ctx, p, channel, msgs, tools)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				log.Printf("[AI] prompt cancelled round=%d duration=%dms", round+1, time.Since(roundStart).Milliseconds())
				m.host.Emit(acp.Event{Type: "done", Channel: channel, StopReason: "cancelled"})
				return "cancelled", nil
			}
			log.Printf("[AI] prompt error round=%d model=%s duration=%dms err=%v",
				round+1, strings.TrimSpace(p.Model), time.Since(roundStart).Milliseconds(), err)
			m.host.Emit(acp.Event{Type: "error", Channel: channel, Error: err.Error()})
			return "", err
		}
		log.Printf("[AI] round=%d done duration=%dms text_len=%d thought_len=%d tool_calls=%d finish=%s",
			round+1, time.Since(roundStart).Milliseconds(), len(roundText), len(roundThought), len(toolCalls), stopReason)
		finalText.WriteString(roundText)
		finalThought.WriteString(roundThought)

		if len(toolCalls) == 0 {
			m.saveTurn(channel, sessionID, input.ConversationID, input.Text, finalText.String(), finalThought.String())
			m.host.Emit(acp.Event{Type: "done", Channel: channel, StopReason: normalizeStopReason(stopReason)})
			return normalizeStopReason(stopReason), nil
		}

		// 把带 tool_calls 的 assistant 消息加入上下文，逐个执行工具并回传结果
		msgs = append(msgs, chatMsg{
			Role:      "assistant",
			Content:   roundText,
			ToolCalls: toolCalls,
		})

		for _, tc := range toolCalls {
			toolResult := m.executeDocTool(ctx, channel, input.DocPath, tc)
			msgs = append(msgs, chatMsg{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    toolResult,
			})
		}
	}

	m.saveTurn(channel, sessionID, input.ConversationID, input.Text, finalText.String(), finalThought.String())
	m.host.Emit(acp.Event{Type: "done", Channel: channel, StopReason: "end_turn"})
	return "end_turn", nil
}

func (m *Manager) saveTurn(channel, sessionID, conversationID, userText, assistantText, thoughtText string) {
	if channel != "chat" {
		return
	}
	m.mu.Lock()
	m.sessions[sessionID] = append(m.sessions[sessionID],
		chatMsg{Role: "user", Content: userText},
		chatMsg{Role: "assistant", Content: assistantText},
	)
	m.mu.Unlock()
	if conversationID != "" && m.host.History != nil {
		if store, err := m.host.History(); err == nil {
			_ = store.AppendMessage(conversationID, "assistant", assistantText, thoughtText, "")
		}
	}
}

func buildUserPrompt(input acp.PromptInput) string {
	var parts []string
	if input.Channel == "chat" && input.DocPath != "" && input.DocContent != nil {
		doc := *input.DocContent
		if len([]rune(doc)) <= maxContextChars {
			parts = append(parts, fmt.Sprintf("当前文档 %s 的最新内容：\n\n````markdown\n%s\n````", input.DocPath, doc))
		} else {
			parts = append(parts, fmt.Sprintf("当前文档 %s 较长，如需查看请调用 read_document 工具。", input.DocPath))
		}
	}
	if strings.TrimSpace(input.Selection) != "" {
		parts = append(parts, fmt.Sprintf("用户选中的文本：\n\"\"\"\n%s\n\"\"\"", input.Selection))
	}
	parts = append(parts, input.Text)
	return strings.Join(parts, "\n\n")
}

func (m *Manager) streamOpenAIRound(
	ctx context.Context,
	p *settings.AgentProfile,
	channel string,
	msgs []chatMsg,
	tools []map[string]any,
) (text string, thought string, toolCalls []openAIToolFn, stopReason string, err error) {
	baseURL := effectiveBaseURL(p.BaseURL)
	endpoint := baseURL + "/chat/completions"
	if strings.HasSuffix(baseURL, "/chat/completions") {
		endpoint = baseURL
	}

	payload := map[string]any{
		"model":    strings.TrimSpace(p.Model),
		"messages": msgs,
		"stream":   true,
	}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", "", nil, "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", "", nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if key := strings.TrimSpace(p.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return "", "", nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", "", nil, "", formatHTTPError(resp.StatusCode, errBody)
	}

	var textBuf strings.Builder
	var thoughtBuf strings.Builder
	toolMap := map[int]*openAIToolFn{}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Delta        struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					Reasoning        string `json:"reasoning"`
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		for _, choice := range chunk.Choices {
			if choice.FinishReason != "" {
				stopReason = choice.FinishReason
			}
			reasoning := choice.Delta.ReasoningContent
			if reasoning == "" {
				reasoning = choice.Delta.Reasoning
			}
			if reasoning != "" {
				thoughtBuf.WriteString(reasoning)
				m.host.Emit(acp.Event{Type: "thought", Channel: channel, Text: reasoning})
			}
			if choice.Delta.Content != "" {
				textBuf.WriteString(choice.Delta.Content)
				m.host.Emit(acp.Event{Type: "message", Channel: channel, Text: choice.Delta.Content})
			}
			for _, tc := range choice.Delta.ToolCalls {
				acc, ok := toolMap[tc.Index]
				if !ok {
					acc = &openAIToolFn{Type: "function"}
					toolMap[tc.Index] = acc
				}
				if tc.ID != "" {
					acc.ID = tc.ID
				}
				if tc.Type != "" {
					acc.Type = tc.Type
				}
				if tc.Function.Name != "" {
					acc.Function.Name += tc.Function.Name
				}
				if tc.Function.Arguments != "" {
					acc.Function.Arguments += tc.Function.Arguments
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return textBuf.String(), thoughtBuf.String(), nil, stopReason, err
	}

	if len(toolMap) > 0 {
		indices := make([]int, 0, len(toolMap))
		for idx := range toolMap {
			indices = append(indices, idx)
		}
		sort.Ints(indices)
		for _, idx := range indices {
			tc := *toolMap[idx]
			if tc.ID == "" {
				tc.ID = m.nextID("call")
			}
			toolCalls = append(toolCalls, tc)
		}
	}
	return textBuf.String(), thoughtBuf.String(), toolCalls, stopReason, nil
}

func (m *Manager) executeDocTool(ctx context.Context, channel, docPath string, tc openAIToolFn) string {
	toolID := tc.ID
	if toolID == "" {
		toolID = m.nextID("tool")
	}
	emitTool := func(title, kind, status string, paths []string) {
		m.host.Emit(acp.Event{
			Type:    "tool",
			Channel: channel,
			Tool: &acp.ToolCallView{
				ID:     toolID,
				Title:  title,
				Kind:   kind,
				Status: status,
				Paths:  paths,
			},
		})
	}

	switch tc.Function.Name {
	case "read_document":
		var args struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
		target := strings.TrimSpace(args.Path)
		if target == "" {
			target = docPath
		}
		emitTool("读取文档", "read", "in_progress", []string{target})
		m.mu.Lock()
		activePath, activeContent := m.activeDocPath, m.activeDocContent
		m.mu.Unlock()
		if target == "" || target == activePath {
			emitTool("读取文档", "read", "completed", []string{activePath})
			return activeContent
		}
		content, err := m.host.ReadFile(target)
		if err != nil {
			emitTool("读取文档", "read", "failed", []string{target})
			return "读取失败：" + err.Error()
		}
		emitTool("读取文档", "read", "completed", []string{target})
		return content

	case "edit_document":
		var args struct {
			OldText string `json:"old_text"`
			NewText string `json:"new_text"`
		}
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
			return "参数解析失败：" + err.Error()
		}
		if args.OldText == "" {
			return "old_text 不能为空"
		}
		m.mu.Lock()
		target, before := m.activeDocPath, m.activeDocContent
		m.mu.Unlock()
		if target == "" {
			target = docPath
		}
		if !strings.Contains(before, args.OldText) {
			return "未在当前文档中找到匹配的 old_text，请先调用 read_document 确认最新内容。"
		}
		after := strings.Replace(before, args.OldText, args.NewText, 1)
		return m.proposeWrite(ctx, channel, toolID, "修改文档", target, before, after)

	case "write_document":
		var args struct {
			Content string `json:"content"`
		}
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
			return "参数解析失败：" + err.Error()
		}
		m.mu.Lock()
		target, before := m.activeDocPath, m.activeDocContent
		m.mu.Unlock()
		if target == "" {
			target = docPath
		}
		return m.proposeWrite(ctx, channel, toolID, "重写文档", target, before, args.Content)

	default:
		return "未知工具：" + tc.Function.Name
	}
}

func (m *Manager) proposeWrite(ctx context.Context, channel, toolID, title, target, before, after string) string {
	emitTool := func(status string) {
		m.host.Emit(acp.Event{
			Type:    "tool",
			Channel: channel,
			Tool: &acp.ToolCallView{
				ID:     toolID,
				Title:  title,
				Kind:   "edit",
				Status: status,
				Paths:  []string{target},
			},
		})
	}
	emitTool("in_progress")

	reqID := m.nextID("write")
	ch := make(chan writeDecision, 1)
	m.mu.Lock()
	m.writes[reqID] = ch
	m.mu.Unlock()

	m.host.Emit(acp.Event{
		Type:    "write",
		Channel: channel,
		Proposal: &acp.WriteProposal{
			RequestID: reqID,
			Path:      target,
			Before:    before,
			After:     after,
			Source:    "agent",
		},
	})

	log.Printf("[AI] write proposal id=%s tool=%s path=%s before_len=%d after_len=%d",
		reqID, title, target, len(before), len(after))

	select {
	case dec := <-ch:
		if !dec.accepted {
			log.Printf("[AI] write proposal id=%s rejected", reqID)
			emitTool("failed")
			return "用户拒绝了本次修改建议。"
		}
		finalContent := after
		if dec.content != nil {
			finalContent = *dec.content
		}
		m.mu.Lock()
		if m.activeDocPath == target {
			m.activeDocContent = finalContent
		}
		m.mu.Unlock()
		log.Printf("[AI] write proposal id=%s accepted final_len=%d", reqID, len(finalContent))
		emitTool("completed")
		return "用户已接受修改，文档已更新。"
	case <-ctx.Done():
		m.mu.Lock()
		delete(m.writes, reqID)
		m.mu.Unlock()
		log.Printf("[AI] write proposal id=%s cancelled", reqID)
		emitTool("failed")
		return "修改已取消。"
	}
}

func normalizeStopReason(reason string) string {
	switch reason {
	case "", "stop":
		return "end_turn"
	case "length":
		return "max_tokens"
	default:
		return reason
	}
}

func formatHTTPError(status int, body []byte) error {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && strings.TrimSpace(parsed.Error.Message) != "" {
		return fmt.Errorf("模型接口返回错误（HTTP %d）：%s", status, strings.TrimSpace(parsed.Error.Message))
	}
	text := strings.TrimSpace(string(body))
	if len(text) > 240 {
		text = text[:240] + "…"
	}
	if text == "" {
		return fmt.Errorf("模型接口返回 HTTP %d", status)
	}
	return fmt.Errorf("模型接口返回 HTTP %d：%s", status, text)
}
