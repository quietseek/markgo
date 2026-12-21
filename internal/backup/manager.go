package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/quietseek/markgo/internal/files"
	"github.com/quietseek/markgo/internal/settings"
)

const (
	defaultDebounceDelay = 10 * time.Second
	maxBackupFileSize    = 50 << 20 // 50 MB
)

var ignoredNames = []string{".git", "node_modules", ".obsidian", ".trash", ".DS_Store", "Thumbs.db"}

// Status 前端展示的备份实时状态
type Status struct {
	State        string `json:"state"`                  // "idle" | "running" | "success" | "error"
	Provider     string `json:"provider,omitempty"`     // "s3" | "webdav" | "github"
	Workspace    string `json:"workspace,omitempty"`    // 当前备份的笔记库路径
	LastBackupAt string `json:"lastBackupAt,omitempty"` // RFC3339
	LastError    string `json:"lastError,omitempty"`
	Uploaded     int    `json:"uploaded"`
	Deleted      int    `json:"deleted"`
	Skipped      int    `json:"skipped"`
}

// RunResult 手动触发备份的返回结果
type RunResult struct {
	OK       bool   `json:"ok"`
	Uploaded int    `json:"uploaded"`
	Deleted  int    `json:"deleted"`
	Skipped  int    `json:"skipped"`
	Error    string `json:"error,omitempty"`
}

// TestResult 测试远端连接的返回结果
type TestResult struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// Host 由 Bridge 注入的宿主依赖
type Host struct {
	DataDir   string
	Config    func() settings.BackupConfig
	Workspace func() string
	OnStatus  func(Status)
	Client    *http.Client
}

type persistedState struct {
	Targets map[string]map[string]string `json:"targets"`
}

// Manager 协调手动备份、保存防抖自动备份与定时备份
type Manager struct {
	host          Host
	debounceDelay time.Duration

	mu              sync.Mutex
	status          Status
	running         bool
	pendingAfterRun bool
	debounceTimer   *time.Timer
	tickerStop      chan struct{}
	closed          bool
	ctx             context.Context
	cancel          context.CancelFunc
	runMu           sync.Mutex // 串行化实际的备份执行
}

func NewManager(host Host) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		host:          host,
		debounceDelay: defaultDebounceDelay,
		status:        Status{State: "idle"},
		ctx:           ctx,
		cancel:        cancel,
	}
	m.Reconfigure()
	return m
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) setStatus(s Status) {
	m.mu.Lock()
	m.status = s
	cb := m.host.OnStatus
	m.mu.Unlock()
	if cb != nil {
		cb(s)
	}
}

// Reconfigure 在设置或工作区变更后重建定时备份调度器
func (m *Manager) Reconfigure() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.tickerStop != nil {
		close(m.tickerStop)
		m.tickerStop = nil
	}
	cfg := m.host.Config()
	if cfg.Enabled && cfg.IntervalMinutes > 0 {
		stop := make(chan struct{})
		m.tickerStop = stop
		interval := time.Duration(cfg.IntervalMinutes) * time.Minute
		go m.runTicker(interval, stop)
	}
	m.mu.Unlock()
}

func (m *Manager) runTicker(interval time.Duration, stop <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			ws := m.host.Workspace()
			cfg := m.host.Config()
			if cfg.Enabled && ws != "" {
				_ = m.Run(m.ctx, ws)
			}
		}
	}
}

// NotifyChange 笔记库内文件发生写入/新建/重命名/移动/删除时调用，防抖触发自动备份
func (m *Manager) NotifyChange(changedPath string) {
	cfg := m.host.Config()
	if !cfg.Enabled || !cfg.AutoOnSave {
		return
	}
	ws := m.host.Workspace()
	if ws == "" {
		return
	}
	if changedPath != "" && !files.IsInside(changedPath, ws) && filepath.Clean(changedPath) != filepath.Clean(ws) {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	if m.running {
		m.pendingAfterRun = true
		return
	}
	if m.debounceTimer != nil {
		m.debounceTimer.Stop()
	}
	delay := m.debounceDelay
	m.debounceTimer = time.AfterFunc(delay, func() {
		if m.ctx.Err() != nil {
			return
		}
		if !m.host.Config().Enabled {
			return
		}
		if curWS := m.host.Workspace(); curWS != "" {
			_ = m.Run(m.ctx, curWS)
		}
	})
}

// Stop 停止防抖定时器、定时任务并取消进行中的备份
func (m *Manager) Stop() {
	m.mu.Lock()
	m.closed = true
	if m.debounceTimer != nil {
		m.debounceTimer.Stop()
		m.debounceTimer = nil
	}
	if m.tickerStop != nil {
		close(m.tickerStop)
		m.tickerStop = nil
	}
	m.mu.Unlock()
	m.cancel()
}

// TestConnection 验证当前配置的远端存储是否可用
func (m *Manager) TestConnection(ctx context.Context) TestResult {
	cfg := m.host.Config()
	provider, err := NewProvider(cfg, m.host.Client)
	if err != nil {
		return TestResult{OK: false, Error: err.Error()}
	}
	if err := provider.Test(ctx); err != nil {
		return TestResult{OK: false, Error: err.Error()}
	}
	return TestResult{OK: true}
}

// Run 对指定工作区（为空时取当前工作区）执行一次增量备份
func (m *Manager) Run(ctx context.Context, workspace string) RunResult {
	if workspace == "" {
		workspace = m.host.Workspace()
	}
	if workspace == "" {
		return RunResult{OK: false, Error: "请先打开一个笔记文件夹"}
	}
	st, err := os.Stat(workspace)
	if err != nil || !st.IsDir() {
		return RunResult{OK: false, Error: "笔记文件夹不存在"}
	}

	m.runMu.Lock()
	defer m.runMu.Unlock()

	cfg := m.host.Config()
	provider, err := NewProvider(cfg, m.host.Client)
	if err != nil {
		m.setStatus(Status{
			State:        "error",
			Provider:     cfg.Provider,
			Workspace:    workspace,
			LastBackupAt: m.Status().LastBackupAt,
			LastError:    err.Error(),
		})
		return RunResult{OK: false, Error: err.Error()}
	}

	m.mu.Lock()
	m.running = true
	m.pendingAfterRun = false
	prevLastAt := m.status.LastBackupAt
	m.mu.Unlock()

	m.setStatus(Status{
		State:        "running",
		Provider:     provider.Name(),
		Workspace:    workspace,
		LastBackupAt: prevLastAt,
	})

	defer func() {
		m.mu.Lock()
		m.running = false
		rerun := m.pendingAfterRun && !m.closed
		m.pendingAfterRun = false
		m.mu.Unlock()
		if rerun {
			m.NotifyChange("")
		}
	}()

	res := m.execute(ctx, workspace, cfg, provider)
	now := time.Now().Format(time.RFC3339)
	if !res.OK {
		m.setStatus(Status{
			State:        "error",
			Provider:     provider.Name(),
			Workspace:    workspace,
			LastBackupAt: prevLastAt,
			LastError:    res.Error,
		})
		return res
	}
	m.setStatus(Status{
		State:        "success",
		Provider:     provider.Name(),
		Workspace:    workspace,
		LastBackupAt: now,
		Uploaded:     res.Uploaded,
		Deleted:      res.Deleted,
		Skipped:      res.Skipped,
	})
	return res
}

func (m *Manager) execute(ctx context.Context, workspace string, cfg settings.BackupConfig, provider Provider) RunResult {
	scanned, err := scanWorkspace(workspace)
	if err != nil {
		return RunResult{OK: false, Error: err.Error()}
	}

	stateKey := filepath.Clean(workspace) + "\n" + provider.TargetKey()
	state := m.loadState()
	prev := state.Targets[stateKey]
	if prev == nil {
		prev = map[string]string{}
	}

	var uploads []FileUpload
	skipped := 0
	for _, f := range scanned {
		if prevHash, ok := prev[f.relPath]; ok && prevHash == f.hash {
			skipped++
			continue
		}
		uploads = append(uploads, FileUpload{RelPath: f.relPath, Content: f.content})
	}

	currentSet := make(map[string]string, len(scanned))
	for _, f := range scanned {
		currentSet[f.relPath] = f.hash
	}

	var deletes []string
	if cfg.SyncDelete {
		for rel := range prev {
			if _, ok := currentSet[rel]; !ok {
				deletes = append(deletes, rel)
			}
		}
		sort.Strings(deletes)
	}

	if len(uploads) == 0 && len(deletes) == 0 {
		return RunResult{OK: true, Skipped: skipped}
	}

	uploaded, deleted, err := provider.Sync(ctx, SyncRequest{
		Uploads: uploads,
		Deletes: deletes,
	})
	if err != nil {
		return RunResult{OK: false, Uploaded: uploaded, Deleted: deleted, Skipped: skipped, Error: err.Error()}
	}

	if state.Targets == nil {
		state.Targets = map[string]map[string]string{}
	}
	nextHashes := make(map[string]string, len(currentSet))
	for k, v := range currentSet {
		nextHashes[k] = v
	}
	// 未开启同步删除时，保留旧记录中已删除文件的哈希不做强制删除，但当前集合只保留本地现存文件即可
	state.Targets[stateKey] = nextHashes
	_ = m.saveState(state)

	return RunResult{
		OK:       true,
		Uploaded: uploaded,
		Deleted:  deleted,
		Skipped:  skipped,
	}
}

type scannedFile struct {
	relPath string
	hash    string
	content []byte
}

func scanWorkspace(root string) ([]scannedFile, error) {
	var out []scannedFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || slices.Contains(ignoredNames, name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.Size() > maxBackupFileSize {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		out = append(out, scannedFile{
			relPath: filepath.ToSlash(rel),
			hash:    hex.EncodeToString(sum[:]),
			content: raw,
		})
		return nil
	})
	if err != nil {
		return nil, errors.Join(errors.New("扫描笔记库失败"), err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].relPath < out[j].relPath })
	return out, nil
}

func (m *Manager) stateFile() string {
	if m.host.DataDir == "" {
		return ""
	}
	return filepath.Join(m.host.DataDir, "backup-state.json")
}

func (m *Manager) loadState() persistedState {
	p := m.stateFile()
	if p == "" {
		return persistedState{Targets: map[string]map[string]string{}}
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return persistedState{Targets: map[string]map[string]string{}}
	}
	var st persistedState
	if json.Unmarshal(raw, &st) != nil || st.Targets == nil {
		st.Targets = map[string]map[string]string{}
	}
	return st
}

func (m *Manager) saveState(st persistedState) error {
	p := m.stateFile()
	if p == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, raw, 0o600)
}
