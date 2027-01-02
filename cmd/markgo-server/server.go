package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/quietseek/markgo/internal/acp"
	"github.com/quietseek/markgo/internal/ai"
	"github.com/quietseek/markgo/internal/backup"
	"github.com/quietseek/markgo/internal/export"
	"github.com/quietseek/markgo/internal/files"
	"github.com/quietseek/markgo/internal/history"
	"github.com/quietseek/markgo/internal/imagegen"
	"github.com/quietseek/markgo/internal/images"
	"github.com/quietseek/markgo/internal/settings"
	"github.com/quietseek/markgo/internal/themes"
	"github.com/quietseek/markgo/internal/update"
	"github.com/quietseek/markgo/internal/wechat"
)

const serverVersion = "0.8.0"

type clientSession struct {
	id        string
	ai        *ai.Manager
	chatMu    sync.Mutex
	docMu     sync.Mutex
	docHashes map[string][32]byte
}

type downloadEntry struct {
	path     string
	filename string
	expires  time.Time
}

type webServer struct {
	jail       *pathJail
	store      *settings.Store
	themeDir   string
	auth       *authManager
	workspaces *workspaceStore
	sse        *sseHub
	uploader  *images.Uploader
	wechat    *wechat.Client
	backup    *backup.Manager
	watcher   *workspaceWatcher
	staticDir string

	historyOnce sync.Once
	history     *history.Store
	historyErr  error

	sessionsMu sync.Mutex
	sessions   map[string]*clientSession

	dlMu      sync.Mutex
	downloads map[string]downloadEntry
}

func newWebServer(jail *pathJail, store *settings.Store, auth *authManager, workspaces *workspaceStore, staticDir string) *webServer {
	s := &webServer{
		jail:       jail,
		store:      store,
		themeDir:   filepath.Join(jail.dataDir, "themes"),
		auth:       auth,
		workspaces: workspaces,
		sse:        newSSEHub(),
		staticDir:  staticDir,
		sessions:   make(map[string]*clientSession),
		downloads:  make(map[string]downloadEntry),
	}

	// 初始化 Web 默认设置：默认挂载 /workspace/default、开启文档标签页、图片默认保存到本地 assets 目录
	defaultWS := jail.workspace
	if workspaces != nil {
		defaultWS = workspaces.defaultPath()
	}
	cfg := store.Get()
	changed := false
	if cfg.LastWorkspace == "" || !isWithin(cfg.LastWorkspace, jail.workspace) || filepath.Clean(cfg.LastWorkspace) == jail.workspace {
		cfg.LastWorkspace = defaultWS
		changed = true
	}
	if !cfg.ShowDocumentTabs {
		cfg.ShowDocumentTabs = true
		changed = true
	}
	if cfg.ImageUploadMode == "" || cfg.ImageUploadMode == "picgo" {
		cfg.ImageUploadMode = "local"
		changed = true
	}
	if changed {
		_, _ = store.Update(func(c *settings.AppSettings) {
			c.LastWorkspace = cfg.LastWorkspace
			c.ShowDocumentTabs = cfg.ShowDocumentTabs
			c.ImageUploadMode = cfg.ImageUploadMode
		})
	}

	s.uploader = &images.Uploader{Config: func() images.Config {
		cur := store.Get()
		return images.Config{
			Mode:           cur.ImageUploadMode,
			PicgoServer:    cur.PicgoServer,
			LocalAssetsDir: cur.LocalAssetsDir,
		}
	}}
	s.wechat = &wechat.Client{Config: func() settings.WechatConfig { return store.Get().Wechat }}
	s.backup = backup.NewManager(backup.Host{
		Config:    func() settings.BackupConfig { return store.Get().Backup },
		Workspace: func() string { return jail.workspace },
		DataDir:   store.Dir(),
		OnStatus:  func(st backup.Status) { s.sse.broadcast("backup:status", st) },
	})
	s.watcher = startWorkspaceWatcher(jail.workspace, func() {
		s.sse.broadcast("fs:changed", nil)
	})
	return s
}

func (s *webServer) shutdown() {
	if s.watcher != nil {
		s.watcher.Close()
	}
	if s.backup != nil {
		s.backup.Stop()
	}
	s.sessionsMu.Lock()
	for _, sess := range s.sessions {
		sess.ai.Dispose()
	}
	s.sessionsMu.Unlock()
	if s.history != nil {
		_ = s.history.Close()
	}
}

func (s *webServer) historyStore() (*history.Store, error) {
	s.historyOnce.Do(func() {
		s.history, s.historyErr = history.Open(filepath.Join(s.jail.dataDir, "history.db"))
	})
	return s.history, s.historyErr
}

func (s *webServer) defaultWorkspaceDir() string {
	if s.workspaces != nil {
		return s.workspaces.defaultPath()
	}
	return s.jail.workspace
}

func (s *webServer) activeWorkspaceDir() string {
	ws := s.store.Get().LastWorkspace
	if ws != "" && isWithin(ws, s.jail.workspace) && filepath.Clean(ws) != s.jail.workspace {
		if st, err := os.Stat(ws); err == nil && st.IsDir() {
			return ws
		}
	}
	return s.defaultWorkspaceDir()
}

func (s *webServer) session(clientID string) *clientSession {
	if clientID == "" {
		clientID = "default"
	}
	s.sessionsMu.Lock()
	defer s.sessionsMu.Unlock()
	if sess, ok := s.sessions[clientID]; ok {
		return sess
	}
	sess := &clientSession{id: clientID, docHashes: make(map[string][32]byte)}
	sess.ai = ai.NewManager(ai.Host{
		Emit: func(e acp.Event) {
			s.sse.emitTo(clientID, "ai:event", e)
		},
		Profile: func() *settings.AgentProfile {
			cfg := s.store.Get()
			return cfg.ActiveAgent()
		},
		Cwd:      s.activeWorkspaceDir,
		Version:  serverVersion,
		AllowACP: false,
		History:  s.historyStore,
		ReadFile: func(p string) (string, error) {
			safe, err := s.jail.resolve(p, true)
			if err != nil {
				return "", err
			}
			raw, err := os.ReadFile(safe)
			return string(raw), err
		},
	})
	s.sessions[clientID] = sess
	return sess
}

func (s *webServer) routes() http.Handler {
	mux := http.NewServeMux()

	// 公开端点
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": serverVersion})
	})
	mux.HandleFunc("/api/auth/status", s.auth.handleStatus)
	mux.HandleFunc("/api/auth/login", s.auth.handleLogin)
	mux.HandleFunc("/api/auth/logout", s.auth.handleLogout)

	// 受保护 API 与资源端点
	protected := http.NewServeMux()
	protected.HandleFunc("/api/rpc/", s.handleRPC)
	protected.HandleFunc("/api/events", s.sse.handleEvents)
	protected.HandleFunc("/api/themes/upload", s.handleThemeUpload)
	protected.HandleFunc("/api/upload", s.handleUpload)
	protected.HandleFunc("/api/download/", s.handleDownload)
	protected.HandleFunc("/api/users", s.auth.handleUsers)
	protected.HandleFunc("/api/users/", s.auth.handleUsers)
	protected.HandleFunc("/api/workspaces", s.handleWorkspaces)
	protected.HandleFunc("/api/workspaces/", s.handleWorkspaces)
	protected.HandleFunc("/api/search", s.handleSearch)
	protected.HandleFunc("/api/trash", s.handleTrash)
	protected.HandleFunc("/api/trash/", s.handleTrash)
	protected.HandleFunc(files.AssetPrefix, s.handleAsset)
	protected.HandleFunc(themes.URLPrefix, s.handleThemeAsset)

	mux.Handle("/api/", s.auth.middleware(protected))
	mux.Handle(files.AssetPrefix, s.auth.middleware(protected))
	mux.Handle(themes.URLPrefix, s.auth.middleware(protected))

	// 前端 SPA 静态资源（登录页也由前端渲染，因此静态资源公开）
	mux.Handle("/", s.staticHandler())
	return s.loggingMiddleware(mux)
}

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *loggingResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *loggingResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func shortClientID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	if id == "" {
		return "default"
	}
	return id
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if ip, _, ok := strings.Cut(xff, ","); ok {
			return strings.TrimSpace(ip)
		}
		return xff
	}
	return r.RemoteAddr
}

func (s *webServer) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lw := &loggingResponseWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[PANIC] %s %s ip=%s err=%v\n%s", r.Method, r.URL.Path, clientIP(r), rec, debug.Stack())
				writeJSON(lw, http.StatusInternalServerError, map[string]any{"ok": false, "error": "服务端内部异常"})
			}
		}()

		next.ServeHTTP(lw, r)

		// 跳过健康检查（正常 200）和普通静态资源（正常 <400），避免刷屏
		if r.URL.Path == "/api/health" && lw.status < 400 {
			return
		}
		isAPI := strings.HasPrefix(r.URL.Path, "/api/")
		if !isAPI && lw.status < 400 {
			return
		}
		// RPC 与 SSE 有更细粒度日志；这里记录非 RPC 的 API 请求以及所有 4xx/5xx
		if strings.HasPrefix(r.URL.Path, "/api/rpc/") && lw.status < 400 {
			return
		}
		if r.URL.Path == "/api/events" && lw.status < 400 {
			return
		}
		log.Printf("[HTTP] %s %s status=%d duration=%dms ip=%s",
			r.Method, r.URL.Path, lw.status, time.Since(start).Milliseconds(), clientIP(r))
	})
}

func (s *webServer) staticHandler() http.Handler {
	fs := http.FileServer(http.Dir(s.staticDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
			candidate := filepath.Join(s.staticDir, clean)
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
				if r.URL.Path == "/sw.js" || r.URL.Path == "/manifest.webmanifest" {
					w.Header().Set("Cache-Control", "no-cache")
				}
				if r.URL.Path == "/manifest.webmanifest" {
					w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
				}
				fs.ServeHTTP(w, r)
				return
			}
		}
		index := filepath.Join(s.staticDir, "index.html")
		if _, err := os.Stat(index); err != nil {
			http.Error(w, "前端构建产物未找到，请先运行 cd frontend && npm run build:web", http.StatusNotFound)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, index)
	})
}

func (s *webServer) handleAsset(w http.ResponseWriter, r *http.Request) {
	user, _ := s.auth.currentUser(r)
	file, ok := files.DecodeAssetURL(r.URL.EscapedPath())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	safe, err := s.jail.resolve(file, false)
	if err != nil || s.checkPathAccess(user, safe, false) != nil || !(files.IsImagePath(safe) || (filepath.Ext(safe) == "" && sniffsAsImage(safe))) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, safe)
}

func (s *webServer) handleThemeAsset(w http.ResponseWriter, r *http.Request) {
	rel, ok := strings.CutPrefix(r.URL.Path, themes.URLPrefix)
	if !ok {
		http.NotFound(w, r)
		return
	}
	file, ok := themes.Resolve(s.themeDir, rel)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, file)
}

func (s *webServer) handleThemeUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"themes": []any{}, "errors": []string{err.Error()}})
		return
	}
	tmpDir, err := os.MkdirTemp("", "markgo-theme-upload-*")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"themes": []any{}, "errors": []string{err.Error()}})
		return
	}
	defer os.RemoveAll(tmpDir)

	var imported []themes.Theme
	var errs []string
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		dst := filepath.Join(tmpDir, filepath.Base(fh.Filename))
		out, err := os.Create(dst)
		if err == nil {
			_, err = io.Copy(out, f)
			_ = out.Close()
		}
		_ = f.Close()
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		t, err := themes.Import(s.themeDir, dst)
		if err != nil {
			errs = append(errs, err.Error())
		} else {
			imported = append(imported, t)
		}
	}
	if len(imported) > 0 {
		s.sse.broadcast("themes:changed", nil)
	}
	writeJSON(w, http.StatusOK, map[string]any{"themes": imported, "errors": errs})
}

func (s *webServer) registerDownload(path, filename string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	s.dlMu.Lock()
	now := time.Now()
	for k, v := range s.downloads {
		if now.After(v.expires) {
			_ = os.Remove(v.path)
			delete(s.downloads, k)
		}
	}
	s.downloads[token] = downloadEntry{path: path, filename: filename, expires: now.Add(10 * time.Minute)}
	s.dlMu.Unlock()
	return "/api/download/" + token
}

func (s *webServer) handleDownload(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.URL.Path, "/api/download/")
	s.dlMu.Lock()
	entry, ok := s.downloads[token]
	s.dlMu.Unlock()
	if !ok || time.Now().After(entry.expires) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(entry.filename)+`"`)
	http.ServeFile(w, r, entry.path)
}

func (s *webServer) handleRPC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	start := time.Now()
	method := strings.TrimPrefix(r.URL.Path, "/api/rpc/")
	clientID := r.Header.Get("X-MarkGo-Client-Id")
	cid := shortClientID(clientID)

	var req struct {
		Args []json.RawMessage `json:"args"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&req); err != nil {
		log.Printf("[RPC] BAD_JSON method=%s client=%s err=%v", method, cid, err)
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "无效的 JSON 请求"})
		return
	}

	user, _ := s.auth.currentUser(r)
	data, err := s.dispatchRPC(user, clientID, method, req.Args)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		log.Printf("[RPC] ERR method=%s client=%s duration=%dms err=%v", method, cid, elapsed, err)
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if m, ok := data.(map[string]any); ok {
		if okVal, hasOK := m["ok"].(bool); hasOK && !okVal {
			log.Printf("[RPC] FAIL method=%s client=%s duration=%dms err=%v", method, cid, elapsed, m["error"])
		} else if method != "ai/set-active-doc" || elapsed >= 200 {
			log.Printf("[RPC] OK method=%s client=%s duration=%dms", method, cid, elapsed)
		}
	} else if method != "ai/set-active-doc" || elapsed >= 200 {
		log.Printf("[RPC] OK method=%s client=%s duration=%dms", method, cid, elapsed)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": data})
}

func decodeArg[T any](args []json.RawMessage, idx int) (T, error) {
	var v T
	if idx >= len(args) || len(args[idx]) == 0 || string(args[idx]) == "null" {
		return v, nil
	}
	err := json.Unmarshal(args[idx], &v)
	return v, err
}

func (s *webServer) dispatchRPC(user PublicUser, clientID, method string, args []json.RawMessage) (any, error) {
	switch method {
	// ---------- 设置 ----------
	case "settings/get":
		cfg := s.store.Get()
		if cfg.LastWorkspace == "" || !isWithin(cfg.LastWorkspace, s.jail.workspace) || filepath.Clean(cfg.LastWorkspace) == s.jail.workspace {
			cfg.LastWorkspace = s.defaultWorkspaceDir()
		}
		return cfg, nil
	case "settings/set":
		patch, err := decodeArg[map[string]json.RawMessage](args, 0)
		if err != nil {
			return nil, err
		}
		// 多用户/多标签页模式下，工作区与当前打开文件由浏览器客户端各自维护，不写入全局 settings.json
		delete(patch, "lastWorkspace")
		delete(patch, "lastFile")
		delete(patch, "recentWorkspaces")
		if len(patch) == 0 {
			return s.store.Get(), nil
		}
		next, err := s.store.Set(patch)
		if err != nil {
			return nil, err
		}
		s.backup.Reconfigure()
		s.sse.broadcast("settings:changed", nil)
		return next, nil

	// ---------- 主题 ----------
	case "themes/list":
		return themes.List(s.themeDir), nil
	case "themes/remove":
		id, _ := decodeArg[string](args, 0)
		if err := themes.Remove(s.themeDir, id); err != nil {
			return nil, err
		}
		s.sse.broadcast("themes:changed", nil)
		return nil, nil

	// ---------- 文件系统（全部受路径沙箱约束） ----------
	case "fs/open-folder":
		return s.activeWorkspaceDir(), nil
	case "fs/list-tree":
		root, _ := decodeArg[string](args, 0)
		if root == "" {
			root = s.activeWorkspaceDir()
		}
		safe, err := s.jail.resolve(root, false)
		if err != nil {
			return nil, err
		}
		if err := s.checkPathAccess(user, safe, false); err != nil {
			return nil, err
		}
		return files.ListTree(safe, s.store.Get().ShowHiddenFiles), nil
	case "fs/read":
		p, _ := decodeArg[string](args, 0)
		safe, err := s.jail.resolve(p, true)
		if err != nil {
			return nil, err
		}
		if err := s.checkPathAccess(user, safe, false); err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(safe)
		if err != nil {
			return nil, err
		}
		sess := s.session(clientID)
		sess.docMu.Lock()
		sess.docHashes[safe] = sha256.Sum256(raw)
		sess.docMu.Unlock()
		return string(raw), nil
	case "fs/write":
		p, _ := decodeArg[string](args, 0)
		content, _ := decodeArg[string](args, 1)
		safe, err := s.jail.resolve(p, true)
		if err != nil {
			return nil, err
		}
		if err := s.checkPathAccess(user, safe, true); err != nil {
			return nil, err
		}
		sess := s.session(clientID)
		// 乐观锁：若其他成员在当前会话上次读取/保存后修改了该文件，阻止静默覆盖
		sess.docMu.Lock()
		expectedHash, hasExpected := sess.docHashes[safe]
		sess.docMu.Unlock()
		if hasExpected && safe != s.jail.scratch {
			if diskRaw, readErr := os.ReadFile(safe); readErr == nil {
				if sha256.Sum256(diskRaw) != expectedHash {
					return nil, errors.New("文件已被其他成员修改，请先刷新文件后再保存（已阻止覆盖）")
				}
			}
		}
		if err := os.MkdirAll(filepath.Dir(safe), 0o755); err != nil {
			return nil, err
		}
		rawBytes := []byte(content)
		if err := os.WriteFile(safe, rawBytes, 0o644); err != nil {
			return nil, err
		}
		sess.docMu.Lock()
		sess.docHashes[safe] = sha256.Sum256(rawBytes)
		sess.docMu.Unlock()
		if st, err := s.historyStore(); err == nil {
			_, _ = st.SyncDocument(safe, content)
		}
		s.backup.NotifyChange(safe)
		return nil, nil
	case "fs/create":
		dir, _ := decodeArg[string](args, 0)
		name, _ := decodeArg[string](args, 1)
		kind, _ := decodeArg[string](args, 2)
		safeDir, err := s.jail.resolve(dir, false)
		if err != nil {
			return nil, err
		}
		if err := s.checkPathAccess(user, safeDir, true); err != nil {
			return nil, err
		}
		created, err := files.CreateEntry(safeDir, name, kind)
		if err != nil {
			return nil, err
		}
		if kind == "file" {
			if st, err := s.historyStore(); err == nil {
				_, _ = st.SyncDocument(created, "")
			}
			s.backup.NotifyChange(created)
		}
		return created, nil
	case "fs/rename":
		p, _ := decodeArg[string](args, 0)
		name, _ := decodeArg[string](args, 1)
		safe, err := s.jail.resolve(p, false)
		if err != nil {
			return nil, err
		}
		if err := s.checkPathAccess(user, safe, true); err != nil {
			return nil, err
		}
		renamed, err := files.RenameEntry(safe, name)
		if err != nil {
			return nil, err
		}
		if st, err := s.historyStore(); err == nil {
			_ = st.MoveDocuments(safe, renamed)
		}
		s.backup.NotifyChange(renamed)
		return renamed, nil
	case "fs/move":
		p, _ := decodeArg[string](args, 0)
		destDir, _ := decodeArg[string](args, 1)
		safeSrc, err := s.jail.resolve(p, false)
		if err != nil {
			return nil, err
		}
		safeDst, err := s.jail.resolve(destDir, false)
		if err != nil {
			return nil, err
		}
		if err := s.checkPathAccess(user, safeSrc, true); err != nil {
			return nil, err
		}
		if err := s.checkPathAccess(user, safeDst, true); err != nil {
			return nil, err
		}
		srcRoot := s.jail.workspace
		if s.workspaces != nil {
			srcRoot = s.workspaces.workspaceRootFor(safeSrc)
		}
		res, err := files.MoveWithAssets(safeSrc, safeDst, srcRoot, s.store.Get().LocalAssetsDir)
		if err != nil {
			return nil, err
		}
		if st, err := s.historyStore(); err == nil {
			_ = st.MoveDocuments(safeSrc, res.Path)
		}
		s.backup.NotifyChange(res.Path)
		return res.Path, nil
	case "fs/remove":
		p, _ := decodeArg[string](args, 0)
		safe, err := s.jail.resolve(p, false)
		if err != nil {
			return nil, err
		}
		if err := s.checkPathAccess(user, safe, true); err != nil {
			return nil, err
		}
		if err := s.jail.trash(safe); err != nil {
			return nil, err
		}
		if st, err := s.historyStore(); err == nil {
			_ = st.RemoveDocuments(safe)
		}
		s.backup.NotifyChange(safe)
		return nil, nil
	case "fs/save-as":
		content, _ := decodeArg[string](args, 0)
		name, _ := decodeArg[string](args, 1)
		wsDir, _ := decodeArg[string](args, 2)
		name = files.SanitizeName(name)
		if name == "" {
			name = "未命名.md"
		}
		if !files.IsMarkdown(name) {
			name += ".md"
		}
		saveDir := s.activeWorkspaceDir()
		if wsDir != "" {
			if safeDir, err := s.jail.resolve(wsDir, false); err == nil {
				if st, err := os.Stat(safeDir); err == nil && st.IsDir() {
					saveDir = safeDir
				}
			}
		}
		if err := s.checkPathAccess(user, saveDir, true); err != nil {
			return nil, err
		}
		target := files.UniquePath(saveDir, name)
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			return nil, err
		}
		if st, err := s.historyStore(); err == nil {
			_, _ = st.SyncDocument(target, content)
		}
		s.backup.NotifyChange(target)
		return target, nil
	case "fs/exists":
		p, _ := decodeArg[string](args, 0)
		safe, err := s.jail.resolve(p, true)
		if err != nil || s.checkPathAccess(user, safe, false) != nil {
			return false, nil
		}
		_, err = os.Stat(safe)
		return err == nil, nil
	case "fs/scratch-path":
		if _, err := os.Stat(s.jail.scratch); err != nil {
			_ = os.WriteFile(s.jail.scratch, nil, 0o644)
		}
		return s.jail.scratch, nil

	// ---------- 历史记录 ----------
	case "history/document":
		p, _ := decodeArg[string](args, 0)
		safe, err := s.jail.resolve(p, true)
		if err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(safe)
		if err != nil {
			return nil, err
		}
		st, err := s.historyStore()
		if err != nil {
			return nil, err
		}
		return st.SyncDocument(safe, string(raw))
	case "history/list":
		docID, _ := decodeArg[string](args, 0)
		st, err := s.historyStore()
		if err != nil {
			return nil, err
		}
		return st.Conversations(docID)
	case "history/bind":
		sess := s.session(clientID)
		if !sess.chatMu.TryLock() {
			return nil, errors.New("请等待当前对话结束")
		}
		defer sess.chatMu.Unlock()
		id, _ := decodeArg[string](args, 0)
		p, _ := decodeArg[string](args, 1)
		safe, err := s.jail.resolve(p, true)
		if err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(safe)
		if err != nil {
			return nil, err
		}
		st, err := s.historyStore()
		if err != nil {
			return nil, err
		}
		doc, err := st.SyncDocument(safe, string(raw))
		if err != nil {
			return nil, err
		}
		if err := st.BindConversation(id, doc.ID); err != nil {
			return nil, err
		}
		return st.Conversation(id)
	case "history/delete":
		sess := s.session(clientID)
		if !sess.chatMu.TryLock() {
			return nil, errors.New("请等待当前对话结束")
		}
		defer sess.chatMu.Unlock()
		id, _ := decodeArg[string](args, 0)
		st, err := s.historyStore()
		if err != nil {
			return nil, err
		}
		return nil, st.DeleteConversation(id)
	case "history/load":
		sess := s.session(clientID)
		if !sess.chatMu.TryLock() {
			return nil, errors.New("请等待当前对话结束")
		}
		defer sess.chatMu.Unlock()
		id, _ := decodeArg[string](args, 0)
		st, err := s.historyStore()
		if err != nil {
			return nil, err
		}
		c, err := st.Conversation(id)
		if err != nil {
			return nil, err
		}
		cfg := s.store.Get()
		profile := cfg.ActiveAgent()
		if profile == nil || profile.ID != c.AgentID {
			return nil, errors.New("请先切换到此对话使用的模型，再恢复对话")
		}
		events, err := sess.ai.LoadSession("chat", c.SessionID, c.WorkingDirectory)
		return map[string]any{"conversation": c, "events": events}, err

	// ---------- 导出 ----------
	case "export/formats":
		if export.Detect(s.store.Get().Export.PandocPath).Found {
			return export.Formats, nil
		}
		// 容器未安装 Pandoc 时仅返回无需 Pandoc 的 PDF 格式，避免 Web 端展示不可用格式
		return export.Formats[:1], nil
	case "export/pandoc-status":
		p, _ := decodeArg[string](args, 0)
		return export.Detect(p), nil
	case "export/run":
		var req struct {
			Format   string `json:"format"`
			Markdown string `json:"markdown"`
			DocPath  string `json:"docPath"`
			Title    string `json:"title"`
		}
		req, err := decodeArg[struct {
			Format   string `json:"format"`
			Markdown string `json:"markdown"`
			DocPath  string `json:"docPath"`
			Title    string `json:"title"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		f, ok := export.FindFormat(req.Format)
		if !ok {
			return map[string]any{"error": "不支持的导出格式"}, nil
		}
		cfg := s.store.Get().Export
		pandoc := export.Detect(cfg.PandocPath)
		if !pandoc.Found {
			return map[string]any{"error": "容器内未安装 Pandoc，请使用完整镜像或导出 HTML / 打印 PDF"}, nil
		}
		docDir := s.jail.workspace
		if req.DocPath != "" {
			if safe, err := s.jail.resolve(req.DocPath, true); err == nil {
				docDir = filepath.Dir(safe)
			}
		}
		name := files.SanitizeName(req.Title)
		if name == "" {
			name = "export"
		}
		tmpFile, err := os.CreateTemp("", "markgo-export-*."+f.Ext)
		if err != nil {
			return map[string]any{"error": err.Error()}, nil
		}
		outPath := tmpFile.Name()
		_ = tmpFile.Close()
		opts := export.Options{
			TOC:            cfg.TOC,
			NumberSections: cfg.NumberSections,
			ExtraArgs:      cfg.ExtraArgs,
			FormatArgs:     cfg.FormatArgs,
			HTMLCSS:        cfg.HTMLCSS,
			HTMLEmbed:      cfg.HTMLEmbed,
		}
		pArgs, err := export.Args(f, opts, req.Markdown, docDir, outPath, name, pandoc.Version)
		if err != nil {
			_ = os.Remove(outPath)
			return map[string]any{"error": err.Error()}, nil
		}
		if err := export.Run(context.Background(), pandoc.Path, pArgs, req.Markdown, docDir); err != nil {
			_ = os.Remove(outPath)
			return map[string]any{"error": err.Error()}, nil
		}
		dlURL := s.registerDownload(outPath, name+"."+f.Ext)
		return map[string]any{"path": outPath, "downloadUrl": dlURL, "filename": name + "." + f.Ext}, nil

	// ---------- 图片 ----------
	case "image/upload-paths":
		paths, _ := decodeArg[[]string](args, 0)
		docPath, _ := decodeArg[string](args, 1)
		safeDoc, _ := s.jail.resolve(docPath, true)
		var safePaths []string
		for _, p := range paths {
			if sp, err := s.jail.resolve(p, false); err == nil {
				safePaths = append(safePaths, sp)
			}
		}
		return s.uploader.UploadPaths(safePaths, safeDoc), nil
	case "image/upload-buffer":
		b64, _ := decodeArg[string](args, 0)
		ext, _ := decodeArg[string](args, 1)
		docPath, _ := decodeArg[string](args, 2)
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return images.UploadResult{URLs: []string{}, Error: "图片数据解码失败"}, nil
		}
		safeDoc := filepath.Join(s.defaultWorkspaceDir(), "placeholder.md")
		if docPath != "" {
			if sp, err := s.jail.resolve(docPath, true); err == nil {
				safeDoc = sp
			}
		}
		if err := s.checkPathAccess(user, safeDoc, true); err != nil {
			return images.UploadResult{URLs: []string{}, Error: err.Error()}, nil
		}
		return s.uploader.UploadBuffer(raw, ext, safeDoc), nil
	case "image/test-picgo":
		return s.uploader.TestPicgo(), nil
	case "image/upload-to-host":
		src, _ := decodeArg[string](args, 0)
		docPath, _ := decodeArg[string](args, 1)
		safeDoc, _ := s.jail.resolve(docPath, true)
		return s.uploader.UploadToHost(src, safeDoc), nil
	case "image/download":
		src, _ := decodeArg[string](args, 0)
		docPath, _ := decodeArg[string](args, 1)
		safeDoc, _ := s.jail.resolve(docPath, true)
		return s.uploader.DownloadToAssets(src, safeDoc), nil
	case "image/generate":
		req, err := decodeArg[imagegen.Request](args, 0)
		if err != nil {
			return nil, err
		}
		return imagegen.GenerateWithOptions(s.store.Get().ImageGen, req), nil
	case "image/capabilities":
		provider, _ := decodeArg[string](args, 0)
		model, _ := decodeArg[string](args, 1)
		return imagegen.GetCapabilities(provider, model), nil
	case "image/read-reference":
		src, _ := decodeArg[string](args, 0)
		docPath, _ := decodeArg[string](args, 1)
		safeDoc, _ := s.jail.resolve(docPath, true)
		return imagegen.LoadReference(src, safeDoc), nil

	// ---------- 微信发布 ----------
	case "wechat/test":
		return s.wechat.TestConnection(), nil
	case "wechat/publish":
		input, err := decodeArg[wechat.DraftInput](args, 0)
		if err != nil {
			return nil, err
		}
		return s.wechat.PublishDraft(input), nil

	// ---------- 备份 ----------
	case "backup/status":
		return s.backup.Status(), nil
	case "backup/test":
		return s.backup.TestConnection(context.Background()), nil
	case "backup/run":
		return s.backup.Run(context.Background(), s.jail.workspace), nil

	// ---------- AI（OpenAI 兼容，按 Tab 隔离） ----------
	case "ai/start":
		sess := s.session(clientID)
		info, err := sess.ai.Start()
		if err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		return map[string]any{"ok": true, "info": info}, nil
	case "ai/stop":
		s.session(clientID).ai.Stop()
		return nil, nil
	case "ai/prompt":
		input, err := decodeArg[acp.PromptInput](args, 0)
		if err != nil {
			return nil, err
		}
		sess := s.session(clientID)
		if input.Channel == "chat" {
			return s.promptChat(sess, input), nil
		}
		stop, err := sess.ai.Prompt(input)
		if err != nil {
			return map[string]any{"ok": false, "error": err.Error()}, nil
		}
		return map[string]any{"ok": true, "stopReason": stop}, nil
	case "ai/cancel":
		ch, _ := decodeArg[string](args, 0)
		s.session(clientID).ai.Cancel(ch)
		return nil, nil
	case "ai/respond-permission":
		reqID, _ := decodeArg[string](args, 0)
		optID, _ := decodeArg[*string](args, 1)
		s.session(clientID).ai.RespondPermission(reqID, optID)
		return nil, nil
	case "ai/resolve-write":
		reqID, _ := decodeArg[string](args, 0)
		accepted, _ := decodeArg[bool](args, 1)
		content, _ := decodeArg[*string](args, 2)
		s.session(clientID).ai.ResolveWrite(reqID, accepted, content)
		return nil, nil
	case "ai/set-active-doc":
		p, _ := decodeArg[*string](args, 0)
		md, _ := decodeArg[string](args, 1)
		s.session(clientID).ai.SetActiveDoc(p, md)
		return nil, nil
	case "ai/mark-saved":
		p, _ := decodeArg[string](args, 0)
		md, _ := decodeArg[string](args, 1)
		s.session(clientID).ai.MarkSaved(p, md)
		return nil, nil

	// ---------- 应用信息 ----------
	case "app/info":
		return map[string]any{
			"version":  serverVersion,
			"wails":    "web-server",
			"go":       strings.TrimPrefix(runtime.Version(), "go"),
			"platform": runtime.GOOS + "/" + runtime.GOARCH,
			"homepage": update.RepoURL,
		}, nil

	default:
		return nil, errors.New("未知的 RPC 方法：" + method)
	}
}

func (s *webServer) promptChat(sess *clientSession, input acp.PromptInput) map[string]any {
	if !sess.chatMu.TryLock() {
		return map[string]any{"ok": false, "error": "请等待当前对话结束"}
	}
	defer sess.chatMu.Unlock()

	st, err := s.historyStore()
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	cfg := s.store.Get()
	profile := cfg.ActiveAgent()
	if profile == nil {
		return map[string]any{"ok": false, "error": "请先在设置中配置 OpenAI 兼容模型"}
	}
	safeDoc, err := s.jail.resolve(input.DocPath, true)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	raw, err := os.ReadFile(safeDoc)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	d, err := st.SyncDocument(safeDoc, string(raw))
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}

	var c history.Conversation
	if input.ConversationID != "" {
		c, err = st.Conversation(input.ConversationID)
		if err == nil && (c.AgentID != profile.ID || c.DocumentID != d.ID) {
			err = errors.New("对话与当前文章或模型不匹配，请新建对话")
		}
	} else {
		title := strings.TrimSpace(input.Title)
		if title == "" {
			title = strings.TrimSpace(input.Text)
		}
		if r := []rune(title); len(r) > 60 {
			title = string(r[:60])
		}
		c, err = st.NewConversation(d.ID, title, profile.ID, s.jail.workspace)
	}
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}

	input.DocPath = safeDoc
	input.ConversationID = c.ID
	input.SessionID, input.WorkingDirectory, input.Fresh = c.SessionID, c.WorkingDirectory, c.SessionID == ""
	input.SessionCreated = func(id string) error {
		if err := st.SetSession(c.ID, id); err != nil {
			return err
		}
		c.SessionID = id
		return nil
	}

	stop, err := sess.ai.Prompt(input)
	if c.SessionID != "" {
		if touchErr := st.SetSession(c.ID, c.SessionID); touchErr != nil {
			log.Printf("conversation timestamp: %v", touchErr)
		}
	}
	if saved, readErr := st.Conversation(c.ID); readErr == nil {
		c = saved
	}
	res := map[string]any{"ok": err == nil, "stopReason": stop, "conversation": &c}
	if err != nil {
		res["error"] = err.Error()
	}
	return res
}

func sniffsAsImage(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	return strings.HasPrefix(http.DetectContentType(head[:n]), "image/")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
