package ingest

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/hellopoisonx/echo/internal/analyzer"
	"github.com/hellopoisonx/echo/internal/blob"
	"github.com/hellopoisonx/echo/internal/chunker"
	"github.com/hellopoisonx/echo/internal/embedding"
	"github.com/hellopoisonx/echo/internal/llm"
	"github.com/hellopoisonx/echo/internal/parser"
	"github.com/hellopoisonx/echo/internal/store"
)

// Service 文档摄入服务
type Service struct {
	store     store.Store
	blobStore blob.Store
	emb       embedding.Client
	llm       llm.Client
	registry  *parser.Registry
	chunker   *chunker.Chunker
}

// NewService 创建摄入服务
func NewService(
	s store.Store,
	b blob.Store,
	e embedding.Client,
	l llm.Client,
	r *parser.Registry,
	chunkSize, chunkOverlap int,
) *Service {
	return &Service{
		store:     s,
		blobStore: b,
		emb:       e,
		llm:       l,
		registry:  r,
		chunker:   chunker.New(chunkSize, chunkOverlap),
	}
}

// IngestResult 摄入结果
type IngestResult struct {
	DocumentID int64 `json:"document_id"`
	ChunkCount int   `json:"chunk_count"`
	Skipped    bool  `json:"skipped"`     // 重复文档跳过
	ExistingID int64 `json:"existing_id"` // 已存在的文档 ID
}

// Ingest 执行文档摄入流程：解析 → LLM 分析/结构化 → 切片 → 向量化 → 存储
func (s *Service) Ingest(ctx context.Context, filePath string, tenantID int64, title, description string, tags []string, analyze bool) (*IngestResult, error) {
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

	// 4. 可选 LLM 分析：生成摘要、标签和结构化 Markdown。
	titleProvided := title != ""
	if !titleProvided {
		title = fileNameWithoutExt(filePath)
	}

	summary := ""
	documentType := "unknown"
	language := "unknown"
	tags = analyzer.NormalizeTags(tags)

	if analyze {
		analysis, err := analyzer.AnalyzeDocument(ctx, s.llm, contentMD, description, title)
		if err != nil {
			return nil, fmt.Errorf("分析文档失败: %w", err)
		}
		if analysis.Title != "" && !titleProvided {
			title = analysis.Title
		}
		summary = analysis.Summary
		documentType = analysis.DocumentType
		language = analysis.Language
		contentMD = analysis.StructuredMarkdown
		tags = analyzer.NormalizeTags(append(tags, append(analysis.Tags, analysis.NormalizedTags...)...))
	}

	// 5. 切片
	textChunks := s.chunker.Chunk(contentMD)
	if len(textChunks) == 0 {
		return nil, fmt.Errorf("文档切片结果为空")
	}

	// 6. 向量化
	texts := make([]string, len(textChunks))
	for i, c := range textChunks {
		texts[i] = c.Content
	}
	vectors, err := s.emb.Embed(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("向量化失败: %w", err)
	}

	// 7. 可选保存原始附件到 SeaweedFS；PG 只保存对象引用。
	var attachment *blob.ObjectRef
	if s.blobStore != nil {
		attachment, err = s.blobStore.Put(ctx, blob.PutRequest{
			TenantID:     tenantID,
			LocalPath:    filePath,
			Checksum:     checksum,
			OriginalName: filepath.Base(filePath),
		})
		if err != nil {
			return nil, fmt.Errorf("保存原始附件失败: %w", err)
		}
	}

	// 8. 保存文档
	doc := &store.Document{
		TenantID:     tenantID,
		Title:        title,
		Description:  description,
		Summary:      summary,
		DocumentType: documentType,
		Language:     language,
		SourceType:   parser.SourceType(filePath),
		SourcePath:   filePath,
		ContentMD:    contentMD,
		Checksum:     checksum,
		Tags:         tags,
		ChunkCount:   len(textChunks),
	}
	if attachment != nil {
		doc.AttachmentProvider = attachment.Provider
		doc.AttachmentPath = attachment.Path
		doc.AttachmentURL = attachment.URL
		doc.AttachmentCollection = attachment.Collection
		doc.AttachmentContentType = attachment.ContentType
		doc.AttachmentSizeBytes = attachment.SizeBytes
	}
	if err := s.store.SaveDocument(ctx, doc); err != nil {
		return nil, fmt.Errorf("保存文档失败: %w", err)
	}

	// 9. 保存知识块
	chunks := make([]*store.Chunk, len(textChunks))
	for i, tc := range textChunks {
		metadata := map[string]any{
			"tags":         tags,
			"heading_path": tc.HeadingPath,
		}
		if len(tc.HeadingPath) > 0 {
			metadata["heading"] = tc.HeadingPath[len(tc.HeadingPath)-1]
		}

		chunks[i] = &store.Chunk{
			TenantID:   tenantID,
			DocumentID: doc.ID,
			ChunkIndex: tc.Index,
			Content:    tc.Content,
			Embedding:  vectors[i],
			Metadata:   metadata,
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
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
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
