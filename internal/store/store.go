package store

import (
	"context"
	"time"
)

// Store 定义向量存储接口
type Store interface {
	// Init 初始化数据库（运行迁移）
	Init(ctx context.Context) error
	// Close 关闭连接池
	Close() error

	// SaveDocument 保存文档元数据
	SaveDocument(ctx context.Context, doc *Document) error
	// GetDocument 获取文档详情
	GetDocument(ctx context.Context, id, tenantID int64) (*Document, error)
	// ListDocuments 列出租户下所有文档
	ListDocuments(ctx context.Context, tenantID int64) ([]*Document, error)
	// DeleteDocument 删除文档（级联删除 chunks）
	DeleteDocument(ctx context.Context, id, tenantID int64) error
	// GetDocumentByChecksum 按文件校验和查找重复文档
	GetDocumentByChecksum(ctx context.Context, checksum string, tenantID int64) (*Document, error)

	// SaveChunks 批量保存知识块
	SaveChunks(ctx context.Context, chunks []*Chunk) error
	// SearchSimilar 向量相似度检索
	SearchSimilar(ctx context.Context, queryVector []float64, topK int, tenantID int64) ([]*ChunkResult, error)
}

// Document 知识文档
type Document struct {
	ID         int64     `json:"id"`
	TenantID   int64     `json:"tenant_id"`
	Title      string    `json:"title"`
	SourceType string    `json:"source_type"`
	SourcePath string    `json:"source_path"`
	ContentMD  string    `json:"content_md"`
	Checksum   string    `json:"checksum"`
	ChunkCount int       `json:"chunk_count"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Chunk 知识块
type Chunk struct {
	ID         int64          `json:"id"`
	TenantID   int64          `json:"tenant_id"`
	DocumentID int64          `json:"document_id"`
	ChunkIndex int            `json:"chunk_index"`
	Content    string         `json:"content"`
	Embedding  []float64      `json:"embedding"`
	Metadata   map[string]any `json:"metadata"`
	CreatedAt  time.Time      `json:"created_at"`
}

// ChunkResult 检索结果
type ChunkResult struct {
	Chunk
	Score         float64 `json:"score"`          // 相似度分数
	DocumentTitle string  `json:"document_title"` // 所属文档标题
}
