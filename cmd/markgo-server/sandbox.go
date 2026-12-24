package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type pathJail struct {
	workspace string
	dataDir   string
	scratch   string
}

func newPathJail(workspace, dataDir string) (*pathJail, error) {
	ws, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(ws, 0o755); err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(ws); err == nil {
		ws = resolved
	}
	dd, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dd, 0o755); err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(dd); err == nil {
		dd = resolved
	}
	return &pathJail{
		workspace: filepath.Clean(ws),
		dataDir:   filepath.Clean(dd),
		scratch:   filepath.Join(filepath.Clean(dd), "scratch.md"),
	}, nil
}

// resolve 校验目标路径在工作区内（allowScratch 为 true 时同时允许内置草稿文件）
func (j *pathJail) resolve(raw string, allowScratch bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("路径不能为空")
	}
	var candidate string
	if filepath.IsAbs(raw) {
		candidate = filepath.Clean(raw)
	} else {
		candidate = filepath.Clean(filepath.Join(j.workspace, raw))
	}
	if allowScratch && candidate == j.scratch {
		return j.scratch, nil
	}
	resolved, err := resolveWithSymlinks(candidate)
	if err != nil {
		return "", err
	}
	if !isWithin(resolved, j.workspace) {
		return "", fmt.Errorf("拒绝访问工作区以外的路径：%s", raw)
	}
	return resolved, nil
}

func resolveWithSymlinks(target string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		return filepath.Clean(resolved), nil
	}
	// 目标尚未创建时，向上找到最近存在的祖先目录并解析其符号链接
	cur := target
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(target), nil
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Clean(filepath.Join(parts...)), nil
		}
		cur = parent
	}
}

func isWithin(path, root string) bool {
	if path == root {
		return true
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// trash 将文件或目录移至工作区下的 .trash 目录，避免容器内不可恢复删除
func (j *pathJail) trash(raw string) error {
	p, err := j.resolve(raw, false)
	if err != nil {
		return err
	}
	if p == j.workspace {
		return errors.New("不能删除工作区根目录")
	}
	trashDir := filepath.Join(j.workspace, ".trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(trashDir, time.Now().Format("20060102-150405")+"-"+filepath.Base(p))
	return os.Rename(p, dst)
}
