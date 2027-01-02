package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// MoveResult 记录移动文件/目录及其随行附件的结果
type MoveResult struct {
	Path         string `json:"path"`
	MovedAssets  int    `json:"movedAssets"`
	CopiedAssets int    `json:"copiedAssets"`
}

// 匹配 Markdown 链接/图片目标：![alt](target) 或 [text](target "title")
var mdLinkRe = regexp.MustCompile(`(!?\[[^\]]*\]\()(<[^>]+>|[^)\s]+)([^)]*\))`)

// 匹配 HTML 媒体与链接属性：src="..." / href="..."
var htmlAttrRe = regexp.MustCompile(`(?i)(<(?:img|source|video|audio|a)\b[^>]*?\b(?:src|href)\s*=\s*)(["'])([^"']+)(["'])`)

// MoveWithAssets 移动文件或文件夹到 destDir，并自动迁移/复制文档引用的本地附件。
// srcWorkspaceRoot 用于限定附件搜索与引用检测的范围（不会触碰工作区外的路径）。
// defaultAssetsDir 为附件相对路径超出目标目录时的兜底目录名（如 "assets"）。
func MoveWithAssets(srcPath, destDir, srcWorkspaceRoot, defaultAssetsDir string) (MoveResult, error) {
	srcPath = filepath.Clean(srcPath)
	destDir = filepath.Clean(destDir)
	srcWorkspaceRoot = filepath.Clean(srcWorkspaceRoot)
	if defaultAssetsDir == "" {
		defaultAssetsDir = "assets"
	}

	st, err := os.Stat(srcPath)
	if err != nil {
		return MoveResult{}, err
	}
	if dst, err := os.Stat(destDir); err != nil || !dst.IsDir() {
		return MoveResult{}, errors.New("目标文件夹不存在")
	}
	if filepath.Clean(filepath.Dir(srcPath)) == destDir {
		return MoveResult{Path: srcPath}, nil
	}
	if st.IsDir() && (srcPath == destDir || IsInside(destDir, srcPath)) {
		return MoveResult{}, errors.New("不能把文件夹移动到它自身或其子文件夹中")
	}
	target := filepath.Join(destDir, filepath.Base(srcPath))
	if exists(target) {
		return MoveResult{}, fmt.Errorf("「%s」中已存在同名的%s", filepath.Base(destDir), map[bool]string{true: "文件夹", false: "文件"}[st.IsDir()])
	}

	// 单文件：非 Markdown 文件直接移动
	if !st.IsDir() && !IsMarkdown(srcPath) {
		if err := os.Rename(srcPath, target); err != nil {
			return MoveResult{}, err
		}
		return MoveResult{Path: target}, nil
	}

	// 收集需要处理的 Markdown 文件及其移动后的路径
	type docMove struct {
		oldPath string
		newPath string
	}
	var docs []docMove
	if !st.IsDir() {
		docs = append(docs, docMove{oldPath: srcPath, newPath: target})
	} else {
		_ = filepath.WalkDir(srcPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if IsMarkdown(p) {
				rel, err := filepath.Rel(srcPath, p)
				if err == nil {
					docs = append(docs, docMove{oldPath: p, newPath: filepath.Join(target, rel)})
				}
			}
			return nil
		})
	}

	// 先读取所有待移动文档的原始内容，并找出所有被源工作区“其他保留文档”引用的附件
	movedDocSet := make(map[string]struct{}, len(docs))
	for _, d := range docs {
		movedDocSet[filepath.Clean(d.oldPath)] = struct{}{}
	}
	otherRefs := collectOtherWorkspaceRefs(srcWorkspaceRoot, movedDocSet)

	// 预先计算每个文档的新内容和附件迁移计划
	// assetPlan: oldAssetAbs -> newAssetAbs
	assetPlan := make(map[string]string)
	assetShouldCopy := make(map[string]bool)
	updatedContents := make(map[string]string)

	for _, d := range docs {
		raw, err := os.ReadFile(d.oldPath)
		if err != nil {
			continue
		}
		content := string(raw)
		oldDir := filepath.Dir(d.oldPath)
		newDir := filepath.Dir(d.newPath)

		rewritten := rewriteMarkdownRefs(content, func(rawRef string) string {
			cleanPath, suffix := splitRefSuffix(rawRef)
			absAsset := resolveAttachmentPath(cleanPath, d.oldPath)
			if absAsset == "" {
				return rawRef
			}
			absAsset = filepath.Clean(absAsset)
			// 仅处理源工作区内的普通文件，不处理其他笔记文件
			if !IsInside(absAsset, srcWorkspaceRoot) || IsNote(absAsset) {
				return rawRef
			}
			// 若是移动文件夹，文件夹内部的附件会随文件夹整体移动，无需单独搬运
			if st.IsDir() && IsInside(absAsset, srcPath) {
				return rawRef
			}
			info, err := os.Stat(absAsset)
			if err != nil || info.IsDir() {
				return rawRef
			}

			destAsset, planned := assetPlan[absAsset]
			if !planned {
				destAsset = chooseDestAssetPath(absAsset, oldDir, newDir, defaultAssetsDir)
				assetPlan[absAsset] = destAsset
				_, shared := otherRefs[absAsset]
				assetShouldCopy[absAsset] = shared
			}

			relNew, err := filepath.Rel(newDir, destAsset)
			if err != nil {
				return rawRef
			}
			return formatMarkdownRef(filepath.ToSlash(relNew), suffix, rawRef)
		})

		if rewritten != content {
			updatedContents[d.newPath] = rewritten
		}
	}

	// 执行文件/文件夹移动
	if err := os.Rename(srcPath, target); err != nil {
		return MoveResult{}, err
	}

	// 执行附件移动/复制
	res := MoveResult{Path: target}
	emptyDirCandidates := make(map[string]struct{})
	for oldAsset, newAsset := range assetPlan {
		if err := os.MkdirAll(filepath.Dir(newAsset), 0o755); err != nil {
			continue
		}
		if assetShouldCopy[oldAsset] {
			if err := copyFile(oldAsset, newAsset); err == nil {
				res.CopiedAssets++
			}
		} else {
			if err := moveFile(oldAsset, newAsset); err == nil {
				res.MovedAssets++
				emptyDirCandidates[filepath.Dir(oldAsset)] = struct{}{}
			}
		}
	}

	// 写回路径已更新的 Markdown 文件
	for newDocPath, content := range updatedContents {
		_ = os.WriteFile(newDocPath, []byte(content), 0o644)
	}

	// 若源附件子目录（非工作区根目录）已空，顺手清理
	for dir := range emptyDirCandidates {
		if filepath.Clean(dir) == srcWorkspaceRoot || filepath.Clean(dir) == filepath.Dir(srcPath) {
			continue
		}
		if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
			_ = os.Remove(dir)
		}
	}

	return res, nil
}

func chooseDestAssetPath(absAsset, oldDocDir, newDocDir, defaultAssetsDir string) string {
	// 如果原附件在源文档同级子目录下（如 assets/a.png 或 doc.assets/a.png），保留相对结构
	if IsInside(absAsset, oldDocDir) {
		if rel, err := filepath.Rel(oldDocDir, absAsset); err == nil && !strings.HasPrefix(rel, "..") {
			candidate := filepath.Join(newDocDir, rel)
			if !exists(candidate) {
				return candidate
			}
			return UniquePath(filepath.Dir(candidate), filepath.Base(candidate))
		}
	}
	// 否则放入目标文档同级默认附件目录（如 assets/）
	assetsDir := defaultAssetsDir
	if strings.Contains(assetsDir, "${filename}") {
		assetsDir = "assets"
	}
	if filepath.IsAbs(assetsDir) {
		assetsDir = "assets"
	}
	dstDir := filepath.Join(newDocDir, filepath.FromSlash(assetsDir))
	return UniquePath(dstDir, filepath.Base(absAsset))
}

func splitRefSuffix(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">") {
		trimmed = trimmed[1 : len(trimmed)-1]
	}
	if i := strings.IndexAny(trimmed, "?#"); i >= 0 {
		return trimmed[:i], trimmed[i:]
	}
	return trimmed, ""
}

func resolveAttachmentPath(cleanRef, docPath string) string {
	if cleanRef == "" || strings.HasPrefix(cleanRef, "#") || remoteSrc.MatchString(cleanRef) {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(cleanRef), "mailto:") || strings.HasPrefix(strings.ToLower(cleanRef), "javascript:") {
		return ""
	}
	return ResolveLocalImagePath(cleanRef, docPath)
}

func formatMarkdownRef(relSlash, suffix, original string) string {
	out := relSlash + suffix
	if strings.HasPrefix(strings.TrimSpace(original), "<") && strings.HasSuffix(strings.TrimSpace(original), ">") {
		return "<" + out + ">"
	}
	if strings.ContainsAny(out, " \t") {
		parts := strings.Split(relSlash, "/")
		for i, p := range parts {
			parts[i] = url.PathEscape(p)
		}
		out = strings.Join(parts, "/") + suffix
	}
	return out
}

// collectOtherWorkspaceRefs 扫描源工作区中“未被本次移动”的所有 Markdown 文档，收集其引用的本地附件绝对路径
func collectOtherWorkspaceRefs(workspaceRoot string, excludedDocs map[string]struct{}) map[string]struct{} {
	refs := make(map[string]struct{})
	_ = filepath.WalkDir(workspaceRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if p != workspaceRoot && (name == ".git" || name == ".trash" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !IsMarkdown(p) {
			return nil
		}
		if _, skip := excludedDocs[filepath.Clean(p)]; skip {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rewriteMarkdownRefs(string(raw), func(rawRef string) string {
			cleanPath, _ := splitRefSuffix(rawRef)
			if abs := resolveAttachmentPath(cleanPath, p); abs != "" {
				refs[filepath.Clean(abs)] = struct{}{}
			}
			return rawRef
		})
		return nil
	})
	return refs
}

// rewriteMarkdownRefs 跳过围栏代码块，改写 Markdown 链接/图片与 HTML 媒体标签中的引用路径
func rewriteMarkdownRefs(content string, fn func(ref string) string) string {
	lines := strings.Split(content, "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if !inFence {
			if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
				ch := trimmed[0]
				n := 0
				for n < len(trimmed) && trimmed[n] == ch {
					n++
				}
				if n >= 3 {
					inFence = true
					fenceChar = ch
					fenceLen = n
					continue
				}
			}
		} else {
			if len(trimmed) >= fenceLen && trimmed[0] == fenceChar {
				n := 0
				for n < len(trimmed) && trimmed[n] == fenceChar {
					n++
				}
				if n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
					inFence = false
					continue
				}
			}
			continue
		}

		line = mdLinkRe.ReplaceAllStringFunc(line, func(m string) string {
			sub := mdLinkRe.FindStringSubmatch(m)
			if len(sub) != 4 {
				return m
			}
			return sub[1] + fn(sub[2]) + sub[3]
		})
		line = htmlAttrRe.ReplaceAllStringFunc(line, func(m string) string {
			sub := htmlAttrRe.FindStringSubmatch(m)
			if len(sub) != 5 {
				return m
			}
			return sub[1] + sub[2] + fn(sub[3]) + sub[4]
		})
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}
