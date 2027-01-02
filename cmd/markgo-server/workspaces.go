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
)

const (
	visibilityShared  = "shared"
	visibilityPrivate = "private"

	permRead  = "read"
	permWrite = "write"

	accessAdmin = "admin"
	accessOwner = "owner"
)

// Workspace 知识库元数据（含当前用户的计算权限）
type Workspace struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	IsDefault  bool   `json:"isDefault"`
	OwnerEmail string `json:"ownerEmail,omitempty"`
	Visibility string `json:"visibility"`
	Access     string `json:"access,omitempty"`
	CanWrite   bool   `json:"canWrite"`
	CanManage  bool   `json:"canManage"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// WorkspaceMember 知识库成员授权条目
type WorkspaceMember struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName,omitempty"`
	Role        string `json:"role,omitempty"`
	Permission  string `json:"permission"` // "read" | "write"
}

type workspaceStore struct {
	mu      sync.Mutex
	db      *sql.DB
	rootDir string
}

func newWorkspaceStore(db *sql.DB, rootWorkspace string) (*workspaceStore, error) {
	s := &workspaceStore{db: db, rootDir: filepath.Clean(rootWorkspace)}
	if err := s.ensureDefault(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *workspaceStore) Close() error {
	// 数据库连接由统一 appDB 生命周期管理
	return nil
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
			`INSERT INTO workspaces (id, name, path, is_default, owner_email, visibility, created_at, updated_at) VALUES (?, ?, ?, 1, '', 'shared', ?, ?)`,
			"default", "默认知识库", defDir, now, now,
		); err != nil {
			return err
		}
	} else {
		_, _ = s.db.Exec(
			`UPDATE workspaces SET path = ?, updated_at = ? WHERE is_default = 1 AND path = ?`,
			defDir, now, s.rootDir,
		)
	}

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
	err := scanner.Scan(&w.ID, &w.Name, &w.Path, &isDef, &w.OwnerEmail, &w.Visibility, &w.CreatedAt, &w.UpdatedAt)
	w.IsDefault = isDef != 0
	if w.Visibility != visibilityPrivate {
		w.Visibility = visibilityShared
	}
	return w, err
}

func (s *workspaceStore) list() []Workspace {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
		SELECT id, name, path, is_default, owner_email, visibility, created_at, updated_at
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
		`SELECT id, name, path, is_default, owner_email, visibility, created_at, updated_at FROM workspaces WHERE id = ?`,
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

func (s *workspaceStore) findByPath(targetPath string) (Workspace, bool) {
	targetPath = filepath.Clean(targetPath)
	for _, w := range s.list() {
		if isWithin(targetPath, w.Path) {
			return w, true
		}
	}
	return Workspace{}, false
}

func (s *workspaceStore) workspaceRootFor(targetPath string) string {
	if w, ok := s.findByPath(targetPath); ok {
		return w.Path
	}
	return s.rootDir
}

func (s *workspaceStore) memberPermissionLocked(workspaceID, email string) string {
	email = normalizeEmail(email)
	if email == "" {
		return ""
	}
	var perm string
	if err := s.db.QueryRow(
		`SELECT permission FROM workspace_members WHERE workspace_id = ? AND user_email = ?`,
		workspaceID, email,
	).Scan(&perm); err != nil {
		return ""
	}
	return perm
}

// accessFor 计算用户在指定知识库上的有效权限："admin" | "owner" | "write" | "read" | ""（无权限）
func (s *workspaceStore) accessFor(w Workspace, user PublicUser, authEnabled bool) string {
	if !authEnabled || user.Role == roleAdmin {
		return accessAdmin
	}
	email := normalizeEmail(user.Email)
	if email == "" {
		return ""
	}
	if w.OwnerEmail != "" && normalizeEmail(w.OwnerEmail) == email {
		return accessOwner
	}
	s.mu.Lock()
	explicit := s.memberPermissionLocked(w.ID, email)
	s.mu.Unlock()
	if explicit == permRead || explicit == permWrite {
		return explicit
	}
	if w.Visibility == visibilityShared {
		return permWrite
	}
	return ""
}

func enrichWorkspaceAccess(w Workspace, access string) Workspace {
	w.Access = access
	w.CanManage = access == accessAdmin || access == accessOwner
	w.CanWrite = access == accessAdmin || access == accessOwner || access == permWrite
	return w
}

func (s *workspaceStore) listForUser(user PublicUser, authEnabled bool) []Workspace {
	all := s.list()
	out := make([]Workspace, 0, len(all))
	for _, w := range all {
		acc := s.accessFor(w, user, authEnabled)
		if acc == "" {
			continue
		}
		out = append(out, enrichWorkspaceAccess(w, acc))
	}
	return out
}

func (s *workspaceStore) listMembers(workspaceID string) []WorkspaceMember {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
		SELECT m.user_email, COALESCE(u.display_name, ''), COALESCE(u.role, 'member'), m.permission
		FROM workspace_members m
		LEFT JOIN users u ON u.email = m.user_email
		WHERE m.workspace_id = ?
		ORDER BY m.user_email ASC
	`, workspaceID)
	if err != nil {
		return []WorkspaceMember{}
	}
	defer rows.Close()
	out := make([]WorkspaceMember, 0)
	for rows.Next() {
		var m WorkspaceMember
		if err := rows.Scan(&m.Email, &m.DisplayName, &m.Role, &m.Permission); err == nil {
			out = append(out, m)
		}
	}
	return out
}

type memberPermissionInput struct {
	Email      string `json:"email"`
	Permission string `json:"permission"` // "read" | "write"
}

func (s *workspaceStore) setPermissions(workspaceID, visibility, ownerEmail string, members []memberPermissionInput, allowOwnerChange bool) (Workspace, error) {
	if visibility != "" && visibility != visibilityShared && visibility != visibilityPrivate {
		return Workspace{}, errors.New("可见范围只能为 shared 或 private")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.getLocked(workspaceID)
	if !ok {
		return Workspace{}, errors.New("知识库不存在")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	nextVis := w.Visibility
	if visibility != "" {
		nextVis = visibility
	}
	nextOwner := w.OwnerEmail
	if allowOwnerChange {
		nextOwner = normalizeEmail(ownerEmail)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return Workspace{}, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(
		`UPDATE workspaces SET visibility = ?, owner_email = ?, updated_at = ? WHERE id = ?`,
		nextVis, nextOwner, now, w.ID,
	); err != nil {
		return Workspace{}, err
	}

	if _, err := tx.Exec(`DELETE FROM workspace_members WHERE workspace_id = ?`, w.ID); err != nil {
		return Workspace{}, err
	}

	seen := make(map[string]struct{})
	for _, m := range members {
		email := normalizeEmail(m.Email)
		if email == "" || email == nextOwner {
			continue
		}
		if _, dup := seen[email]; dup {
			continue
		}
		seen[email] = struct{}{}
		if m.Permission != permRead && m.Permission != permWrite {
			continue
		}
		// 仅允许为真实存在的用户写入授权记录（避免外键报错）
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE email = ?`, email).Scan(&exists); err != nil || exists == 0 {
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO workspace_members (workspace_id, user_email, permission, created_at) VALUES (?, ?, ?, ?)`,
			w.ID, email, m.Permission, now,
		); err != nil {
			return Workspace{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Workspace{}, err
	}

	w.Visibility = nextVis
	w.OwnerEmail = nextOwner
	w.UpdatedAt = now
	return w, nil
}

func newWorkspaceID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "ws-" + hex.EncodeToString(b)
}

func (s *workspaceStore) create(name, ownerEmail, visibility string) (Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Workspace{}, errors.New("知识库名称不能为空")
	}
	if len([]rune(name)) > 48 {
		return Workspace{}, errors.New("知识库名称不能超过 48 个字符")
	}
	if visibility != visibilityPrivate {
		visibility = visibilityShared
	}
	ownerEmail = normalizeEmail(ownerEmail)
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
		ID:         newWorkspaceID(),
		Name:       name,
		Path:       filepath.Clean(target),
		IsDefault:  false,
		OwnerEmail: ownerEmail,
		Visibility: visibility,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	_, err := s.db.Exec(
		`INSERT INTO workspaces (id, name, path, is_default, owner_email, visibility, created_at, updated_at) VALUES (?, ?, ?, 0, ?, ?, ?, ?)`,
		w.ID, w.Name, w.Path, w.OwnerEmail, w.Visibility, w.CreatedAt, w.UpdatedAt,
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

// checkPathAccess 校验当前用户是否对目标路径所在知识库具备读/写权限。
func (s *webServer) checkPathAccess(user PublicUser, targetPath string, requireWrite bool) error {
	if !s.auth.enabled() || user.Role == roleAdmin {
		return nil
	}
	clean := filepath.Clean(targetPath)
	if clean == filepath.Clean(s.jail.scratch) {
		return nil
	}
	ws, ok := s.workspaces.findByPath(clean)
	if !ok {
		return errors.New("无权访问该路径")
	}
	acc := s.workspaces.accessFor(ws, user, true)
	if acc == "" {
		return errors.New("无权访问该知识库")
	}
	if requireWrite && acc == permRead {
		return errors.New("该知识库为只读权限，无法修改")
	}
	return nil
}

// handleWorkspaces 提供多知识库管理与权限设置 REST API：
// GET    /api/workspaces                 列出当前用户可访问的知识库
// POST   /api/workspaces                 创建知识库（默认归属当前用户）
// POST   /api/workspaces/move            跨知识库移动文件/文件夹（需源与目标均有写权限）
// GET    /api/workspaces/{id}/permissions 获取知识库成员权限（仅管理员或所有者）
// PUT    /api/workspaces/{id}/permissions 更新知识库可见性与成员读写权限（仅管理员或所有者）
// PATCH  /api/workspaces/{id}            重命名知识库（仅管理员或所有者）
// DELETE /api/workspaces/{id}            删除知识库（仅管理员或所有者）
func (s *webServer) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	user, _ := s.auth.currentUser(r)
	authEnabled := s.auth.enabled()

	sub := strings.TrimPrefix(r.URL.Path, "/api/workspaces")
	sub = strings.TrimPrefix(sub, "/")

	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":         true,
				"workspaces": s.workspaces.listForUser(user, authEnabled),
			})
		case http.MethodPost:
			var req struct {
				Name       string `json:"name"`
				Visibility string `json:"visibility"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
				return
			}
			vis := req.Visibility
			if vis == "" {
				if authEnabled {
					vis = visibilityPrivate
				} else {
					vis = visibilityShared
				}
			}
			owner := ""
			if authEnabled {
				owner = user.Email
			}
			ws, err := s.workspaces.create(req.Name, owner, vis)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			acc := s.workspaces.accessFor(ws, user, authEnabled)
			ws = enrichWorkspaceAccess(ws, acc)
			log.Printf("[WS] created id=%s name=%q owner=%s visibility=%s path=%s", ws.ID, ws.Name, ws.OwnerEmail, ws.Visibility, ws.Path)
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
		if err := s.checkPathAccess(user, safeSrc, true); err != nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		targetWS, ok := s.workspaces.get(req.TargetWorkspaceID)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "目标知识库不存在"})
			return
		}
		if err := s.checkPathAccess(user, targetWS.Path, true); err != nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "目标知识库无写入权限"})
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
			"workspace":    enrichWorkspaceAccess(targetWS, s.workspaces.accessFor(targetWS, user, authEnabled)),
		})
		return
	}

	// /api/workspaces/{id}/permissions
	if strings.HasSuffix(sub, "/permissions") {
		id := strings.TrimSuffix(sub, "/permissions")
		ws, ok := s.workspaces.get(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "知识库不存在"})
			return
		}
		acc := s.workspaces.accessFor(ws, user, authEnabled)
		if acc != accessAdmin && acc != accessOwner {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "仅管理员或知识库所有者可管理权限"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			var users []PublicUser
			if s.auth.users != nil {
				for _, u := range s.auth.users.list() {
					if !u.Disabled {
						users = append(users, u)
					}
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"workspace": enrichWorkspaceAccess(ws, acc),
				"members":   s.workspaces.listMembers(ws.ID),
				"users":     users,
			})
		case http.MethodPut:
			var req struct {
				Visibility string                  `json:"visibility"`
				OwnerEmail string                  `json:"ownerEmail"`
				Members    []memberPermissionInput `json:"members"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
				return
			}
			updated, err := s.workspaces.setPermissions(ws.ID, req.Visibility, req.OwnerEmail, req.Members, user.Role == roleAdmin)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			log.Printf("[WS] permissions updated id=%s visibility=%s owner=%s by=%s", updated.ID, updated.Visibility, updated.OwnerEmail, user.Email)
			s.sse.broadcast("workspaces:changed", nil)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"workspace": enrichWorkspaceAccess(updated, s.workspaces.accessFor(updated, user, authEnabled)),
				"members":   s.workspaces.listMembers(updated.ID),
			})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	id := sub
	ws, ok := s.workspaces.get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "知识库不存在"})
		return
	}
	acc := s.workspaces.accessFor(ws, user, authEnabled)
	if acc != accessAdmin && acc != accessOwner {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "仅管理员或知识库所有者可修改或删除该知识库"})
		return
	}

	switch r.Method {
	case http.MethodPatch:
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
			return
		}
		updated, err := s.workspaces.rename(id, req.Name)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		log.Printf("[WS] renamed id=%s name=%q", updated.ID, updated.Name)
		s.sse.broadcast("workspaces:changed", nil)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace": enrichWorkspaceAccess(updated, acc)})
	case http.MethodDelete:
		s.watcher.UnwatchTree(ws.Path)
		deleted, err := s.workspaces.remove(id, s.jail)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if st, err := s.historyStore(); err == nil {
			_ = st.RemoveDocuments(deleted.Path)
		}
		if filepath.Clean(s.store.Get().LastWorkspace) == filepath.Clean(deleted.Path) {
			_, _ = s.store.Update(func(c *settings.AppSettings) {
				c.LastWorkspace = s.workspaces.defaultPath()
			})
			s.sse.broadcast("settings:changed", nil)
		}
		log.Printf("[WS] deleted id=%s name=%q path=%s", deleted.ID, deleted.Name, deleted.Path)
		s.sse.broadcast("workspaces:changed", nil)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
