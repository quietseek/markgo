// Package backup 实现笔记库向 S3、WebDAV 和 GitHub 的自动增量备份。
package backup

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/quietseek/markgo/internal/settings"
)

// FileUpload 待上传的单个文件（RelPath 使用 / 分隔，相对笔记库根目录）
type FileUpload struct {
	RelPath string
	Content []byte
}

// SyncRequest 一次增量同步的变更集合
type SyncRequest struct {
	Uploads []FileUpload
	Deletes []string
}

// Provider 远端备份存储提供方
type Provider interface {
	Name() string
	// TargetKey 唯一标识远端目标位置；配置切换到不同目标时自动重置增量状态
	TargetKey() string
	Test(ctx context.Context) error
	Sync(ctx context.Context, req SyncRequest) (uploaded int, deleted int, err error)
}

func newHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &http.Client{Timeout: timeout}
}

// NewProvider 按配置构造对应的存储提供方
func NewProvider(cfg settings.BackupConfig, client *http.Client) (Provider, error) {
	if client == nil {
		client = newHTTPClient(60 * time.Second)
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "s3":
		return newS3Provider(cfg.S3, client)
	case "webdav":
		return newWebDAVProvider(cfg.WebDAV, client)
	case "github":
		return newGitHubProvider(cfg.GitHub, client)
	case "":
		return nil, errors.New("未选择备份存储方式")
	default:
		return nil, fmt.Errorf("不支持的备份方式：%s", cfg.Provider)
	}
}

func cleanRemotePrefix(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	p = strings.Trim(p, "/")
	if p == "." {
		return ""
	}
	return p
}

func joinRemotePath(prefix, rel string) string {
	rel = strings.TrimLeft(strings.ReplaceAll(rel, "\\", "/"), "/")
	prefix = cleanRemotePrefix(prefix)
	if prefix == "" {
		return rel
	}
	if rel == "" {
		return prefix
	}
	return path.Join(prefix, rel)
}

// encodePathSegments 对路径的每一段做 RFC 3986 百分号编码，保留 / 分隔符
func encodePathSegments(p string) string {
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		parts[i] = awsPercentEncode(seg)
	}
	return strings.Join(parts, "/")
}

// awsPercentEncode 按 RFC 3986 / AWS SigV4 规范编码单个路径段
func awsPercentEncode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func detectContentType(relPath string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(relPath))
	switch ext {
	case ".md", ".markdown":
		return "text/markdown; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	if len(data) == 0 {
		return "application/octet-stream"
	}
	return http.DetectContentType(data)
}

func normalizeHTTPURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("服务器地址不能为空")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("无效的服务器地址：%s", raw)
	}
	return u, nil
}
