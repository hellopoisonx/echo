package blob

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hellopoisonx/echo/internal/config"
)

const seaweedFSProvider = "seaweedfs"

var collectionUnsafeChars = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// SeaweedFSStore 使用 Filer HTTP API 保存附件。
type SeaweedFSStore struct {
	cfg       config.SeaweedFSConfig
	client    *http.Client
	filerURL  *url.URL
	publicURL *url.URL
}

func NewSeaweedFSStore(cfg config.SeaweedFSConfig) (*SeaweedFSStore, error) {
	filerURL, err := parseBaseURL(cfg.FilerURL)
	if err != nil {
		return nil, fmt.Errorf("解析 SeaweedFS filer_url 失败: %w", err)
	}

	var publicURL *url.URL
	if strings.TrimSpace(cfg.PublicURL) != "" {
		publicURL, err = parseBaseURL(cfg.PublicURL)
		if err != nil {
			return nil, fmt.Errorf("解析 SeaweedFS public_url 失败: %w", err)
		}
	}

	return &SeaweedFSStore{
		cfg:       cfg,
		client:    &http.Client{Timeout: 10 * time.Minute},
		filerURL:  filerURL,
		publicURL: publicURL,
	}, nil
}

func parseBaseURL(raw string) (*url.URL, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("URL 不能为空")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("URL 必须包含 scheme 和 host: %q", raw)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u, nil
}

func (s *SeaweedFSStore) Put(ctx context.Context, req PutRequest) (*ObjectRef, error) {
	if req.TenantID <= 0 {
		return nil, fmt.Errorf("tenant_id 必须为正整数: %d", req.TenantID)
	}
	if req.Checksum == "" {
		return nil, fmt.Errorf("checksum 不能为空")
	}

	file, err := os.Open(req.LocalPath)
	if err != nil {
		return nil, fmt.Errorf("打开附件失败: %w", err)
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("读取附件信息失败: %w", err)
	}
	if stat.IsDir() {
		return nil, fmt.Errorf("附件路径是目录: %s", req.LocalPath)
	}

	originalName := req.OriginalName
	if originalName == "" {
		originalName = filepath.Base(req.LocalPath)
	}
	contentType := req.ContentType
	if contentType == "" {
		contentType = contentTypeFromName(originalName)
	}

	objectPath := s.objectPath(req.TenantID, req.Checksum, originalName)
	putURL := s.objectURL(s.filerURL, objectPath)
	q := putURL.Query()
	collection := s.collection(req.TenantID)
	if collection != "" {
		q.Set("collection", collection)
	}
	if s.cfg.Replication != "" {
		q.Set("replication", s.cfg.Replication)
	}
	putURL.RawQuery = q.Encode()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, putURL.String(), file)
	if err != nil {
		return nil, fmt.Errorf("创建 SeaweedFS 上传请求失败: %w", err)
	}
	httpReq.ContentLength = stat.Size()
	httpReq.Header.Set("Content-Type", contentType)
	httpReq.Header.Set("Seaweed-Tenant-Id", strconv.FormatInt(req.TenantID, 10))
	httpReq.Header.Set("Seaweed-Checksum-Sha256", req.Checksum)
	httpReq.Header.Set("Seaweed-Original-Name", originalName)
	s.authorize(httpReq)

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("上传附件到 SeaweedFS 失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("SeaweedFS 上传失败: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	public := s.objectURL(s.publicBaseURL(), objectPath)
	return &ObjectRef{
		Provider:     seaweedFSProvider,
		Path:         objectPath,
		URL:          public.String(),
		Collection:   collection,
		OriginalName: originalName,
		ContentType:  contentType,
		SizeBytes:    stat.Size(),
	}, nil
}

func (s *SeaweedFSStore) Delete(ctx context.Context, ref ObjectRef) error {
	if ref.Path == "" {
		return nil
	}

	deleteURL := s.objectURL(s.filerURL, ref.Path)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, deleteURL.String(), nil)
	if err != nil {
		return fmt.Errorf("创建 SeaweedFS 删除请求失败: %w", err)
	}
	s.authorize(req)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("删除 SeaweedFS 附件失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("SeaweedFS 删除失败: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (s *SeaweedFSStore) authorize(req *http.Request) {
	if s.cfg.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.AuthToken)
		return
	}
	if s.cfg.Username != "" || s.cfg.Password != "" {
		req.SetBasicAuth(s.cfg.Username, s.cfg.Password)
	}
}

func (s *SeaweedFSStore) objectPath(tenantID int64, checksum, originalName string) string {
	checksumPrefix := checksum
	if len(checksumPrefix) > 2 {
		checksumPrefix = checksumPrefix[:2]
	}

	return path.Join(
		normalizeRoot(s.cfg.Root),
		"tenants",
		strconv.FormatInt(tenantID, 10),
		"attachments",
		checksumPrefix,
		checksum,
		safeObjectName(originalName),
	)
}

func normalizeRoot(root string) string {
	root = strings.TrimSpace(root)
	if root == "" || root == "/" {
		return "/"
	}
	return "/" + strings.Trim(strings.ReplaceAll(root, "\\", "/"), "/")
}

func safeObjectName(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	base = strings.TrimSpace(base)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "attachment"
	}

	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.', r == '-', r == '_':
			b.WriteRune(r)
		case r >= 0x4e00 && r <= 0x9fff:
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	cleaned := strings.Trim(b.String(), ".")
	if cleaned == "" {
		return "attachment"
	}
	return cleaned
}

func contentTypeFromName(name string) string {
	if ext := filepath.Ext(name); ext != "" {
		if typ := mime.TypeByExtension(ext); typ != "" {
			return typ
		}
	}
	return "application/octet-stream"
}

func (s *SeaweedFSStore) collection(tenantID int64) string {
	collection := strings.TrimSpace(s.cfg.Collection)
	if collection == "" {
		collection = "echo"
	}
	collection = collectionUnsafeChars.ReplaceAllString(collection, "_")
	collection = strings.Trim(collection, "_.-")
	if collection == "" {
		collection = "echo"
	}
	if s.cfg.PerTenantCollection {
		collection = fmt.Sprintf("%s_t%d", collection, tenantID)
	}
	return collection
}

func (s *SeaweedFSStore) publicBaseURL() *url.URL {
	if s.publicURL != nil {
		return s.publicURL
	}
	return s.filerURL
}

func (s *SeaweedFSStore) objectURL(base *url.URL, objectPath string) *url.URL {
	u := *base
	u.Path = path.Join(base.Path, objectPath)
	if strings.HasSuffix(objectPath, "/") && !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return &u
}
