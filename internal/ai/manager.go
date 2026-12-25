// Package ai 统一调度本地 ACP Agent 与 OpenAI 兼容 HTTP 模型，
// 对外暴露与 internal/acp 一致的事件流和差异审阅（WriteProposal）接口。
package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quietseek/markgo/internal/acp"
	"github.com/quietseek/markgo/internal/history"
	"github.com/quietseek/markgo/internal/settings"
)

const defaultOpenAIBaseURL = "https://api.openai.com/v1"

// Host 由宿主（桌面端 Bridge 或 Web 服务端）提供依赖回调
type Host struct {
	Emit     func(acp.Event)
	Profile  func() *settings.AgentProfile
	Cwd      func() string
	Version  string
	AllowACP bool
	History  func() (*history.Store, error)
	// ReadFile 读取工作区文件（Web 服务端传入带路径沙箱的实现，默认 os.ReadFile）
	ReadFile func(path string) (string, error)
}

type writeDecision struct {
	accepted bool
	content  *string
}

type chatMsg struct {
	Role       string         `json:"role"`
	Content    any            `json:"content,omitempty"`
	ToolCalls  []openAIToolFn `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

// Manager 统一管理 ACP 与 HTTP Provider
type Manager struct {
	host       Host
	acp        *acp.Manager
	httpClient *http.Client

	mu               sync.Mutex
	activeDocPath    string
	activeDocContent string
	cancels          map[string]context.CancelFunc
	writes           map[string]chan writeDecision
	sessions         map[string][]chatMsg
	seq              atomic.Uint64
}

func NewManager(host Host) *Manager {
	if host.Emit == nil {
		host.Emit = func(acp.Event) {}
	}
	if host.ReadFile == nil {
		host.ReadFile = func(path string) (string, error) {
			raw, err := os.ReadFile(path)
			return string(raw), err
		}
	}
	m := &Manager{
		host:       host,
		httpClient: &http.Client{Timeout: 5 * time.Minute},
		cancels:    make(map[string]context.CancelFunc),
		writes:     make(map[string]chan writeDecision),
		sessions:   make(map[string][]chatMsg),
	}
	if host.AllowACP {
		m.acp = acp.NewManager(acp.Host{
			Emit:    host.Emit,
			Profile: host.Profile,
			Cwd:     host.Cwd,
			Version: host.Version,
		})
	}
	return m
}

func (m *Manager) activeProfile() (*settings.AgentProfile, error) {
	if m.host.Profile == nil {
		return nil, errors.New("未配置 AI 模型")
	}
	p := m.host.Profile()
	if p == nil {
		return nil, errors.New("请先在设置中配置并选择 AI 模型")
	}
	return p, nil
}

func (m *Manager) Start() (*acp.AgentInfo, error) {
	p, err := m.activeProfile()
	if err != nil {
		m.host.Emit(acp.Event{Type: "status", Status: string(acp.StatusError), Error: err.Error()})
		return nil, err
	}
	if p.EffectiveKind() == "acp" {
		if !m.host.AllowACP || m.acp == nil {
			err := errors.New("当前 Web 服务模式不支持本地 ACP Agent，请在设置中配置 OpenAI 兼容模型")
			m.host.Emit(acp.Event{Type: "status", Status: string(acp.StatusError), Error: err.Error()})
			return nil, err
		}
		return m.acp.Start()
	}
	if err := validateOpenAIProfile(p); err != nil {
		m.host.Emit(acp.Event{Type: "status", Status: string(acp.StatusError), Error: err.Error()})
		return nil, err
	}
	info := &acp.AgentInfo{
		Name:        p.Name,
		Version:     strings.TrimSpace(p.Model),
		LoadSession: true,
	}
	m.host.Emit(acp.Event{Type: "status", Status: string(acp.StatusReady), Info: info})
	return info, nil
}

func (m *Manager) Status() acp.Status {
	if m.acp != nil {
		if st := m.acp.Status(); st != acp.StatusIdle {
			return st
		}
	}
	m.mu.Lock()
	busy := len(m.cancels) > 0
	m.mu.Unlock()
	if busy {
		return acp.StatusReady
	}
	return acp.StatusIdle
}

func (m *Manager) Dispose() {
	m.Stop()
	if m.acp != nil {
		m.acp.Dispose()
	}
}

func (m *Manager) Stop() {
	m.mu.Lock()
	for ch, cancel := range m.cancels {
		cancel()
		delete(m.cancels, ch)
	}
	for id, ch := range m.writes {
		select {
		case ch <- writeDecision{accepted: false}:
		default:
		}
		delete(m.writes, id)
	}
	m.mu.Unlock()
	if m.acp != nil {
		m.acp.Stop()
	} else {
		m.host.Emit(acp.Event{Type: "status", Status: string(acp.StatusIdle)})
	}
}

func (m *Manager) Prompt(input acp.PromptInput) (string, error) {
	p, err := m.activeProfile()
	if err != nil {
		return "", err
	}
	if p.EffectiveKind() == "acp" {
		if !m.host.AllowACP || m.acp == nil {
			return "", errors.New("当前 Web 服务模式不支持本地 ACP Agent，请在设置中配置 OpenAI 兼容模型")
		}
		return m.acp.Prompt(input)
	}
	return m.promptOpenAI(p, input)
}

func (m *Manager) LoadSession(channel, sessionID, cwd string) ([]acp.Event, error) {
	p, err := m.activeProfile()
	if err != nil {
		return nil, err
	}
	if p.EffectiveKind() == "acp" {
		if !m.host.AllowACP || m.acp == nil {
			return nil, errors.New("当前 Web 服务模式不支持本地 ACP Agent")
		}
		return m.acp.LoadSession(channel, sessionID, cwd)
	}
	if m.host.History == nil {
		return nil, errors.New("当前环境未启用对话历史存储")
	}
	store, err := m.host.History()
	if err != nil {
		return nil, err
	}
	convID := strings.TrimPrefix(sessionID, "openai:")
	msgs, err := store.Messages(convID)
	if err != nil {
		return nil, err
	}
	events := make([]acp.Event, 0, len(msgs)*2)
	historyMsgs := make([]chatMsg, 0, len(msgs))
	for _, msg := range msgs {
		if msg.Role == "user" {
			events = append(events, acp.Event{
				Type:      "user",
				Channel:   channel,
				Text:      msg.Content,
				Selection: msg.Selection,
			})
			historyMsgs = append(historyMsgs, chatMsg{Role: "user", Content: msg.Content})
			continue
		}
		if msg.Thought != "" {
			events = append(events, acp.Event{
				Type:    "thought",
				Channel: channel,
				Text:    msg.Thought,
			})
		}
		if msg.Content != "" {
			events = append(events, acp.Event{
				Type:    "message",
				Channel: channel,
				Text:    msg.Content,
			})
		}
		historyMsgs = append(historyMsgs, chatMsg{Role: "assistant", Content: msg.Content})
	}
	m.mu.Lock()
	m.sessions[sessionID] = historyMsgs
	m.mu.Unlock()
	return events, nil
}

func (m *Manager) Cancel(channel string) {
	m.mu.Lock()
	cancel := m.cancels[channel]
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if m.acp != nil {
		m.acp.Cancel(channel)
	}
}

func (m *Manager) RespondPermission(requestID string, optionID *string) {
	if m.acp != nil {
		m.acp.RespondPermission(requestID, optionID)
	}
}

func (m *Manager) ResolveWrite(requestID string, accepted bool, content *string) {
	m.mu.Lock()
	ch, ok := m.writes[requestID]
	if ok {
		delete(m.writes, requestID)
	}
	m.mu.Unlock()
	if ok {
		select {
		case ch <- writeDecision{accepted: accepted, content: content}:
		default:
		}
		return
	}
	if m.acp != nil {
		m.acp.ResolveWrite(requestID, accepted, content)
	}
}

func (m *Manager) SetActiveDoc(path *string, markdown string) {
	m.mu.Lock()
	if path != nil {
		m.activeDocPath = *path
	} else {
		m.activeDocPath = ""
	}
	m.activeDocContent = markdown
	m.mu.Unlock()
	if m.acp != nil {
		m.acp.SetActiveDoc(path, markdown)
	}
}

func (m *Manager) MarkSaved(path, content string) {
	m.mu.Lock()
	if m.activeDocPath == path {
		m.activeDocContent = content
	}
	m.mu.Unlock()
	if m.acp != nil {
		m.acp.MarkSaved(path, content)
	}
}

func validateOpenAIProfile(p *settings.AgentProfile) error {
	if strings.TrimSpace(p.Model) == "" {
		return errors.New("请先填写模型名称（如 gpt-4o-mini、deepseek-chat）")
	}
	if strings.TrimSpace(p.APIKey) == "" && !isLocalBaseURL(p.BaseURL) {
		return errors.New("请先填写 API Key")
	}
	return nil
}

func effectiveBaseURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" {
		return defaultOpenAIBaseURL
	}
	return u
}

func isLocalBaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "host.docker.internal" || host == "ollama"
}

func (m *Manager) nextID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, m.seq.Add(1))
}
