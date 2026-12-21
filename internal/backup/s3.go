package backup

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/quietseek/markgo/internal/settings"
)

type s3Provider struct {
	cfg    settings.S3BackupConfig
	base   *url.URL
	client *http.Client
	now    func() time.Time
}

func newS3Provider(cfg settings.S3BackupConfig, client *http.Client) (*s3Provider, error) {
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.AccessKeyID = strings.TrimSpace(cfg.AccessKeyID)
	cfg.SecretAccessKey = strings.TrimSpace(cfg.SecretAccessKey)
	cfg.Prefix = cleanRemotePrefix(cfg.Prefix)

	if cfg.Bucket == "" {
		return nil, errors.New("请填写 S3 Bucket 名称")
	}
	if cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		return nil, errors.New("请填写 S3 Access Key ID 和 Secret Access Key")
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = fmt.Sprintf("https://s3.%s.amazonaws.com", cfg.Region)
	}
	u, err := normalizeHTTPURL(cfg.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("S3 Endpoint 无效：%w", err)
	}
	return &s3Provider{
		cfg:    cfg,
		base:   u,
		client: client,
		now:    time.Now,
	}, nil
}

func (p *s3Provider) Name() string { return "s3" }

func (p *s3Provider) TargetKey() string {
	return fmt.Sprintf("s3|%s|%s|%s|%v", strings.TrimRight(p.base.String(), "/"), p.cfg.Bucket, p.cfg.Prefix, p.cfg.ForcePathStyle)
}

func (p *s3Provider) objectURL(key string, query url.Values) (reqURL string, canonicalURI string, host string) {
	basePath := strings.TrimRight(p.base.Path, "/")
	key = strings.TrimLeft(key, "/")

	if p.cfg.ForcePathStyle {
		host = p.base.Host
		parts := []string{}
		if basePath != "" {
			parts = append(parts, encodePathSegments(strings.TrimLeft(basePath, "/")))
		}
		parts = append(parts, awsPercentEncode(p.cfg.Bucket))
		if key != "" {
			parts = append(parts, encodePathSegments(key))
		}
		canonicalURI = "/" + strings.Join(parts, "/")
	} else {
		host = p.cfg.Bucket + "." + p.base.Host
		parts := []string{}
		if basePath != "" {
			parts = append(parts, encodePathSegments(strings.TrimLeft(basePath, "/")))
		}
		if key != "" {
			parts = append(parts, encodePathSegments(key))
		}
		if len(parts) == 0 {
			canonicalURI = "/"
		} else {
			canonicalURI = "/" + strings.Join(parts, "/")
		}
	}

	reqURL = p.base.Scheme + "://" + host + canonicalURI
	if len(query) > 0 {
		reqURL += "?" + canonicalQueryString(query)
	}
	return reqURL, canonicalURI, host
}

func (p *s3Provider) doSigned(ctx context.Context, method, key string, query url.Values, body []byte, contentType string) (*http.Response, error) {
	reqURL, canonicalURI, host := p.objectURL(key, query)
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, reqURL, reader)
	if err != nil {
		return nil, err
	}
	req.Host = host
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if len(body) > 0 {
		req.ContentLength = int64(len(body))
	}

	p.signV4(req, canonicalURI, query, body)
	return p.client.Do(req)
}

func (p *s3Provider) signV4(req *http.Request, canonicalURI string, query url.Values, body []byte) {
	t := p.now().UTC()
	amzDate := t.Format("20060102T150405Z")
	dateStamp := t.Format("20060102")

	payloadSum := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(payloadSum[:])

	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		req.Host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalReq := strings.Join([]string{
		req.Method,
		canonicalURI,
		canonicalQueryString(query),
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	reqSum := sha256.Sum256([]byte(canonicalReq))
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, p.cfg.Region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(reqSum[:]),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+p.cfg.SecretAccessKey), dateStamp)
	kRegion := hmacSHA256(kDate, p.cfg.Region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		p.cfg.AccessKeyID, scope, signedHeaders, signature)
	req.Header.Set("Authorization", auth)
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func canonicalQueryString(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		ek := awsPercentEncode(k)
		for _, v := range vals {
			parts = append(parts, ek+"="+awsPercentEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

func (p *s3Provider) Test(ctx context.Context) error {
	q := url.Values{"list-type": {"2"}, "max-keys": {"1"}}
	resp, err := p.doSigned(ctx, http.MethodGet, "", q, nil, "")
	if err != nil {
		return fmt.Errorf("连接 S3 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("S3 返回 %d：%s", resp.StatusCode, strings.TrimSpace(string(msg)))
}

func (p *s3Provider) Sync(ctx context.Context, req SyncRequest) (int, int, error) {
	uploaded := 0
	for _, f := range req.Uploads {
		if err := ctx.Err(); err != nil {
			return uploaded, 0, err
		}
		key := joinRemotePath(p.cfg.Prefix, f.RelPath)
		ct := detectContentType(f.RelPath, f.Content)
		resp, err := p.doSigned(ctx, http.MethodPut, key, nil, f.Content, ct)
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
		key := joinRemotePath(p.cfg.Prefix, rel)
		resp, err := p.doSigned(ctx, http.MethodDelete, key, nil, nil, "")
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
