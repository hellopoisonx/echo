package ingest

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"

	"github.com/hellopoisonx/echo/internal/chunker"
	"github.com/hellopoisonx/echo/internal/embedding"
	"github.com/hellopoisonx/echo/internal/parser"
	"github.com/hellopoisonx/echo/internal/store"
)

// Service 文档摄入服务
type Service struct {
	store     store.Store
	emb       embedding.Client
	registry  *parser.Registry
	chunker   *chunker.Chunker
}

// NewService 创建摄入服务
func NewService(s store.Store, e embedding.Client, r *parser.Registry, chunkSize, chunkOverlap int) *Service {
	return &Service{
		store:    s,
		emb:      e,
		registry: r,
		chunker:  chunker.New(chunkSize, chunkOverlap),
	}
}

// IngestResult 摄入结果
type IngestResult struct {
	DocumentID int64 `json:"document_id"`
	ChunkCount int   `json:"chunk_count"`
	Skipped    bool  `json:"skipped"`    // 重复文档跳过
	ExistingID int64 `json:"existing_id"` // 已存在的文档 ID
}

// Ingest 执行文档摄入流程：解析 → 切片 → 向量化 → 存储
func (s *Service) Ingest(ctx context.Context, filePath string, tenantID int64, title string) (*IngestResult, error) {
	// 1. 计算文件校验和
	checksum, err := fileChecksum(filePath)
	if err != nil {
		return nil, fmt.Errorf("计算文件校验和失败: %w", err)
	}

	// 2. 检查重复
	existing, err := s.store.GetDocumentByChecksum(ctx, checksum, tenantID)
	if err != nil {
		return nil, fmt.Errorf("检查重复文档失败: %w", err)
	}
	if existing != nil {
		return &IngestResult{
			Skipped:    true,
			ExistingID: existing.ID,
		}, nil
	}

	// 3. 解析文档
	contentMD, err := s.registry.Parse(ctx, filePath)
	if err != nil {
		return nil, fmt.Errorf("解析文档失败: %w", err)
	}

	// 4. 切片
	textChunks := s.chunker.Chunk(contentMD)
	if len(textChunks) == 0 {
		return nil, fmt.Errorf("文档切片结果为空")
	}

	// 5. 向量化
	texts := make([]string, len(textChunks))
	for i, c := range textChunks {
		texts[i] = c.Content
	}
	vectors, err := s.emb.Embed(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("向量化失败: %w", err)
	}

	// 6. 保存文档
	if title == "" {
		title = fileNameWithoutExt(filePath)
	}
	doc := &store.Document{
		TenantID:   tenantID,
		Title:      title,
		SourceType: parser.SourceType(filePath),
		SourcePath: filePath,
		ContentMD:  contentMD,
		Checksum:   checksum,
		ChunkCount: len(textChunks),
	}
	if err := s.store.SaveDocument(ctx, doc); err != nil {
		return nil, fmt.Errorf("保存文档失败: %w", err)
	}

	// 7. 保存知识块
	chunks := make([]*store.Chunk, len(textChunks))
	for i, tc := range textChunks {
		chunks[i] = &store.Chunk{
			TenantID:   tenantID,
			DocumentID: doc.ID,
			ChunkIndex: tc.Index,
			Content:    tc.Content,
			Embedding:  vectors[i],
			Metadata:   map[string]any{},
		}
	}
	if err := s.store.SaveChunks(ctx, chunks); err != nil {
		return nil, fmt.Errorf("保存知识块失败: %w", err)
	}

	return &IngestResult{
		DocumentID: doc.ID,
		ChunkCount: len(textChunks),
	}, nil
}

// fileChecksum 计算文件 SHA-256 校验和
func fileChecksum(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash), nil
}

// fileNameWithoutExt 获取不含扩展名的文件名
func fileNameWithoutExt(path string) string {
	base := path
	if idx := len(path) - 1; idx >= 0 {
		for i := idx; i >= 0; i-- {
			if path[i] == '/' || path[i] == '\\' {
				base = path[i+1:]
				break
			}
			if i == 0 {
				base = path
			}
		}
	}
	// 去掉扩展名
	for i := len(base) - 1; i >= 0; i-- {
		if base[i] == '.' {
			return base[:i]
		}
	}
	return base
}
