package ai

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/quietseek/markgo/internal/acp"
	"github.com/quietseek/markgo/internal/history"
	"github.com/quietseek/markgo/internal/settings"
)

func TestOpenAIStreamingAndHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("unexpected auth header: %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`{"choices":[{"delta":{"reasoning_content":"思考一下"}}]}`,
			`{"choices":[{"delta":{"content":"你好，"}}]}`,
			`{"choices":[{"delta":{"content":"世界！"},"finish_reason":"stop"}]}`,
		}
		for _, c := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", c)
			if flusher != nil {
				flusher.Flush()
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	store, err := history.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("open history: %v", err)
	}
	defer store.Close()

	doc, err := store.SyncDocument("/workspace/demo.md", "# Demo\nHello")
	if err != nil {
		t.Fatalf("sync doc: %v", err)
	}
	conv, err := store.NewConversation(doc.ID, "测试对话", "openai-1", "/workspace")
	if err != nil {
		t.Fatalf("new conv: %v", err)
	}

	profile := &settings.AgentProfile{
		ID:      "openai-1",
		Name:    "Test OpenAI",
		Kind:    "openai",
		BaseURL: srv.URL + "/v1",
		APIKey:  "test-key",
		Model:   "gpt-4o-mini",
	}

	var mu sync.Mutex
	var events []acp.Event
	mgr := NewManager(Host{
		Emit:     func(e acp.Event) { mu.Lock(); events = append(events, e); mu.Unlock() },
		Profile:  func() *settings.AgentProfile { return profile },
		AllowACP: false,
		History:  func() (*history.Store, error) { return store, nil },
	})

	info, err := mgr.Start()
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if info.Name != "Test OpenAI" || !info.LoadSession {
		t.Fatalf("unexpected info: %+v", info)
	}

	docContent := "# Demo\nHello"
	var createdSession string
	stop, err := mgr.Prompt(acp.PromptInput{
		ConversationID: conv.ID,
		Channel:        "chat",
		Text:           "打个招呼",
		DocPath:        "/workspace/demo.md",
		DocContent:     &docContent,
		Fresh:          true,
		SessionCreated: func(id string) error {
			createdSession = id
			return store.SetSession(conv.ID, id)
		},
	})
	if err != nil {
		t.Fatalf("Prompt failed: %v", err)
	}
	if stop != "end_turn" {
		t.Fatalf("expected end_turn, got %q", stop)
	}
	if createdSession == "" {
		t.Fatalf("expected session id to be created")
	}

	var gotThought, gotText strings.Builder
	for _, ev := range events {
		if ev.Type == "thought" {
			gotThought.WriteString(ev.Text)
		}
		if ev.Type == "message" {
			gotText.WriteString(ev.Text)
		}
	}
	if gotThought.String() != "思考一下" {
		t.Fatalf("unexpected thought: %q", gotThought.String())
	}
	if gotText.String() != "你好，世界！" {
		t.Fatalf("unexpected text: %q", gotText.String())
	}

	// 验证历史会话可从 SQLite 恢复
	replayed, err := mgr.LoadSession("chat", createdSession, "/workspace")
	if err != nil {
		t.Fatalf("LoadSession failed: %v", err)
	}
	if len(replayed) != 3 || replayed[0].Type != "user" || replayed[1].Type != "thought" || replayed[2].Type != "message" {
		t.Fatalf("unexpected replay events: %+v", replayed)
	}
}

func TestOpenAIToolCallWriteProposal(t *testing.T) {
	round := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		round++
		w.Header().Set("Content-Type", "text/event-stream")
		if round == 1 {
			args, _ := json.Marshal(map[string]string{
				"old_text": "旧句子",
				"new_text": "新句子",
			})
			chunk := map[string]any{
				"choices": []map[string]any{{
					"delta": map[string]any{
						"tool_calls": []map[string]any{{
							"index": 0,
							"id":    "call_1",
							"type":  "function",
							"function": map[string]any{
								"name":      "edit_document",
								"arguments": string(args),
							},
						}},
					},
					"finish_reason": "tool_calls",
				}},
			}
			raw, _ := json.Marshal(chunk)
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", raw)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"已为你修改完成。\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	profile := &settings.AgentProfile{
		ID:      "openai-2",
		Name:    "Tool Model",
		Kind:    "openai",
		BaseURL: srv.URL + "/v1",
		APIKey:  "k",
		Model:   "gpt-4o",
	}

	var mgr *Manager
	proposalSeen := false
	mgr = NewManager(Host{
		Emit: func(e acp.Event) {
			if e.Type == "write" && e.Proposal != nil {
				proposalSeen = true
				if !strings.Contains(e.Proposal.After, "新句子") {
					t.Errorf("proposal after mismatch: %q", e.Proposal.After)
				}
				go mgr.ResolveWrite(e.Proposal.RequestID, true, &e.Proposal.After)
			}
		},
		Profile:  func() *settings.AgentProfile { return profile },
		AllowACP: false,
	})

	doc := "# 标题\n这是一段旧句子。"
	stop, err := mgr.Prompt(acp.PromptInput{
		Channel:    "chat",
		Text:       "把旧句子改成新句子",
		DocPath:    "/workspace/a.md",
		DocContent: &doc,
		Fresh:      true,
	})
	if err != nil {
		t.Fatalf("Prompt failed: %v", err)
	}
	if stop != "end_turn" || !proposalSeen {
		t.Fatalf("expected proposal seen and end_turn, got seen=%v stop=%q", proposalSeen, stop)
	}
}

func TestACPDisabledInWebMode(t *testing.T) {
	profile := &settings.AgentProfile{
		ID:      "claude",
		Name:    "Claude Code",
		Kind:    "acp",
		Command: "npx -y @agentclientprotocol/claude-agent-acp",
	}
	mgr := NewManager(Host{
		Profile:  func() *settings.AgentProfile { return profile },
		AllowACP: false,
	})
	if _, err := mgr.Start(); err == nil {
		t.Fatalf("expected error when AllowACP is false")
	}
}
