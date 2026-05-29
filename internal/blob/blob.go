package blob

import "context"

// Store 保存和删除原始附件对象。
type Store interface {
	Put(ctx context.Context, req PutRequest) (*ObjectRef, error)
	Delete(ctx context.Context, ref ObjectRef) error
}

// PutRequest 描述待上传的本地附件。
type PutRequest struct {
	TenantID     int64
	LocalPath    string
	Checksum     string
	OriginalName string
	ContentType  string
}

// ObjectRef 是保存在 PostgreSQL 中的对象引用，不包含文件内容。
type ObjectRef struct {
	Provider     string
	Path         string
	URL          string
	Collection   string
	OriginalName string
	ContentType  string
	SizeBytes    int64
}
