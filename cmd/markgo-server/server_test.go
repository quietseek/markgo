package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/quietseek/markgo/internal/settings"
)

func TestPathJailBlocksEscape(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "ws")
	data := filepath.Join(base, "data")
	jail, err := newPathJail(ws, data)
	if err != nil {
		t.Fatalf("newPathJail: %v", err)
	}

	if _, err := jail.resolve(filepath.Join(ws, "note.md"), false); err != nil {
		t.Fatalf("expected inside path allowed, got: %v", err)
	}
	if _, err := jail.resolve(filepath.Join(ws, "..", "secret.txt"), false); err == nil {
		t.Fatalf("expected parent traversal blocked")
	}
	if _, err := jail.resolve("/etc/passwd", false); err == nil {
		t.Fatalf("expected absolute outside path blocked")
	}
	if _, err := jail.resolve(jail.scratch, true); err != nil {
		t.Fatalf("expected scratch path allowed when allowScratch=true, got: %v", err)
	}
}

func TestAuthAndRPCRoundtrip(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "ws")
	data := filepath.Join(base, "data")
	static := filepath.Join(base, "static")
	_ = os.MkdirAll(static, 0o755)
	_ = os.WriteFile(filepath.Join(static, "index.html"), []byte("<html>markgo</html>"), 0o644)

	jail, err := newPathJail(ws, data)
	if err != nil {
		t.Fatalf("newPathJail: %v", err)
	}
	store := settings.New(jail.dataDir, settings.NewFileOrEnvKeyBox("test-secret", ""))
	appDB, err := openAppDB(jail.dataDir)
	if err != nil {
		t.Fatalf("openAppDB: %v", err)
	}
	defer appDB.Close()
	users, err := newUserStore(appDB, jail.dataDir)
	if err != nil {
		t.Fatalf("newUserStore: %v", err)
	}
	if err := users.bootstrapFromEnv("", "", "", "alice@example.com:pass123"); err != nil {
		t.Fatalf("bootstrapFromEnv: %v", err)
	}
	workspaces, err := newWorkspaceStore(appDB, jail.workspace)
	if err != nil {
		t.Fatalf("newWorkspaceStore: %v", err)
	}
	auth := newAuthManager(users, "test-secret")
	srv := newWebServer(jail, store, auth, workspaces, static)
	defer srv.shutdown()

	ts := httptest.NewServer(srv.routes())
	defer ts.Close()

	// 1. 未登录调用 RPC 应返回 401
	resp, err := http.Post(ts.URL+"/api/rpc/settings/get", "application/json", bytes.NewBufferString(`{"args":[]}`))
	if err != nil {
		t.Fatalf("post rpc: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	// 2. 登录获取 Cookie
	loginResp, err := http.Post(ts.URL+"/api/auth/login", "application/json", bytes.NewBufferString(`{"email":"alice@example.com","password":"pass123"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 login, got %d", loginResp.StatusCode)
	}
	cookies := loginResp.Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie")
	}

	// 3. 带 Cookie 写文件并读回
	callRPC := func(method string, args ...any) map[string]any {
		body, _ := json.Marshal(map[string]any{"args": args})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/rpc/"+method, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-MarkGo-Client-Id", "tab-1")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("rpc %s: %v", method, err)
		}
		defer r.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(r.Body).Decode(&out)
		return out
	}

	notePath := filepath.Join(jail.workspace, "hello.md")
	if out := callRPC("fs/write", notePath, "# Hello Web"); out["ok"] != true {
		t.Fatalf("fs/write failed: %+v", out)
	}
	out := callRPC("fs/read", notePath)
	if out["ok"] != true || out["data"] != "# Hello Web" {
		t.Fatalf("fs/read mismatch: %+v", out)
	}
	// 4. 越权读取应失败
	if escape := callRPC("fs/read", "/etc/passwd"); escape["ok"] != false {
		t.Fatalf("expected escape fs/read to fail, got: %+v", escape)
	}
}

func TestOptimisticLockDetectsConflict(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "ws")
	data := filepath.Join(base, "data")
	static := filepath.Join(base, "static")
	_ = os.MkdirAll(static, 0o755)

	jail, err := newPathJail(ws, data)
	if err != nil {
		t.Fatalf("newPathJail: %v", err)
	}
	store := settings.New(jail.dataDir, settings.NewFileOrEnvKeyBox("k", ""))
	appDB, _ := openAppDB(jail.dataDir)
	defer appDB.Close()
	users, _ := newUserStore(appDB, jail.dataDir)
	workspaces, _ := newWorkspaceStore(appDB, jail.workspace)
	auth := newAuthManager(users, "k")
	srv := newWebServer(jail, store, auth, workspaces, static)
	defer srv.shutdown()

	note := filepath.Join(jail.workspace, "shared.md")
	_ = os.WriteFile(note, []byte("v1"), 0o644)

	callAs := func(clientID, method string, args ...any) (any, error) {
		rawArgs := make([]json.RawMessage, len(args))
		for i, a := range args {
			b, _ := json.Marshal(a)
			rawArgs[i] = b
		}
		return srv.dispatchRPC(PublicUser{Email: "anonymous", Role: roleAdmin}, clientID, method, rawArgs)
	}

	// Alice 和 Bob 同时打开 v1
	if _, err := callAs("alice", "fs/read", note); err != nil {
		t.Fatalf("alice read: %v", err)
	}
	if _, err := callAs("bob", "fs/read", note); err != nil {
		t.Fatalf("bob read: %v", err)
	}

	// Alice 先保存 v2
	if _, err := callAs("alice", "fs/write", note, "v2-by-alice"); err != nil {
		t.Fatalf("alice write: %v", err)
	}

	// Bob 基于旧版 v1 尝试保存，应触发冲突拦截
	if _, err := callAs("bob", "fs/write", note, "v2-by-bob"); err == nil {
		t.Fatalf("expected conflict error when bob writes stale version")
	}

	// Bob 重新读取后再保存应成功
	if _, err := callAs("bob", "fs/read", note); err != nil {
		t.Fatalf("bob re-read: %v", err)
	}
	if _, err := callAs("bob", "fs/write", note, "v3-by-bob"); err != nil {
		t.Fatalf("bob write after refresh: %v", err)
	}
}

func TestUserManagementRBAC(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "ws")
	data := filepath.Join(base, "data")
	static := filepath.Join(base, "static")
	_ = os.MkdirAll(static, 0o755)

	jail, _ := newPathJail(ws, data)
	appDB, err := openAppDB(jail.dataDir)
	if err != nil {
		t.Fatalf("openAppDB: %v", err)
	}
	defer appDB.Close()
	users, err := newUserStore(appDB, jail.dataDir)
	if err != nil {
		t.Fatalf("newUserStore: %v", err)
	}
	store := settings.New(jail.dataDir, settings.NewFileOrEnvKeyBox("s", ""))
	workspaces, _ := newWorkspaceStore(appDB, jail.workspace)
	auth := newAuthManager(users, "s")
	srv := newWebServer(jail, store, auth, workspaces, static)
	defer srv.shutdown()

	ts := httptest.NewServer(srv.routes())
	defer ts.Close()

	doReq := func(method, path string, cookies []*http.Cookie, payload any) (*http.Response, map[string]any) {
		var body []byte
		if payload != nil {
			body, _ = json.Marshal(payload)
		}
		req, _ := http.NewRequest(method, ts.URL+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}

	// 1. 初始免登模式下创建首个管理员，应自动签发管理员会话 Cookie 并开启鉴权
	resp, out := doReq(http.MethodPost, "/api/users", nil, map[string]any{
		"email":       "admin@example.com",
		"displayName": "团队管理员",
		"password":    "admin123",
		"role":        "admin",
	})
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("create first admin failed: status=%d out=%+v", resp.StatusCode, out)
	}
	adminCookies := resp.Cookies()
	if len(adminCookies) == 0 {
		t.Fatalf("expected auto-login cookie for first admin")
	}

	// 2. 管理员创建普通成员 bob
	resp, out = doReq(http.MethodPost, "/api/users", adminCookies, map[string]any{
		"email":       "bob@example.com",
		"displayName": "Bob",
		"password":    "bob12345",
		"role":        "member",
	})
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("create member failed: %+v", out)
	}

	// 3. bob 登录，不能列出或删除用户（403）
	bobLogin, _ := doReq(http.MethodPost, "/api/auth/login", nil, map[string]any{
		"email":    "bob@example.com",
		"password": "bob12345",
	})
	bobCookies := bobLogin.Cookies()
	resp, _ = doReq(http.MethodGet, "/api/users", bobCookies, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for member listing users, got %d", resp.StatusCode)
	}

	// 4. bob 修改自己的密码成功
	resp, out = doReq(http.MethodPost, "/api/users/me/password", bobCookies, map[string]any{
		"oldPassword": "bob12345",
		"newPassword": "bobNew999",
	})
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("bob change password failed: %+v", out)
	}

	// 5. 管理员禁用 bob，bob 的已有 Cookie 立即失效（401）
	resp, out = doReq(http.MethodPatch, "/api/users/bob@example.com", adminCookies, map[string]any{
		"disabled": true,
	})
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("disable bob failed: %+v", out)
	}
	resp, _ = doReq(http.MethodPost, "/api/rpc/settings/get", bobCookies, map[string]any{"args": []any{}})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for disabled user, got %d", resp.StatusCode)
	}

	// 6. 不能删除或降级最后一个管理员
	resp, out = doReq(http.MethodPatch, "/api/users/admin@example.com", adminCookies, map[string]any{
		"role": "member",
	})
	if resp.StatusCode == http.StatusOK || out["ok"] == true {
		t.Fatalf("expected demoting last admin to fail")
	}

	// 7. 管理员删除 bob 成功
	resp, out = doReq(http.MethodDelete, "/api/users/bob@example.com", adminCookies, nil)
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("delete bob failed: %+v", out)
	}
}

func TestWorkspaceManagementAndIsolation(t *testing.T) {
	base := t.TempDir()
	wsDir := filepath.Join(base, "ws")
	data := filepath.Join(base, "data")
	static := filepath.Join(base, "static")
	_ = os.MkdirAll(static, 0o755)

	jail, err := newPathJail(wsDir, data)
	if err != nil {
		t.Fatalf("newPathJail: %v", err)
	}
	appDB, err := openAppDB(jail.dataDir)
	if err != nil {
		t.Fatalf("openAppDB: %v", err)
	}
	defer appDB.Close()
	users, _ := newUserStore(appDB, jail.dataDir)
	// 先在根目录放一篇旧文章，验证首次初始化会自动迁入 /workspace/default
	_ = os.WriteFile(filepath.Join(jail.workspace, "legacy.md"), []byte("# Legacy"), 0o644)

	workspaces, err := newWorkspaceStore(appDB, jail.workspace)
	if err != nil {
		t.Fatalf("newWorkspaceStore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspaces.defaultPath(), "legacy.md")); err != nil {
		t.Fatalf("expected legacy.md migrated into default workspace: %v", err)
	}
	store := settings.New(jail.dataDir, settings.NewFileOrEnvKeyBox("ws-secret", ""))
	auth := newAuthManager(users, "ws-secret")
	srv := newWebServer(jail, store, auth, workspaces, static)
	defer srv.shutdown()

	ts := httptest.NewServer(srv.routes())
	defer ts.Close()

	doReq := func(method, path string, payload any) (*http.Response, map[string]any) {
		var body []byte
		if payload != nil {
			body, _ = json.Marshal(payload)
		}
		req, _ := http.NewRequest(method, ts.URL+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}

	// 1. 默认应存在 default 知识库，且位于 /workspace/default
	resp, out := doReq(http.MethodGet, "/api/workspaces", nil)
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("list workspaces failed: %+v", out)
	}
	list := out["workspaces"].([]any)
	if len(list) != 1 {
		t.Fatalf("expected 1 default workspace, got %d", len(list))
	}
	defWS := list[0].(map[string]any)
	if filepath.Clean(defWS["path"].(string)) != filepath.Clean(workspaces.defaultPath()) {
		t.Fatalf("expected default path %s, got %s", workspaces.defaultPath(), defWS["path"])
	}

	// 2. 创建新知识库「工作笔记」，与 default 平级
	resp, out = doReq(http.MethodPost, "/api/workspaces", map[string]any{"name": "工作笔记"})
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("create workspace failed: %+v", out)
	}
	created := out["workspace"].(map[string]any)
	createdID := created["id"].(string)
	createdPath := created["path"].(string)
	if filepath.Dir(createdPath) != filepath.Dir(workspaces.defaultPath()) {
		t.Fatalf("expected sibling dir, default=%s created=%s", workspaces.defaultPath(), createdPath)
	}

	// 3. 验证默认知识库与新知识库完全隔离
	_ = os.WriteFile(filepath.Join(createdPath, "work.md"), []byte("# Work"), 0o644)

	_, defTreeOut := doReq(http.MethodPost, "/api/rpc/fs/list-tree", map[string]any{"args": []any{workspaces.defaultPath()}})
	defNodes := defTreeOut["data"].([]any)
	if len(defNodes) != 1 {
		t.Fatalf("expected only legacy.md in default workspace, got %+v", defNodes)
	}

	// 4. 跨知识库移动文档及随行附件
	_ = os.MkdirAll(filepath.Join(workspaces.defaultPath(), "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(workspaces.defaultPath(), "assets", "pic.png"), []byte("png"), 0o644)
	_ = os.WriteFile(filepath.Join(workspaces.defaultPath(), "legacy.md"), []byte("# Legacy\n![p](assets/pic.png)\n"), 0o644)
	resp, out = doReq(http.MethodPost, "/api/workspaces/move", map[string]any{
		"path":              filepath.Join(workspaces.defaultPath(), "legacy.md"),
		"targetWorkspaceId": createdID,
	})
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("cross-workspace move failed: status=%d out=%+v", resp.StatusCode, out)
	}
	if out["movedAssets"].(float64) != 1 {
		t.Fatalf("expected 1 moved asset, got %+v", out)
	}
	if _, err := os.Stat(filepath.Join(createdPath, "assets", "pic.png")); err != nil {
		t.Fatalf("expected pic.png moved into target workspace: %v", err)
	}

	// 5. 重命名知识库
	resp, out = doReq(http.MethodPatch, "/api/workspaces/"+createdID, map[string]any{"name": "项目文档"})
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("rename workspace failed: %+v", out)
	}
	if out["workspace"].(map[string]any)["name"] != "项目文档" {
		t.Fatalf("expected renamed workspace name, got %+v", out)
	}

	// 5. 不能删除默认知识库
	resp, out = doReq(http.MethodDelete, "/api/workspaces/default", nil)
	if resp.StatusCode == http.StatusOK || out["ok"] == true {
		t.Fatalf("expected deleting default workspace to fail")
	}

	// 7. 删除新建的知识库成功
	resp, out = doReq(http.MethodDelete, "/api/workspaces/"+createdID, nil)
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("delete workspace failed: %+v", out)
	}
}

func TestSearchAndTrash(t *testing.T) {
	base := t.TempDir()
	wsDir := filepath.Join(base, "ws")
	data := filepath.Join(base, "data")
	static := filepath.Join(base, "static")
	_ = os.MkdirAll(static, 0o755)

	jail, err := newPathJail(wsDir, data)
	if err != nil {
		t.Fatalf("newPathJail: %v", err)
	}
	appDB, err := openAppDB(jail.dataDir)
	if err != nil {
		t.Fatalf("openAppDB: %v", err)
	}
	defer appDB.Close()
	users, _ := newUserStore(appDB, jail.dataDir)
	workspaces, err := newWorkspaceStore(appDB, jail.workspace)
	if err != nil {
		t.Fatalf("newWorkspaceStore: %v", err)
	}
	store := settings.New(jail.dataDir, settings.NewFileOrEnvKeyBox("st-secret", ""))
	auth := newAuthManager(users, "st-secret")
	srv := newWebServer(jail, store, auth, workspaces, static)
	defer srv.shutdown()

	ts := httptest.NewServer(srv.routes())
	defer ts.Close()

	doReq := func(method, path string, payload any) (*http.Response, map[string]any) {
		var body []byte
		if payload != nil {
			body, _ = json.Marshal(payload)
		}
		req, _ := http.NewRequest(method, ts.URL+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}

	notePath := filepath.Join(workspaces.defaultPath(), "golang-guide.md")
	_ = os.WriteFile(notePath, []byte("# Go 并发指南\n使用 goroutine 和 channel 实现高并发。\n"), 0o644)

	// 1. 搜索全文关键词
	resp, out := doReq(http.MethodGet, "/api/search?q=goroutine&scope=all", nil)
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("search failed: %+v", out)
	}
	hits := out["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["matchType"] != "content" {
		t.Fatalf("unexpected search hits: %+v", hits)
	}

	// 2. 删除笔记进回收站，再从回收站列表查询并还原
	if err := jail.trash(notePath); err != nil {
		t.Fatalf("trash note: %v", err)
	}
	resp, out = doReq(http.MethodGet, "/api/trash", nil)
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("list trash failed: %+v", out)
	}
	items := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 trash item, got %+v", items)
	}
	trashName := items[0].(map[string]any)["name"].(string)

	resp, out = doReq(http.MethodPost, "/api/trash/restore", map[string]any{"name": trashName})
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("restore trash failed: %+v", out)
	}
	if _, err := os.Stat(notePath); err != nil {
		t.Fatalf("expected restored file at %s: %v", notePath, err)
	}
}
