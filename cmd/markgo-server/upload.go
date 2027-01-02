package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxUploadBatchBytes = 256 << 20 // 单次批量上传上限 256 MB
	maxUploadFileBytes  = 50 << 20  // 单文件上限 50 MB
)

type uploadResult struct {
	Uploaded     int      `json:"uploaded"`
	Skipped      int      `json:"skipped"`
	FirstDocPath string   `json:"firstDocPath,omitempty"`
	Files        []string `json:"files"`
}

func (s *webServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBatchBytes+(4<<20))
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "上传内容超过 256 MB 上限，请分批上传"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "上传表单解析失败: " + err.Error()})
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	targetDirRaw := strings.TrimSpace(r.FormValue("targetDir"))
	if targetDirRaw == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少目标目录 targetDir"})
		return
	}
	safeTarget, err := s.jail.resolve(targetDirRaw, false)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "目标目录越界或不存在"})
		return
	}
	st, err := os.Stat(safeTarget)
	if err != nil || !st.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "目标路径不是有效目录"})
		return
	}
	if isUnderTrash(s.jail.workspace, safeTarget) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "不能上传到回收站目录"})
		return
	}
	user, _ := s.auth.currentUser(r)
	if err := s.checkPathAccess(user, safeTarget, true); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error()})
		return
	}

	fileHeaders := r.MultipartForm.File["files"]
	if len(fileHeaders) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "没有收到任何文件"})
		return
	}
	relPaths := r.MultipartForm.Value["paths"]

	res := uploadResult{Files: make([]string, 0, len(fileHeaders))}
	for i, fh := range fileHeaders {
		rel := fh.Filename
		if i < len(relPaths) && strings.TrimSpace(relPaths[i]) != "" {
			rel = relPaths[i]
		}
		cleanRel, ok := sanitizeUploadRelPath(rel)
		if !ok {
			res.Skipped++
			continue
		}
		if fh.Size > maxUploadFileBytes {
			res.Skipped++
			continue
		}

		dest := filepath.Join(safeTarget, filepath.FromSlash(cleanRel))
		safeDest, err := s.jail.resolve(dest, true)
		if err != nil || isUnderTrash(s.jail.workspace, safeDest) {
			res.Skipped++
			continue
		}

		if err := os.MkdirAll(filepath.Dir(safeDest), 0o755); err != nil {
			log.Printf("[UPLOAD] mkdir %s failed: %v", filepath.Dir(safeDest), err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "创建目录失败: " + err.Error()})
			return
		}

		finalDest := uniqueDestPath(safeDest)
		if err := saveUploadedFile(fh, finalDest); err != nil {
			log.Printf("[UPLOAD] save %s failed: %v", finalDest, err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "保存文件失败: " + err.Error()})
			return
		}

		res.Uploaded++
		res.Files = append(res.Files, finalDest)
		if res.FirstDocPath == "" && isMarkdownFile(finalDest) {
			res.FirstDocPath = finalDest
		}
	}

	if res.Uploaded > 0 {
		s.sse.broadcast("fs:changed", nil)
	}
	log.Printf("[UPLOAD] target=%s uploaded=%d skipped=%d", safeTarget, res.Uploaded, res.Skipped)
	writeJSON(w, http.StatusOK, res)
}

func saveUploadedFile(fh *multipart.FileHeader, dest string) error {
	src, err := fh.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, io.LimitReader(src, maxUploadFileBytes+1)); err != nil {
		_ = dst.Close()
		_ = os.Remove(dest)
		return err
	}
	return dst.Close()
}

// sanitizeUploadRelPath 清洗浏览器上传的相对路径，保留子目录结构，过滤系统垃圾与路径穿越。
func sanitizeUploadRelPath(raw string) (string, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	s = strings.TrimLeft(s, "/")
	if s == "" || strings.ContainsRune(s, 0) {
		return "", false
	}
	// 拒绝 Windows 盘符路径（如 C:/foo）
	if len(s) >= 2 && s[1] == ':' {
		return "", false
	}

	parts := strings.Split(s, "/")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return "", false
		}
		if isIgnoredUploadSegment(p) {
			return "", false
		}
		cleaned = append(cleaned, p)
	}
	if len(cleaned) == 0 {
		return "", false
	}
	joined := path.Clean(strings.Join(cleaned, "/"))
	if joined == "." || joined == ".." || strings.HasPrefix(joined, "../") {
		return "", false
	}
	return joined, true
}

func isIgnoredUploadSegment(seg string) bool {
	if strings.HasPrefix(seg, "._") {
		return true
	}
	switch strings.ToLower(seg) {
	case ".git", "node_modules", ".trash", ".ds_store", "thumbs.db", "desktop.ini", "__macosx":
		return true
	}
	return false
}

func isUnderTrash(workspaceRoot, target string) bool {
	trashDir := filepath.Join(workspaceRoot, ".trash")
	rel, err := filepath.Rel(trashDir, target)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

func isMarkdownFile(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

func uniqueDestPath(dest string) string {
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		return dest
	}
	dir := filepath.Dir(dest)
	ext := filepath.Ext(dest)
	base := strings.TrimSuffix(filepath.Base(dest), ext)
	for i := 1; i < 10000; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return dest
}
