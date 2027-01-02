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

func TestWorkspacePermissionsAndReadWriteEnforcement(t *testing.T) {
	base := t.TempDir()
	wsDir := filepath.Join(base, "ws")
	dataDir := filepath.Join(base, "data")
	staticDir := filepath.Join(base, "static")
	_ = os.MkdirAll(staticDir, 0o755)

	jail, err := newPathJail(wsDir, dataDir)
	if err != nil {
		t.Fatalf("newPathJail: %v", err)
	}
	appDB, err := openAppDB(jail.dataDir)
	if err != nil {
		t.Fatalf("openAppDB: %v", err)
	}
	defer appDB.Close()

	// 验证统一 data.db 文件已创建
	if _, err := os.Stat(filepath.Join(jail.dataDir, "data.db")); err != nil {
		t.Fatalf("expected data.db to exist: %v", err)
	}

	users, err := newUserStore(appDB, jail.dataDir)
	if err != nil {
		t.Fatalf("newUserStore: %v", err)
	}
	if _, err := users.create("admin@example.com", "Admin", "pass123", roleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := users.create("reader@example.com", "Reader", "pass123", roleMember); err != nil {
		t.Fatal(err)
	}
	if _, err := users.create("writer@example.com", "Writer", "pass123", roleMember); err != nil {
		t.Fatal(err)
	}
	if _, err := users.create("outsider@example.com", "Outsider", "pass123", roleMember); err != nil {
		t.Fatal(err)
	}

	workspaces, err := newWorkspaceStore(appDB, jail.workspace)
	if err != nil {
		t.Fatalf("newWorkspaceStore: %v", err)
	}
	store := settings.New(jail.dataDir, settings.NewFileOrEnvKeyBox("perm-secret", ""))
	auth := newAuthManager(users, "perm-secret")
	srv := newWebServer(jail, store, auth, workspaces, staticDir)
	defer srv.shutdown()

	ts := httptest.NewServer(srv.routes())
	defer ts.Close()

	login := func(email string) []*http.Cookie {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"email": email, "password": "pass123"})
		resp, err := http.Post(ts.URL+"/api/auth/login", "application/json", bytes.NewReader(b))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("login %s failed: %v", email, err)
		}
		defer resp.Body.Close()
		return resp.Cookies()
	}

	doJSON := func(method, urlPath string, cookies []*http.Cookie, payload any) (int, map[string]any) {
		t.Helper()
		var body *bytes.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			body = bytes.NewReader(b)
		} else {
			body = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+urlPath, body)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, urlPath, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	adminC := login("admin@example.com")
	readerC := login("reader@example.com")
	writerC := login("writer@example.com")
	outsiderC := login("outsider@example.com")

	// 1. 管理员创建私有知识库并写入一篇文档
	code, res := doJSON(http.MethodPost, "/api/workspaces", adminC, map[string]any{"name": "核心文档", "visibility": "private"})
	if code != http.StatusOK {
		t.Fatalf("create private workspace failed: %d %+v", code, res)
	}
	wsObj := res["workspace"].(map[string]any)
	wsID := wsObj["id"].(string)
	wsPath := wsObj["path"].(string)
	docPath := filepath.Join(wsPath, "secret.md")
	_ = os.WriteFile(docPath, []byte("# Secret Spec"), 0o644)

	// 2. 配置权限：reader 只读，writer 读写，outsider 无权限
	code, res = doJSON(http.MethodPut, "/api/workspaces/"+wsID+"/permissions", adminC, map[string]any{
		"visibility": "private",
		"ownerEmail": "admin@example.com",
		"members": []map[string]string{
			{"email": "reader@example.com", "permission": "read"},
			{"email": "writer@example.com", "permission": "write"},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("set permissions failed: %d %+v", code, res)
	}

	// 3. outsider 不可见该私有知识库，也无法读取或搜索其中文档
	_, listOut := doJSON(http.MethodGet, "/api/workspaces", outsiderC, nil)
	if len(listOut["workspaces"].([]any)) != 1 {
		t.Fatalf("outsider should only see default workspace, got %+v", listOut["workspaces"])
	}
	_, rpcOut := doJSON(http.MethodPost, "/api/rpc/fs/read", outsiderC, map[string]any{"args": []any{docPath}})
	if rpcOut["ok"] != false {
		t.Fatalf("outsider should be blocked from reading private doc: %+v", rpcOut)
	}
	_, searchOut := doJSON(http.MethodGet, "/api/search?q=Secret&scope=all", outsiderC, nil)
	if len(searchOut["hits"].([]any)) != 0 {
		t.Fatalf("outsider should not see private doc in search: %+v", searchOut)
	}

	// 4. reader 可以列表看到（canWrite=false）、可以读、可以搜，但不能写/新建/修改权限
	_, listReader := doJSON(http.MethodGet, "/api/workspaces", readerC, nil)
	if len(listReader["workspaces"].([]any)) != 2 {
		t.Fatalf("reader should see 2 workspaces, got %+v", listReader["workspaces"])
	}
	_, rpcRead := doJSON(http.MethodPost, "/api/rpc/fs/read", readerC, map[string]any{"args": []any{docPath}})
	if rpcRead["ok"] != true {
		t.Fatalf("reader should be able to read doc: %+v", rpcRead)
	}
	_, rpcWrite := doJSON(http.MethodPost, "/api/rpc/fs/write", readerC, map[string]any{"args": []any{docPath, "hacked"}})
	if rpcWrite["ok"] != false {
		t.Fatalf("reader should be blocked from writing doc: %+v", rpcWrite)
	}
	codePerm, _ := doJSON(http.MethodPut, "/api/workspaces/"+wsID+"/permissions", readerC, map[string]any{"visibility": "shared", "members": []any{}})
	if codePerm != http.StatusForbidden {
		t.Fatalf("reader should get 403 updating permissions, got %d", codePerm)
	}

	// 5. writer 可以写入文档，但不能删除或修改工作区权限
	_, rpcWriterSave := doJSON(http.MethodPost, "/api/rpc/fs/write", writerC, map[string]any{"args": []any{docPath, "# Updated by Writer"}})
	if rpcWriterSave["ok"] != true {
		t.Fatalf("writer should be able to write doc: %+v", rpcWriterSave)
	}
	codeDel, _ := doJSON(http.MethodDelete, "/api/workspaces/"+wsID, writerC, nil)
	if codeDel != http.StatusForbidden {
		t.Fatalf("writer should get 403 deleting workspace, got %d", codeDel)
	}

	// 6. 普通成员自己新建的工作区归属自己，自己可管理权限，管理员也可全权访问
	code, writerWS := doJSON(http.MethodPost, "/api/workspaces", writerC, map[string]any{"name": "Writer 个人库"})
	if code != http.StatusOK {
		t.Fatalf("writer create own workspace failed: %d %+v", code, writerWS)
	}
	ownID := writerWS["workspace"].(map[string]any)["id"].(string)
	code, _ = doJSON(http.MethodGet, "/api/workspaces/"+ownID+"/permissions", writerC, nil)
	if code != http.StatusOK {
		t.Fatalf("owner should be able to view own workspace permissions, got %d", code)
	}
	code, _ = doJSON(http.MethodGet, "/api/workspaces/"+ownID+"/permissions", adminC, nil)
	if code != http.StatusOK {
		t.Fatalf("admin should be able to view any workspace permissions, got %d", code)
	}
}
