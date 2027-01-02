package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveWithAssetsSingleFile(t *testing.T) {
	root := t.TempDir()
	wsA := filepath.Join(root, "default")
	wsB := filepath.Join(root, "blog")
	_ = os.MkdirAll(filepath.Join(wsA, "assets"), 0o755)
	_ = os.MkdirAll(wsB, 0o755)

	// 独享附件、共用附件、HTML 附件
	_ = os.WriteFile(filepath.Join(wsA, "assets", "solo.png"), []byte("solo"), 0o644)
	_ = os.WriteFile(filepath.Join(wsA, "assets", "shared.png"), []byte("shared"), 0o644)
	_ = os.WriteFile(filepath.Join(wsA, "assets", "my doc.pdf"), []byte("pdf"), 0o644)

	docA := filepath.Join(wsA, "post.md")
	_ = os.WriteFile(docA, []byte("# Post\n![solo](assets/solo.png)\n<img src=\"assets/shared.png\">\n[file](assets/my%20doc.pdf)\n```md\n![fake](assets/solo.png)\n```\n"), 0o644)
	// 另一篇留在 wsA 的文章也引用了 shared.png
	_ = os.WriteFile(filepath.Join(wsA, "other.md"), []byte("![keep](assets/shared.png)\n"), 0o644)

	res, err := MoveWithAssets(docA, wsB, wsA, "assets")
	if err != nil {
		t.Fatalf("MoveWithAssets: %v", err)
	}
	if res.Path != filepath.Join(wsB, "post.md") {
		t.Fatalf("unexpected target path: %s", res.Path)
	}
	if res.MovedAssets != 2 || res.CopiedAssets != 1 {
		t.Fatalf("expected 2 moved + 1 copied, got %+v", res)
	}

	// solo.png 与 my doc.pdf 应被移动（源处消失，目标存在）
	if exists(filepath.Join(wsA, "assets", "solo.png")) {
		t.Fatalf("expected solo.png removed from source")
	}
	if !exists(filepath.Join(wsB, "assets", "solo.png")) {
		t.Fatalf("expected solo.png moved to dest")
	}
	if !exists(filepath.Join(wsB, "assets", "my doc.pdf")) {
		t.Fatalf("expected my doc.pdf moved to dest")
	}

	// shared.png 被 other.md 共用，应保留在源处并复制到目标处
	if !exists(filepath.Join(wsA, "assets", "shared.png")) {
		t.Fatalf("expected shared.png preserved in source")
	}
	if !exists(filepath.Join(wsB, "assets", "shared.png")) {
		t.Fatalf("expected shared.png copied to dest")
	}

	// 目标文档链接应保持正确
	raw, _ := os.ReadFile(res.Path)
	got := string(raw)
	if !strings.Contains(got, "![solo](assets/solo.png)") || !strings.Contains(got, `src="assets/shared.png"`) {
		t.Fatalf("unexpected rewritten content:\n%s", got)
	}
}

func TestMoveWithAssetsFolderWithExternalAsset(t *testing.T) {
	root := t.TempDir()
	wsA := filepath.Join(root, "default")
	wsB := filepath.Join(root, "work")
	folder := filepath.Join(wsA, "series")
	_ = os.MkdirAll(filepath.Join(wsA, "assets"), 0o755)
	_ = os.MkdirAll(filepath.Join(folder, "local"), 0o755)
	_ = os.MkdirAll(wsB, 0o755)

	_ = os.WriteFile(filepath.Join(wsA, "assets", "ext.png"), []byte("ext"), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "local", "in.png"), []byte("in"), 0o644)
	_ = os.WriteFile(filepath.Join(folder, "ch1.md"), []byte("![in](local/in.png)\n![ext](../assets/ext.png)\n"), 0o644)

	res, err := MoveWithAssets(folder, wsB, wsA, "assets")
	if err != nil {
		t.Fatalf("MoveWithAssets folder: %v", err)
	}
	if res.MovedAssets != 1 || res.CopiedAssets != 0 {
		t.Fatalf("expected 1 external asset moved, got %+v", res)
	}
	if !exists(filepath.Join(wsB, "series", "local", "in.png")) {
		t.Fatalf("expected internal asset moved with folder")
	}
	if !exists(filepath.Join(wsB, "series", "assets", "ext.png")) {
		t.Fatalf("expected external asset moved into series/assets/ext.png")
	}
	raw, _ := os.ReadFile(filepath.Join(wsB, "series", "ch1.md"))
	if !strings.Contains(string(raw), "![ext](assets/ext.png)") {
		t.Fatalf("expected external ref rewritten to assets/ext.png, got:\n%s", string(raw))
	}
}
