package backup

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/quietseek/markgo/internal/settings"
)

type githubProvider struct {
	cfg     settings.GitHubBackupConfig
	owner   string
	repo    string
	apiBase string
	client  *http.Client
	now     func() time.Time
}

func newGitHubProvider(cfg settings.GitHubBackupConfig, client *http.Client) (*githubProvider, error) {
	cfg.Repo = strings.TrimSpace(cfg.Repo)
	cfg.Branch = strings.TrimSpace(cfg.Branch)
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.RemotePath = cleanRemotePrefix(cfg.RemotePath)
	cfg.APIBaseURL = strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")

	owner, repo, ok := splitRepo(cfg.Repo)
	if !ok {
		return nil, errors.New("请按 owner/repo 格式填写 GitHub 仓库")
	}
	if cfg.Token == "" {
		return nil, errors.New("请填写 GitHub Personal Access Token")
	}
	if cfg.Branch == "" {
		cfg.Branch = "main"
	}
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = "https://api.github.com"
	} else if _, err := normalizeHTTPURL(cfg.APIBaseURL); err != nil {
		return nil, fmt.Errorf("GitHub API 地址无效：%w", err)
	}
	return &githubProvider{
		cfg:     cfg,
		owner:   owner,
		repo:    repo,
		apiBase: cfg.APIBaseURL,
		client:  client,
		now:     time.Now,
	}, nil
}

func splitRepo(s string) (string, string, bool) {
	s = strings.TrimPrefix(s, "https://github.com/")
	s = strings.TrimPrefix(s, "http://github.com/")
	s = strings.TrimSuffix(s, ".git")
	s = strings.Trim(s, "/")
	parts := strings.Split(s, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (p *githubProvider) Name() string { return "github" }

func (p *githubProvider) TargetKey() string {
	return fmt.Sprintf("github|%s|%s/%s|%s|%s", p.apiBase, p.owner, p.repo, p.cfg.Branch, p.cfg.RemotePath)
}

func (p *githubProvider) doJSON(ctx context.Context, method, endpoint string, payload any, out any) (int, error) {
	var body []byte
	var err error
	if payload != nil {
		body, err = json.Marshal(payload)
		if err != nil {
			return 0, err
		}
	}
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.apiBase+endpoint, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+p.cfg.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "MarkGo-Backup")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &apiErr)
		msg := apiErr.Message
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return resp.StatusCode, fmt.Errorf("GitHub API 返回 %d：%s", resp.StatusCode, msg)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func (p *githubProvider) Test(ctx context.Context) error {
	var info struct {
		FullName    string `json:"full_name"`
		Permissions *struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	status, err := p.doJSON(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s", p.owner, p.repo), nil, &info)
	if err != nil {
		if status == http.StatusUnauthorized {
			return errors.New("GitHub Token 无效或已过期")
		}
		if status == http.StatusNotFound {
			return fmt.Errorf("找不到仓库 %s/%s，或 Token 无访问权限", p.owner, p.repo)
		}
		return err
	}
	if info.Permissions != nil && !info.Permissions.Push {
		return errors.New("当前 Token 对该仓库没有写入（push）权限")
	}
	return nil
}

// Sync 使用 GitHub Git Data API 将本次所有变更合并为单个原子提交；若仓库尚为空则自动初始化首个提交。
func (p *githubProvider) Sync(ctx context.Context, req SyncRequest) (int, int, error) {
	if len(req.Uploads) == 0 && len(req.Deletes) == 0 {
		return 0, 0, nil
	}

	baseEndpoint := fmt.Sprintf("/repos/%s/%s", p.owner, p.repo)
	refEndpoint := fmt.Sprintf("%s/git/ref/heads/%s", baseEndpoint, awsPercentEncode(p.cfg.Branch))

	var refResp struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	status, err := p.doJSON(ctx, http.MethodGet, refEndpoint, nil, &refResp)
	if err != nil {
		// 空仓库（409 Git Repository is empty）或目标分支不存在（404）：先用 Contents API 初始化首个文件
		if (status == http.StatusNotFound || status == http.StatusConflict) && len(req.Uploads) > 0 {
			return p.syncEmptyRepo(ctx, req)
		}
		return 0, 0, fmt.Errorf("读取分支 %s 失败：%w", p.cfg.Branch, err)
	}

	parentCommitSHA := refResp.Object.SHA
	var commitResp struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if _, err := p.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/git/commits/%s", baseEndpoint, parentCommitSHA), nil, &commitResp); err != nil {
		return 0, 0, fmt.Errorf("读取最新提交失败：%w", err)
	}

	type treeEntry struct {
		Path string  `json:"path"`
		Mode string  `json:"mode"`
		Type string  `json:"type"`
		SHA  *string `json:"sha"`
	}
	entries := make([]treeEntry, 0, len(req.Uploads)+len(req.Deletes))

	for _, f := range req.Uploads {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		var blobResp struct {
			SHA string `json:"sha"`
		}
		_, err := p.doJSON(ctx, http.MethodPost, baseEndpoint+"/git/blobs", map[string]string{
			"content":  base64.StdEncoding.EncodeToString(f.Content),
			"encoding": "base64",
		}, &blobResp)
		if err != nil {
			return 0, 0, fmt.Errorf("上传 %s 失败：%w", f.RelPath, err)
		}
		sha := blobResp.SHA
		entries = append(entries, treeEntry{
			Path: joinRemotePath(p.cfg.RemotePath, f.RelPath),
			Mode: "100644",
			Type: "blob",
			SHA:  &sha,
		})
	}

	for _, rel := range req.Deletes {
		entries = append(entries, treeEntry{
			Path: joinRemotePath(p.cfg.RemotePath, rel),
			Mode: "100644",
			Type: "blob",
			SHA:  nil,
		})
	}

	var newTree struct {
		SHA string `json:"sha"`
	}
	if _, err := p.doJSON(ctx, http.MethodPost, baseEndpoint+"/git/trees", map[string]any{
		"base_tree": commitResp.Tree.SHA,
		"tree":      entries,
	}, &newTree); err != nil {
		return 0, 0, fmt.Errorf("创建 Git Tree 失败：%w", err)
	}

	msg := fmt.Sprintf("MarkGo backup %s (%d updated, %d deleted)",
		p.now().Format("2006-01-02 15:04:05"), len(req.Uploads), len(req.Deletes))
	var newCommit struct {
		SHA string `json:"sha"`
	}
	if _, err := p.doJSON(ctx, http.MethodPost, baseEndpoint+"/git/commits", map[string]any{
		"message": msg,
		"tree":    newTree.SHA,
		"parents": []string{parentCommitSHA},
	}, &newCommit); err != nil {
		return 0, 0, fmt.Errorf("创建提交失败：%w", err)
	}

	if _, err := p.doJSON(ctx, http.MethodPatch, fmt.Sprintf("%s/git/refs/heads/%s", baseEndpoint, awsPercentEncode(p.cfg.Branch)), map[string]any{
		"sha":   newCommit.SHA,
		"force": false,
	}, nil); err != nil {
		return 0, 0, fmt.Errorf("更新分支 %s 失败：%w", p.cfg.Branch, err)
	}

	return len(req.Uploads), len(req.Deletes), nil
}

// syncEmptyRepo 空仓库无法直接调用 Git Data API，先用 Contents API 写入第一个文件初始化分支，再提交其余文件。
func (p *githubProvider) syncEmptyRepo(ctx context.Context, req SyncRequest) (int, int, error) {
	first := req.Uploads[0]
	remote := joinRemotePath(p.cfg.RemotePath, first.RelPath)
	endpoint := fmt.Sprintf("/repos/%s/%s/contents/%s", p.owner, p.repo, encodePathSegments(remote))
	_, err := p.doJSON(ctx, http.MethodPut, endpoint, map[string]any{
		"message": fmt.Sprintf("MarkGo backup init (%s)", first.RelPath),
		"content": base64.StdEncoding.EncodeToString(first.Content),
		"branch":  p.cfg.Branch,
	}, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("初始化仓库失败：%w", err)
	}
	if len(req.Uploads) == 1 && len(req.Deletes) == 0 {
		return 1, 0, nil
	}
	up, del, err := p.Sync(ctx, SyncRequest{Uploads: req.Uploads[1:], Deletes: req.Deletes})
	return up + 1, del, err
}
