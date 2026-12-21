package backup

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quietseek/markgo/internal/settings"
)

func TestS3ProviderTestAndSync(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	var authHeader string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		authHeader = r.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/my-bucket" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<ListBucketResult></ListBucketResult>`))
			return
		}
		if r.Method == http.MethodPut {
			data, _ := io.ReadAll(r.Body)
			objects[r.URL.Path] = data
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method == http.MethodDelete {
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	cfg := settings.BackupConfig{
		Enabled:  true,
		Provider: "s3",
		S3: settings.S3BackupConfig{
			Endpoint:        srv.URL,
			Region:          "us-east-1",
			Bucket:          "my-bucket",
			AccessKeyID:     "AKIAEXAMPLE",
			SecretAccessKey: "SECRETKEY",
			Prefix:          "notes",
			ForcePathStyle:  true,
		},
	}

	p, err := NewProvider(cfg, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Test(context.Background()); err != nil {
		t.Fatalf("Test failed: %v", err)
	}

	up, del, err := p.Sync(context.Background(), SyncRequest{
		Uploads: []FileUpload{
			{RelPath: "hello.md", Content: []byte("# Hello")},
			{RelPath: "sub/中文 笔记.md", Content: []byte("内容")},
		},
	})
	if err != nil || up != 2 || del != 0 {
		t.Fatalf("Sync upload: up=%d del=%d err=%v", up, del, err)
	}
	if string(objects["/my-bucket/notes/hello.md"]) != "# Hello" {
		t.Fatalf("unexpected hello.md content: %q", objects["/my-bucket/notes/hello.md"])
	}
	if string(objects["/my-bucket/notes/sub/中文 笔记.md"]) != "内容" {
		t.Fatalf("unexpected chinese note content: %v", objects)
	}

	up, del, err = p.Sync(context.Background(), SyncRequest{
		Deletes: []string{"hello.md"},
	})
	if err != nil || up != 0 || del != 1 {
		t.Fatalf("Sync delete: up=%d del=%d err=%v", up, del, err)
	}
	if _, ok := objects["/my-bucket/notes/hello.md"]; ok {
		t.Fatal("expected hello.md to be deleted")
	}
}

func TestWebDAVProviderTestAndSync(t *testing.T) {
	var mu sync.Mutex
	dirs := map[string]bool{}
	files := map[string][]byte{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "alice" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "PROPFIND":
			w.WriteHeader(http.StatusMultiStatus)
		case "MKCOL":
			if dirs[r.URL.Path] {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			dirs[r.URL.Path] = true
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			data, _ := io.ReadAll(r.Body)
			files[r.URL.Path] = data
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			delete(files, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	cfg := settings.BackupConfig{
		Enabled:  true,
		Provider: "webdav",
		WebDAV: settings.WebDAVBackupConfig{
			URL:        srv.URL + "/dav",
			Username:   "alice",
			Password:   "secret",
			RemotePath: "MarkGo",
		},
	}

	p, err := NewProvider(cfg, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Test(context.Background()); err != nil {
		t.Fatalf("Test failed: %v", err)
	}
	up, del, err := p.Sync(context.Background(), SyncRequest{
		Uploads: []FileUpload{{RelPath: "dir/a.md", Content: []byte("abc")}},
	})
	if err != nil || up != 1 || del != 0 {
		t.Fatalf("Sync failed: up=%d del=%d err=%v", up, del, err)
	}
	if !dirs["/dav/MarkGo/"] || !dirs["/dav/MarkGo/dir/"] {
		t.Fatalf("expected MKCOL dirs, got %v", dirs)
	}
	if string(files["/dav/MarkGo/dir/a.md"]) != "abc" {
		t.Fatalf("unexpected file: %v", files)
	}
}

func TestGitHubProviderAtomicCommitAndEmptyRepo(t *testing.T) {
	var mu sync.Mutex
	initialized := false
	blobs := map[string]string{}
	var lastTreeEntries []map[string]any
	var refUpdatedTo string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ghp_test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/u/notes":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"full_name":   "u/notes",
				"permissions": map[string]bool{"push": true},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/u/notes/git/ref/heads/main":
			if !initialized {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "Git Repository is empty."})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "commit1"}})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/repos/u/notes/contents/"):
			initialized = true
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "commit1"}})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/u/notes/git/commits/commit1":
			_ = json.NewEncoder(w).Encode(map[string]any{"tree": map[string]string{"sha": "tree1"}})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/u/notes/git/blobs":
			var body struct {
				Content string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := base64.StdEncoding.DecodeString(body.Content)
			sha := "blob-" + string(raw)
			blobs[sha] = string(raw)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/u/notes/git/trees":
			var body struct {
				Tree []map[string]any `json:"tree"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			lastTreeEntries = body.Tree
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "tree2"})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/u/notes/git/commits":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": "commit2"})
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/u/notes/git/refs/heads/main":
			var body struct {
				SHA string `json:"sha"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			refUpdatedTo = body.SHA
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": body.SHA}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := settings.BackupConfig{
		Enabled:  true,
		Provider: "github",
		GitHub: settings.GitHubBackupConfig{
			Repo:       "u/notes",
			Branch:     "main",
			Token:      "ghp_test",
			RemotePath: "backup",
			APIBaseURL: srv.URL,
		},
	}
	p, err := NewProvider(cfg, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Test(context.Background()); err != nil {
		t.Fatalf("Test failed: %v", err)
	}

	// Empty repo initializes with first file, then commits second file atomically
	up, del, err := p.Sync(context.Background(), SyncRequest{
		Uploads: []FileUpload{
			{RelPath: "a.md", Content: []byte("A")},
			{RelPath: "b.md", Content: []byte("B")},
		},
	})
	if err != nil || up != 2 || del != 0 {
		t.Fatalf("Sync failed: up=%d del=%d err=%v", up, del, err)
	}
	if refUpdatedTo != "commit2" || len(lastTreeEntries) != 1 || lastTreeEntries[0]["path"] != "backup/b.md" {
		t.Fatalf("unexpected git state: ref=%q entries=%v", refUpdatedTo, lastTreeEntries)
	}
}

func TestManagerIncrementalBackupAndDebounce(t *testing.T) {
	ws := t.TempDir()
	dataDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(ws, "note1.md"), []byte("v1"), 0o644)
	_ = os.MkdirAll(filepath.Join(ws, ".git"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, ".git", "HEAD"), []byte("ref"), 0o644)

	var mu sync.Mutex
	putCount := 0
	delCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			putCount++
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delCount++
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	cfg := settings.BackupConfig{
		Enabled:    true,
		Provider:   "s3",
		AutoOnSave: true,
		SyncDelete: true,
		S3: settings.S3BackupConfig{
			Endpoint:        srv.URL,
			Region:          "us-east-1",
			Bucket:          "b",
			AccessKeyID:     "k",
			SecretAccessKey: "s",
			ForcePathStyle:  true,
		},
	}

	doneCh := make(chan Status, 8)
	mgr := NewManager(Host{
		DataDir:   dataDir,
		Config:    func() settings.BackupConfig { return cfg },
		Workspace: func() string { return ws },
		Client:    srv.Client(),
		OnStatus: func(s Status) {
			if s.State == "success" || s.State == "error" {
				doneCh <- s
			}
		},
	})
	mgr.debounceDelay = 30 * time.Millisecond
	defer mgr.Stop()

	// First run: uploads note1.md, ignores .git/HEAD
	res := mgr.Run(context.Background(), ws)
	if !res.OK || res.Uploaded != 1 || res.Skipped != 0 {
		t.Fatalf("first run: %+v", res)
	}
	<-doneCh

	// Second run without changes: 0 uploads, 1 skipped
	res = mgr.Run(context.Background(), ws)
	if !res.OK || res.Uploaded != 0 || res.Skipped != 1 {
		t.Fatalf("second run: %+v", res)
	}
	<-doneCh

	// Modify note1.md and trigger debounced auto-backup
	_ = os.WriteFile(filepath.Join(ws, "note1.md"), []byte("v2"), 0o644)
	mgr.NotifyChange(filepath.Join(ws, "note1.md"))

	select {
	case st := <-doneCh:
		if st.State != "success" || st.Uploaded != 1 {
			t.Fatalf("debounced status: %+v", st)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for debounced auto-backup")
	}

	// Delete note1.md and run: should sync delete
	_ = os.Remove(filepath.Join(ws, "note1.md"))
	res = mgr.Run(context.Background(), ws)
	if !res.OK || res.Deleted != 1 {
		t.Fatalf("delete run: %+v", res)
	}
	if putCount != 2 || delCount != 1 {
		t.Fatalf("counts: put=%d del=%d", putCount, delCount)
	}
}
