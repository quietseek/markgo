package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/quietseek/markgo/internal/files"
)

// TrashItem 回收站（/workspace/.trash）中的条目
type TrashItem struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	IsDir       bool   `json:"isDir"`
	Size        int64  `json:"size"`
	DeletedAt   string `json:"deletedAt"`
}

var trashPrefixRe = regexp.MustCompile(`^(\d{8}-\d{6})-(.+)$`)

func parseTrashName(name string, modTime time.Time) (displayName string, deletedAt string) {
	if m := trashPrefixRe.FindStringSubmatch(name); len(m) == 3 {
		if t, err := time.ParseInLocation("20060102-150405", m[1], time.Local); err == nil {
			return m[2], t.UTC().Format(time.RFC3339)
		}
		return m[2], modTime.UTC().Format(time.RFC3339)
	}
	return name, modTime.UTC().Format(time.RFC3339)
}

func (s *webServer) trashDir() string {
	return filepath.Join(s.jail.workspace, ".trash")
}

// handleTrash 提供回收站管理 REST API：
// GET    /api/trash          列出回收站内容
// POST   /api/trash/restore  还原条目到指定或默认知识库
// DELETE /api/trash          清空回收站
// DELETE /api/trash/{name}   永久删除单个条目
func (s *webServer) handleTrash(w http.ResponseWriter, r *http.Request) {
	user, _ := s.auth.currentUser(r)
	sub := strings.TrimPrefix(r.URL.Path, "/api/trash")
	sub = strings.TrimPrefix(sub, "/")

	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			entries, err := os.ReadDir(s.trashDir())
			if err != nil {
				if os.IsNotExist(err) {
					writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": []TrashItem{}})
					return
				}
				writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			items := make([]TrashItem, 0, len(entries))
			for _, e := range entries {
				info, err := e.Info()
				if err != nil {
					continue
				}
				display, deletedAt := parseTrashName(e.Name(), info.ModTime())
				items = append(items, TrashItem{
					Name:        e.Name(),
					DisplayName: display,
					IsDir:       e.IsDir(),
					Size:        info.Size(),
					DeletedAt:   deletedAt,
				})
			}
			sort.Slice(items, func(i, j int) bool { return items[i].DeletedAt > items[j].DeletedAt })
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})

		case http.MethodDelete:
			if s.auth.enabled() && user.Role != roleAdmin {
				writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "仅管理员可清空回收站"})
				return
			}
			entries, err := os.ReadDir(s.trashDir())
			if err != nil && !os.IsNotExist(err) {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			removed := 0
			for _, e := range entries {
				if err := os.RemoveAll(filepath.Join(s.trashDir(), e.Name())); err == nil {
					removed++
				}
			}
			log.Printf("[TRASH] emptied %d item(s)", removed)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": removed})

		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	if sub == "restore" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Name              string `json:"name"`
			TargetWorkspaceID string `json:"targetWorkspaceId"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
			return
		}
		safeName := filepath.Base(strings.TrimSpace(req.Name))
		if safeName == "" || safeName == "." || safeName == ".." || strings.ContainsAny(safeName, `/\`) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "无效的回收站文件名"})
			return
		}
		src := filepath.Join(s.trashDir(), safeName)
		st, err := os.Stat(src)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "回收站条目不存在"})
			return
		}

		destDir := s.defaultWorkspaceDir()
		if req.TargetWorkspaceID != "" {
			if ws, ok := s.workspaces.get(req.TargetWorkspaceID); ok {
				destDir = ws.Path
			}
		}
		if err := s.checkPathAccess(user, destDir, true); err != nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "目标知识库无写入权限，无法还原"})
			return
		}
		display, _ := parseTrashName(safeName, st.ModTime())
		target := files.UniquePath(destDir, display)
		if err := os.Rename(src, target); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "还原失败：" + err.Error()})
			return
		}
		s.backup.NotifyChange(target)
		s.sse.broadcast("fs:changed", nil)
		log.Printf("[TRASH] restored %s -> %s", safeName, target)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": target})
		return
	}

	if r.Method == http.MethodDelete {
		if s.auth.enabled() && user.Role != roleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "仅管理员可永久删除回收站条目"})
			return
		}
		safeName := filepath.Base(sub)
		if safeName == "" || safeName == "." || safeName == ".." || safeName != sub {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "无效的回收站文件名"})
			return
		}
		target := filepath.Join(s.trashDir(), safeName)
		if _, err := os.Stat(target); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "回收站条目不存在"})
			return
		}
		if err := os.RemoveAll(target); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		log.Printf("[TRASH] permanently deleted %s", safeName)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}

	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}
