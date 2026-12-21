package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/quietseek/markgo/internal/settings"
)

type webdavProvider struct {
	cfg    settings.WebDAVBackupConfig
	base   *url.URL
	client *http.Client
}

func newWebDAVProvider(cfg settings.WebDAVBackupConfig, client *http.Client) (*webdavProvider, error) {
	cfg.URL = strings.TrimSpace(cfg.URL)
	cfg.Username = strings.TrimSpace(cfg.Username)
	cfg.RemotePath = cleanRemotePrefix(cfg.RemotePath)

	u, err := normalizeHTTPURL(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("WebDAV 地址无效：%w", err)
	}
	return &webdavProvider{
		cfg:    cfg,
		base:   u,
		client: client,
	}, nil
}

func (p *webdavProvider) Name() string { return "webdav" }

func (p *webdavProvider) TargetKey() string {
	return fmt.Sprintf("webdav|%s|%s|%s", strings.TrimRight(p.base.String(), "/"), p.cfg.Username, p.cfg.RemotePath)
}

func (p *webdavProvider) fullURL(rel string, isDir bool) string {
	basePath := strings.TrimRight(p.base.Path, "/")
	rel = strings.Trim(strings.ReplaceAll(rel, "\\", "/"), "/")

	var encoded string
	if basePath != "" {
		encoded = "/" + encodePathSegments(strings.TrimLeft(basePath, "/"))
	}
	if rel != "" {
		encoded += "/" + encodePathSegments(rel)
	}
	if encoded == "" {
		encoded = "/"
	}
	if isDir && !strings.HasSuffix(encoded, "/") {
		encoded += "/"
	}
	return p.base.Scheme + "://" + p.base.Host + encoded
}

func (p *webdavProvider) do(ctx context.Context, method, targetURL string, body []byte, headers map[string]string) (*http.Response, error) {
	var r io.Reader
	if len(body) > 0 {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, r)
	if err != nil {
		return nil, err
	}
	if p.cfg.Username != "" || p.cfg.Password != "" {
		req.SetBasicAuth(p.cfg.Username, p.cfg.Password)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if len(body) > 0 {
		req.ContentLength = int64(len(body))
	}
	return p.client.Do(req)
}

func (p *webdavProvider) Test(ctx context.Context) error {
	resp, err := p.do(ctx, "PROPFIND", p.fullURL("", true), nil, map[string]string{"Depth": "0"})
	if err != nil {
		return fmt.Errorf("连接 WebDAV 失败：%w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errors.New("WebDAV 认证失败，请检查用户名和密码 / 应用专用密码")
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return fmt.Errorf("WebDAV 返回 %d：%s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func (p *webdavProvider) ensureDir(ctx context.Context, dir string, created map[string]bool) error {
	dir = cleanRemotePrefix(dir)
	if dir == "" || created[dir] {
		return nil
	}
	parts := strings.Split(dir, "/")
	cur := ""
	for _, seg := range parts {
		if cur == "" {
			cur = seg
		} else {
			cur = cur + "/" + seg
		}
		if created[cur] {
			continue
		}
		resp, err := p.do(ctx, "MKCOL", p.fullURL(cur, true), nil, nil)
		if err != nil {
			return fmt.Errorf("创建远端目录 %s 失败：%w", cur, err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		// 201 Created, 200/204 OK, 405 Method Not Allowed (已存在), 301/302 (已存在目录重定向)
		switch resp.StatusCode {
		case http.StatusCreated, http.StatusOK, http.StatusNoContent, http.StatusMethodNotAllowed, http.StatusMovedPermanently, http.StatusFound:
			created[cur] = true
		default:
			return fmt.Errorf("创建远端目录 %s 失败（HTTP %d）：%s", cur, resp.StatusCode, strings.TrimSpace(string(body)))
		}
	}
	return nil
}

func (p *webdavProvider) Sync(ctx context.Context, req SyncRequest) (int, int, error) {
	created := map[string]bool{}
	if p.cfg.RemotePath != "" && len(req.Uploads) > 0 {
		if err := p.ensureDir(ctx, p.cfg.RemotePath, created); err != nil {
			return 0, 0, err
		}
	}

	uploaded := 0
	for _, f := range req.Uploads {
		if err := ctx.Err(); err != nil {
			return uploaded, 0, err
		}
		remote := joinRemotePath(p.cfg.RemotePath, f.RelPath)
		if dir := path.Dir(remote); dir != "." && dir != "" {
			if err := p.ensureDir(ctx, dir, created); err != nil {
				return uploaded, 0, err
			}
		}
		ct := detectContentType(f.RelPath, f.Content)
		resp, err := p.do(ctx, http.MethodPut, p.fullURL(remote, false), f.Content, map[string]string{
			"Content-Type": ct,
		})
		if err != nil {
			return uploaded, 0, fmt.Errorf("上传 %s 失败：%w", f.RelPath, err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return uploaded, 0, fmt.Errorf("上传 %s 失败（HTTP %d）：%s", f.RelPath, resp.StatusCode, strings.TrimSpace(string(body)))
		}
		uploaded++
	}

	deleted := 0
	for _, rel := range req.Deletes {
		if err := ctx.Err(); err != nil {
			return uploaded, deleted, err
		}
		remote := joinRemotePath(p.cfg.RemotePath, rel)
		resp, err := p.do(ctx, http.MethodDelete, p.fullURL(remote, false), nil, nil)
		if err != nil {
			return uploaded, deleted, fmt.Errorf("删除远端 %s 失败：%w", rel, err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
			return uploaded, deleted, fmt.Errorf("删除远端 %s 失败（HTTP %d）：%s", rel, resp.StatusCode, strings.TrimSpace(string(body)))
		}
		deleted++
	}
	return uploaded, deleted, nil
}
