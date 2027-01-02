package main

import (
	"bufio"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/quietseek/markgo/internal/files"
)

type searchHit struct {
	Path          string `json:"path"`
	Name          string `json:"name"`
	WorkspaceID   string `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	WorkspacePath string `json:"workspacePath"`
	RelPath       string `json:"relPath"`
	Snippet       string `json:"snippet,omitempty"`
	Line          int    `json:"line,omitempty"`
	MatchType     string `json:"matchType"` // "recent" | "title" | "content"
	UpdatedAt     string `json:"updatedAt"`
	modUnix       int64
	score         int
}

const (
	maxSearchHits     = 50
	maxRecentHits     = 20
	maxSearchFileSize = 2 << 20 // 2MB
)

// handleSearch 提供跨知识库/当前知识库快速搜索：
// GET /api/search?q=关键词&scope=all|current&workspace=/workspace/default
func (s *webServer) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	if scope == "" {
		scope = "all"
	}
	wsParam := strings.TrimSpace(r.URL.Query().Get("workspace"))

	allWS := s.workspaces.list()
	var targets []Workspace
	if scope == "current" {
		curDir := s.activeWorkspaceDir()
		if wsParam != "" {
			if safe, err := s.jail.resolve(wsParam, false); err == nil {
				curDir = safe
			}
		}
		for _, ws := range allWS {
			if filepath.Clean(ws.Path) == filepath.Clean(curDir) {
				targets = append(targets, ws)
				break
			}
		}
		if len(targets) == 0 {
			targets = append(targets, Workspace{ID: "current", Name: filepath.Base(curDir), Path: curDir})
		}
	} else {
		targets = allWS
	}

	lowerQ := strings.ToLower(query)
	hits := make([]searchHit, 0, 32)

	for _, ws := range targets {
		_ = filepath.WalkDir(ws.Path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if p != ws.Path && (strings.HasPrefix(name, ".") || name == "node_modules") {
					return filepath.SkipDir
				}
				return nil
			}
			if !files.IsNote(d.Name()) {
				return nil
			}
			info, err := d.Info()
			if err != nil || info.Size() > maxSearchFileSize {
				return nil
			}
			rel, err := filepath.Rel(ws.Path, p)
			if err != nil {
				rel = d.Name()
			}
			relSlash := filepath.ToSlash(rel)
			displayName := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			modTime := info.ModTime()

			if lowerQ == "" {
				hits = append(hits, searchHit{
					Path:          p,
					Name:          displayName,
					WorkspaceID:   ws.ID,
					WorkspaceName: ws.Name,
					WorkspacePath: ws.Path,
					RelPath:       relSlash,
					MatchType:     "recent",
					UpdatedAt:     modTime.UTC().Format(time.RFC3339),
					modUnix:       modTime.Unix(),
				})
				return nil
			}

			// 1. 文件名 / 相对路径匹配
			titleHit := strings.Contains(strings.ToLower(displayName), lowerQ) || strings.Contains(strings.ToLower(relSlash), lowerQ)
			snippet, lineNum := findFirstMatchLine(p, lowerQ)
			if !titleHit && lineNum == 0 {
				return nil
			}
			matchType := "content"
			score := 1
			if titleHit {
				matchType = "title"
				score = 2
				if strings.EqualFold(displayName, query) {
					score = 3
				}
			}
			hits = append(hits, searchHit{
				Path:          p,
				Name:          displayName,
				WorkspaceID:   ws.ID,
				WorkspaceName: ws.Name,
				WorkspacePath: ws.Path,
				RelPath:       relSlash,
				Snippet:       snippet,
				Line:          lineNum,
				MatchType:     matchType,
				UpdatedAt:     modTime.UTC().Format(time.RFC3339),
				modUnix:       modTime.Unix(),
				score:         score,
			})
			return nil
		})
	}

	if lowerQ == "" {
		sort.Slice(hits, func(i, j int) bool { return hits[i].modUnix > hits[j].modUnix })
		if len(hits) > maxRecentHits {
			hits = hits[:maxRecentHits]
		}
	} else {
		sort.Slice(hits, func(i, j int) bool {
			if hits[i].score != hits[j].score {
				return hits[i].score > hits[j].score
			}
			return hits[i].modUnix > hits[j].modUnix
		})
		if len(hits) > maxSearchHits {
			hits = hits[:maxSearchHits]
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "hits": hits})
}

func findFirstMatchLine(path, lowerQ string) (string, int) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 16*1024), 512*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		if idx := strings.Index(strings.ToLower(line), lowerQ); idx >= 0 {
			return trimSnippet(line, idx, len(lowerQ)), lineNo
		}
	}
	return "", 0
}

func trimSnippet(line string, byteIdx, matchLen int) string {
	clean := strings.TrimSpace(line)
	runes := []rune(clean)
	if len(runes) <= 120 {
		return clean
	}
	// 按字节偏移粗略估算字符位置并截取前后上下文
	prefix := len([]rune(line[:byteIdx]))
	start := prefix - 30
	if start < 0 {
		start = 0
	}
	end := start + 110
	if end > len(runes) {
		end = len(runes)
	}
	out := string(runes[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}
