package images

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalModeCopiesIntoAssets(t *testing.T) {
	notes := t.TempDir()
	outside := t.TempDir()
	src := filepath.Join(outside, "pic.png")
	os.WriteFile(src, []byte("png"), 0o644)
	inside := filepath.Join(notes, "img", "in.png")
	os.MkdirAll(filepath.Dir(inside), 0o755)
	os.WriteFile(inside, []byte("png"), 0o644)

	u := &Uploader{Config: func() Config { return Config{Mode: "local", LocalAssetsDir: "assets"} }}
	doc := filepath.Join(notes, "post.md")
	res := u.UploadPaths([]string{src, inside, src}, doc)
	if !res.OK || len(res.URLs) != 3 {
		t.Fatalf("res=%+v", res)
	}
	want := []string{"assets/pic.png", "img/in.png", "assets/pic 2.png"}
	for i, w := range want {
		if res.URLs[i] != w {
			t.Fatalf("urls=%v want %v", res.URLs, want)
		}
	}
	buf := u.UploadBuffer([]byte("data"), "image/PNG!", doc)
	if !buf.OK || filepath.Dir(buf.URLs[0]) != "assets" || filepath.Ext(buf.URLs[0]) != ".imagepng" {
		t.Fatalf("buf=%+v", buf)
	}
	if r := u.UploadPaths([]string{src}, ""); r.OK {
		t.Fatal("unsaved document should fail in local mode")
	}
}

func TestLocalAssetsDirTemplatesAndCustomPaths(t *testing.T) {
	notes := t.TempDir()
	outside := t.TempDir()
	src := filepath.Join(outside, "cover.png")
	os.WriteFile(src, []byte("png"), 0o644)

	cases := []struct {
		name     string
		dir      string
		docName  string
		wantDir  string
		wantFile string
	}{
		{
			name:     "empty falls back to assets",
			dir:      "   ",
			docName:  "post.md",
			wantDir:  filepath.Join(notes, "assets"),
			wantFile: "assets/cover.png",
		},
		{
			name:     "doc filename assets",
			dir:      "${filename}.assets",
			docName:  "我的文章.md",
			wantDir:  filepath.Join(notes, "我的文章.assets"),
			wantFile: "我的文章.assets/cover.png",
		},
		{
			name:     "multi-dot and dollar filename",
			dir:      "./${fileName}.assets",
			docName:  "v1.2-$100.md",
			wantDir:  filepath.Join(notes, "v1.2-$100.assets"),
			wantFile: "v1.2-$100.assets/cover.png",
		},
		{
			name:     "nested custom dir with template",
			dir:      "images/${filename}",
			docName:  "guide.markdown",
			wantDir:  filepath.Join(notes, "images", "guide"),
			wantFile: "images/guide/cover.png",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := &Uploader{Config: func() Config { return Config{Mode: "local", LocalAssetsDir: tc.dir} }}
			doc := filepath.Join(notes, tc.docName)
			if got := u.assetsDir(doc); got != tc.wantDir {
				t.Fatalf("assetsDir=%q want %q", got, tc.wantDir)
			}
			res := u.UploadPaths([]string{src}, doc)
			if !res.OK || len(res.URLs) != 1 || res.URLs[0] != tc.wantFile {
				t.Fatalf("UploadPaths=%+v want %q", res, tc.wantFile)
			}
			if _, err := os.Stat(filepath.Join(tc.wantDir, "cover.png")); err != nil {
				t.Fatalf("expected file in %s: %v", tc.wantDir, err)
			}
		})
	}

	t.Run("buffer and download respect filename template", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("png"))
		}))
		defer srv.Close()

		u := &Uploader{
			Config: func() Config { return Config{Mode: "local", LocalAssetsDir: "${filename}.assets"} },
			Client: srv.Client(),
		}
		doc := filepath.Join(notes, "weekly.md")
		buf := u.UploadBuffer([]byte("png"), "png", doc)
		if !buf.OK || filepath.ToSlash(filepath.Dir(buf.URLs[0])) != "weekly.assets" {
			t.Fatalf("UploadBuffer=%+v", buf)
		}
		dl := u.DownloadToAssets(srv.URL+"/hero.png", doc)
		if !dl.OK || dl.URLs[0] != "weekly.assets/hero.png" {
			t.Fatalf("DownloadToAssets=%+v", dl)
		}
	})

	t.Run("absolute custom directory", func(t *testing.T) {
		absDir := filepath.Join(t.TempDir(), "shared-img")
		u := &Uploader{Config: func() Config { return Config{Mode: "local", LocalAssetsDir: absDir} }}
		doc := filepath.Join(notes, "abs.md")
		if got := u.assetsDir(doc); got != absDir {
			t.Fatalf("assetsDir=%q want %q", got, absDir)
		}
		res := u.UploadPaths([]string{src}, doc)
		if !res.OK || len(res.URLs) != 1 || res.URLs[0] == "" {
			t.Fatalf("UploadPaths=%+v", res)
		}
		if _, err := os.Stat(filepath.Join(absDir, "cover.png")); err != nil {
			t.Fatalf("expected file in %s: %v", absDir, err)
		}
	})
}
