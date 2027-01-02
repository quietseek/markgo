package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/quietseek/markgo/internal/files"
	"github.com/quietseek/markgo/internal/settings"
	_ "modernc.org/sqlite"
)

// Workspace 个人知识库元数据
type Workspace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsDefault bool   `json:"isDefault"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type workspaceStore struct {
	mu      sync.Mutex
	db      *sql.DB
	rootDir string
}

func newWorkspaceStore(dataDir, rootWorkspace string) (*workspaceStore, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "workspaces.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	_, err = db.Exec(`
PRAGMA busy_timeout=5000;
PRAGMA foreign_keys=ON;
PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS workspaces (
	id         TEXT PRIMARY KEY NOT NULL,
	name       TEXT NOT NULL,
	path       TEXT NOT NULL UNIQUE,
	is_default INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &workspaceStore{db: db, rootDir: filepath.Clean(rootWorkspace)}
	if err := s.ensureDefault(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *workspaceStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *workspaceStore) defaultPath() string {
	return filepath.Join(s.rootDir, "default")
}

func (s *workspaceStore) ensureDefault() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	defDir := s.defaultPath()
	if err := os.MkdirAll(defDir, 0o755); err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM workspaces`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if _, err := s.db.Exec(
			`INSERT INTO workspaces (id, name, path, is_default, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?)`,
			"default", "默认知识库", defDir, now, now,
		); err != nil {
			return err
		}
	} else {
		// 兼容旧版：若默认知识库记录仍指向根目录，则升级为 /workspace/default
		_, _ = s.db.Exec(
			`UPDATE workspaces SET path = ?, updated_at = ? WHERE is_default = 1 AND path = ?`,
			defDir, now, s.rootDir,
		)
	}

	// 将 /workspace 根目录中散落的旧文件/目录（跳过已注册知识库、default、.trash、.git）平滑迁入 /workspace/default
	registered := map[string]struct{}{
		filepath.Clean(defDir): {},
	}
	if rows, err := s.db.Query(`SELECT path FROM workspaces`); err == nil {
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil && p != "" {
				registered[filepath.Clean(p)] = struct{}{}
			}
		}
		rows.Close()
	}
	entries, err := os.ReadDir(s.rootDir)
	if err != nil {
		return nil
	}
	moved := 0
	for _, entry := range entries {
		name := entry.Name()
		if name == "default" || name == ".trash" || name == ".git" {
			continue
		}
		src := filepath.Clean(filepath.Join(s.rootDir, name))
		if _, isWs := registered[src]; isWs {
			continue
		}
		dst := files.UniquePath(defDir, name)
		if err := os.Rename(src, dst); err == nil {
			moved++
		} else {
			log.Printf("[WS] migrate %s -> %s failed: %v", src, dst, err)
		}
	}
	if moved > 0 {
		log.Printf("[WS] migrated %d root item(s) into default workspace (%s)", moved, defDir)
	}
	return nil
}

func scanWorkspace(scanner interface{ Scan(dest ...any) error }) (Workspace, error) {
	var w Workspace
	var isDef int
	err := scanner.Scan(&w.ID, &w.Name, &w.Path, &isDef, &w.CreatedAt, &w.UpdatedAt)
	w.IsDefault = isDef != 0
	return w, err
}

func (s *workspaceStore) list() []Workspace {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
		SELECT id, name, path, is_default, created_at, updated_at
		FROM workspaces
		ORDER BY is_default DESC, created_at ASC, name ASC
	`)
	if err != nil {
		return []Workspace{}
	}
	defer rows.Close()
	out := make([]Workspace, 0)
	for rows.Next() {
		if w, err := scanWorkspace(rows); err == nil {
			out = append(out, w)
		}
	}
	return out
}

func (s *workspaceStore) getLocked(id string) (Workspace, bool) {
	row := s.db.QueryRow(
		`SELECT id, name, path, is_default, created_at, updated_at FROM workspaces WHERE id = ?`,
		strings.TrimSpace(id),
	)
	w, err := scanWorkspace(row)
	if err != nil {
		return Workspace{}, false
	}
	return w, true
}

func (s *workspaceStore) get(id string) (Workspace, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getLocked(id)
}

func (s *workspaceStore) workspaceRootFor(targetPath string) string {
	targetPath = filepath.Clean(targetPath)
	for _, w := range s.list() {
		if isWithin(targetPath, w.Path) {
			return w.Path
		}
	}
	return s.rootDir
}

// subWorkspacePaths 返回除根目录之外所有已注册知识库的目录集合，供根知识库 ListTree 过滤
func (s *workspaceStore) subWorkspacePaths() map[string]struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]struct{})
	rows, err := s.db.Query(`SELECT path FROM workspaces WHERE is_default = 0`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err == nil && p != "" && p != s.rootDir {
			out[filepath.Clean(p)] = struct{}{}
		}
	}
	return out
}

func newWorkspaceID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "ws-" + hex.EncodeToString(b)
}

func (s *workspaceStore) create(name string) (Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Workspace{}, errors.New("知识库名称不能为空")
	}
	if len([]rune(name)) > 48 {
		return Workspace{}, errors.New("知识库名称不能超过 48 个字符")
	}
	dirName := files.SanitizeName(name)
	if dirName == "" || dirName == "." || dirName == ".." || strings.HasPrefix(dirName, ".") {
		dirName = "kb-" + newWorkspaceID()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	target := files.UniquePath(s.rootDir, dirName)
	if err := os.MkdirAll(target, 0o755); err != nil {
		return Workspace{}, fmt.Errorf("创建知识库目录失败: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	w := Workspace{
		ID:        newWorkspaceID(),
		Name:      name,
		Path:      filepath.Clean(target),
		IsDefault: false,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := s.db.Exec(
		`INSERT INTO workspaces (id, name, path, is_default, created_at, updated_at) VALUES (?, ?, ?, 0, ?, ?)`,
		w.ID, w.Name, w.Path, w.CreatedAt, w.UpdatedAt,
	)
	if err != nil {
		_ = os.Remove(target)
		return Workspace{}, err
	}
	return w, nil
}

func (s *workspaceStore) rename(id, name string) (Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Workspace{}, errors.New("知识库名称不能为空")
	}
	if len([]rune(name)) > 48 {
		return Workspace{}, errors.New("知识库名称不能超过 48 个字符")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.getLocked(id)
	if !ok {
		return Workspace{}, errors.New("知识库不存在")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE workspaces SET name = ?, updated_at = ? WHERE id = ?`, name, now, w.ID)
	if err != nil {
		return Workspace{}, err
	}
	w.Name = name
	w.UpdatedAt = now
	return w, nil
}

func (s *workspaceStore) remove(id string, jail *pathJail) (Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.getLocked(id)
	if !ok {
		return Workspace{}, errors.New("知识库不存在")
	}
	if w.IsDefault || filepath.Clean(w.Path) == s.defaultPath() || filepath.Clean(w.Path) == s.rootDir {
		return Workspace{}, errors.New("不能删除默认知识库")
	}
	if _, err := os.Stat(w.Path); err == nil {
		if err := jail.trash(w.Path); err != nil {
			return Workspace{}, fmt.Errorf("移入废纸篓失败: %w", err)
		}
	}
	if _, err := s.db.Exec(`DELETE FROM workspaces WHERE id = ?`, w.ID); err != nil {
		return Workspace{}, err
	}
	return w, nil
}

// handleWorkspaces 提供个人多知识库管理 REST API：
// GET    /api/workspaces       列出所有知识库
// POST   /api/workspaces       创建知识库
// PATCH  /api/workspaces/{id}  重命名知识库
// DELETE /api/workspaces/{id}  删除知识库（目录移入 .trash）
func (s *webServer) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	sub := strings.TrimPrefix(r.URL.Path, "/api/workspaces")
	sub = strings.TrimPrefix(sub, "/")

	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspaces": s.workspaces.list()})
		case http.MethodPost:
			var req struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
				return
			}
			ws, err := s.workspaces.create(req.Name)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			log.Printf("[WS] created id=%s name=%q path=%s", ws.ID, ws.Name, ws.Path)
			s.sse.broadcast("workspaces:changed", nil)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace": ws})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	if sub == "move" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Path              string `json:"path"`
			TargetWorkspaceID string `json:"targetWorkspaceId"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
			return
		}
		safeSrc, err := s.jail.resolve(req.Path, false)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		targetWS, ok := s.workspaces.get(req.TargetWorkspaceID)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "目标知识库不存在"})
			return
		}
		srcRoot := s.workspaces.workspaceRootFor(safeSrc)
		if filepath.Clean(srcRoot) == filepath.Clean(targetWS.Path) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "文件已在该知识库中"})
			return
		}
		res, err := files.MoveWithAssets(safeSrc, targetWS.Path, srcRoot, s.store.Get().LocalAssetsDir)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if st, err := s.historyStore(); err == nil {
			_ = st.MoveDocuments(safeSrc, res.Path)
		}
		s.backup.NotifyChange(res.Path)
		s.sse.broadcast("fs:changed", nil)
		log.Printf("[WS] moved %s -> %s (movedAssets=%d copiedAssets=%d)", safeSrc, res.Path, res.MovedAssets, res.CopiedAssets)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"path":         res.Path,
			"movedAssets":  res.MovedAssets,
			"copiedAssets": res.CopiedAssets,
			"workspace":    targetWS,
		})
		return
	}

	id := sub
	switch r.Method {
	case http.MethodPatch:
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
			return
		}
		ws, err := s.workspaces.rename(id, req.Name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		log.Printf("[WS] renamed id=%s name=%q", ws.ID, ws.Name)
		s.sse.broadcast("workspaces:changed", nil)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace": ws})
	case http.MethodDelete:
		if ws, ok := s.workspaces.get(id); ok {
			s.watcher.UnwatchTree(ws.Path)
		}
		ws, err := s.workspaces.remove(id, s.jail)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if st, err := s.historyStore(); err == nil {
			_ = st.RemoveDocuments(ws.Path)
		}
		// 若删除的是当前选中的知识库，自动回退到默认知识库
		if filepath.Clean(s.store.Get().LastWorkspace) == filepath.Clean(ws.Path) {
			_, _ = s.store.Update(func(c *settings.AppSettings) {
				c.LastWorkspace = s.workspaces.defaultPath()
			})
			s.sse.broadcast("settings:changed", nil)
		}
		log.Printf("[WS] deleted id=%s name=%q path=%s", ws.ID, ws.Name, ws.Path)
		s.sse.broadcast("workspaces:changed", nil)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
