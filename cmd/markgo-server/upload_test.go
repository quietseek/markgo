package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/quietseek/markgo/internal/settings"
)

func TestUploadFilesAndFolders(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "ws")
	data := filepath.Join(base, "data")
	static := filepath.Join(base, "static")
	_ = os.MkdirAll(static, 0o755)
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
	workspaces, err := newWorkspaceStore(appDB, jail.workspace)
	if err != nil {
		t.Fatalf("newWorkspaceStore: %v", err)
	}
	auth := newAuthManager(users, "test-secret")
	srv := newWebServer(jail, store, auth, workspaces, static)
	wsDir := workspaces.defaultPath()

	ts := httptest.NewServer(srv.routes())
	defer ts.Close()

	// 1. 上传单个文件和带嵌套子目录的文件夹（含图片与需要忽略的垃圾文件）
	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	if err := mw.WriteField("targetDir", wsDir); err != nil {
		t.Fatal(err)
	}
	addFile := func(relPath, content string) {
		t.Helper()
		_ = mw.WriteField("paths", relPath)
		fw, err := mw.CreateFormFile("files", filepath.Base(relPath))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(content))
	}

	addFile("hello.md", "# Hello")
	addFile("Book/chapter1.md", "# Chapter 1\n![](assets/pic.png)")
	addFile("Book/assets/pic.png", "PNGDATA")
	addFile("Book/.DS_Store", "junk")
	addFile("Book/.git/config", "gitjunk")
	addFile("../escape.md", "bad")
	_ = mw.Close()

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/upload", body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var res uploadResult
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.Uploaded != 3 || res.Skipped != 3 {
		t.Fatalf("expected uploaded=3 skipped=3, got %+v", res)
	}
	if res.FirstDocPath != filepath.Join(wsDir, "hello.md") {
		t.Fatalf("unexpected firstDocPath: %s", res.FirstDocPath)
	}

	// 验证落盘内容与目录结构
	gotChapter, err := os.ReadFile(filepath.Join(wsDir, "Book", "chapter1.md"))
	if err != nil || string(gotChapter) != "# Chapter 1\n![](assets/pic.png)" {
		t.Fatalf("chapter1.md mismatch: %q %v", string(gotChapter), err)
	}
	gotPic, err := os.ReadFile(filepath.Join(wsDir, "Book", "assets", "pic.png"))
	if err != nil || string(gotPic) != "PNGDATA" {
		t.Fatalf("pic.png mismatch: %q %v", string(gotPic), err)
	}
	if _, err := os.Stat(filepath.Join(wsDir, "Book", ".DS_Store")); !os.IsNotExist(err) {
		t.Fatalf(".DS_Store should have been skipped")
	}

	// 2. 再次上传同名文件 hello.md，应自动重命名为 hello (1).md 而不覆盖原文件
	body2 := &bytes.Buffer{}
	mw2 := multipart.NewWriter(body2)
	_ = mw2.WriteField("targetDir", wsDir)
	_ = mw2.WriteField("paths", "hello.md")
	fw2, _ := mw2.CreateFormFile("files", "hello.md")
	_, _ = fw2.Write([]byte("# Hello v2"))
	_ = mw2.Close()

	req2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/upload", body2)
	req2.Header.Set("Content-Type", mw2.FormDataContentType())
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on duplicate upload, got %d", resp2.StatusCode)
	}
	orig, _ := os.ReadFile(filepath.Join(wsDir, "hello.md"))
	dup, _ := os.ReadFile(filepath.Join(wsDir, "hello (1).md"))
	if string(orig) != "# Hello" || string(dup) != "# Hello v2" {
		t.Fatalf("collision rename failed: orig=%q dup=%q", string(orig), string(dup))
	}
}
