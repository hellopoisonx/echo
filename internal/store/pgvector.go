package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hellopoisonx/echo/internal/config"
)

//go:embed migration/001_init.sql
var migrationSQL string

// PgVectorStore 基于 pgx + pgvector 的存储实现
type PgVectorStore struct {
	pool *pgxpool.Pool
	dim  int // 向量维度
}

// NewPgVectorStore 创建 pgvector 存储
func NewPgVectorStore(cfg config.DatabaseConfig, dim int) (*PgVectorStore, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("解析数据库 DSN 失败: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		return nil, fmt.Errorf("创建连接池失败: %w", err)
	}

	return &PgVectorStore{pool: pool, dim: dim}, nil
}

func (s *PgVectorStore) Init(ctx context.Context) error {
	// 运行迁移
	if _, err := s.pool.Exec(ctx, migrationSQL); err != nil {
		return fmt.Errorf("运行数据库迁移失败: %w", err)
	}
	return nil
}

func (s *PgVectorStore) Close() error {
	s.pool.Close()
	return nil
}

func (s *PgVectorStore) SaveDocument(ctx context.Context, doc *Document) error {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO knowledge_documents (tenant_id, title, source_type, source_path, content_md, checksum, chunk_count)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at
	`, doc.TenantID, doc.Title, doc.SourceType, doc.SourcePath, doc.ContentMD, doc.Checksum, doc.ChunkCount,
	).Scan(&doc.ID, &doc.CreatedAt, &doc.UpdatedAt)
	if err != nil {
		return fmt.Errorf("保存文档失败: %w", err)
	}
	return nil
}

func (s *PgVectorStore) GetDocument(ctx context.Context, id, tenantID int64) (*Document, error) {
	doc := &Document{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, tenant_id, title, source_type, source_path, content_md, checksum, chunk_count, created_at, updated_at
		FROM knowledge_documents WHERE id = $1 AND tenant_id = $2
	`, id, tenantID,
	).Scan(&doc.ID, &doc.TenantID, &doc.Title, &doc.SourceType, &doc.SourcePath,
		&doc.ContentMD, &doc.Checksum, &doc.ChunkCount, &doc.CreatedAt, &doc.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("查询文档失败: %w", err)
	}
	return doc, nil
}

func (s *PgVectorStore) ListDocuments(ctx context.Context, tenantID int64) ([]*Document, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, tenant_id, title, source_type, source_path, content_md, checksum, chunk_count, created_at, updated_at
		FROM knowledge_documents WHERE tenant_id = $1 ORDER BY created_at DESC
	`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("列出文档失败: %w", err)
	}
	defer rows.Close()

	var docs []*Document
	for rows.Next() {
		doc := &Document{}
		if err := rows.Scan(&doc.ID, &doc.TenantID, &doc.Title, &doc.SourceType, &doc.SourcePath,
			&doc.ContentMD, &doc.Checksum, &doc.ChunkCount, &doc.CreatedAt, &doc.UpdatedAt); err != nil {
			return nil, fmt.Errorf("扫描文档行失败: %w", err)
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func (s *PgVectorStore) DeleteDocument(ctx context.Context, id, tenantID int64) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM knowledge_documents WHERE id = $1 AND tenant_id = $2
	`, id, tenantID)
	if err != nil {
		return fmt.Errorf("删除文档失败: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *PgVectorStore) GetDocumentByChecksum(ctx context.Context, checksum string, tenantID int64) (*Document, error) {
	doc := &Document{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, tenant_id, title, source_type, source_path, content_md, checksum, chunk_count, created_at, updated_at
		FROM knowledge_documents WHERE checksum = $1 AND tenant_id = $2
	`, checksum, tenantID,
	).Scan(&doc.ID, &doc.TenantID, &doc.Title, &doc.SourceType, &doc.SourcePath,
		&doc.ContentMD, &doc.Checksum, &doc.ChunkCount, &doc.CreatedAt, &doc.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("按校验和查询文档失败: %w", err)
	}
	return doc, nil
}

func (s *PgVectorStore) SaveChunks(ctx context.Context, chunks []*Chunk) error {
	if len(chunks) == 0 {
		return nil
	}

	// 构建批量插入
	batchSize := 100
	for i := 0; i < len(chunks); i += batchSize {
		end := i + batchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		batch := chunks[i:end]

		var placeholders []string
		var args []any
		argIdx := 1

		for _, c := range batch {
			placeholders = append(placeholders, fmt.Sprintf(
				"($%d, $%d, $%d, $%d, $%d, $%d::vector, $%d)",
				argIdx, argIdx+1, argIdx+2, argIdx+3, argIdx+4, argIdx+5, argIdx+6,
			))
			argIdx += 7

			metaJSON, _ := json.Marshal(c.Metadata)
			vecStr := floatSliceToVector(c.Embedding)

			args = append(args, c.TenantID, c.DocumentID, c.ChunkIndex, c.Content, vecStr, metaJSON, c.DocumentID)
		}

		// 修正参数数量：7 个参数每行，上面多加了一个 DocumentID
		// 重新计算
		placeholders = nil
		args = nil
		argIdx = 1

		for _, c := range batch {
			placeholders = append(placeholders, fmt.Sprintf(
				"($%d, $%d, $%d, $%d, $%d::vector, $%d)",
				argIdx, argIdx+1, argIdx+2, argIdx+3, argIdx+4, argIdx+5,
			))
			argIdx += 6

			metaJSON, _ := json.Marshal(c.Metadata)
			vecStr := floatSliceToVector(c.Embedding)

			args = append(args, c.TenantID, c.DocumentID, c.ChunkIndex, c.Content, vecStr, metaJSON)
		}

		query := fmt.Sprintf(`
			INSERT INTO knowledge_chunks (tenant_id, document_id, chunk_index, content, embedding, metadata)
			VALUES %s
		`, strings.Join(placeholders, ", "))

		if _, err := s.pool.Exec(ctx, query, args...); err != nil {
			return fmt.Errorf("批量保存知识块失败: %w", err)
		}
	}

	// 更新文档的 chunk_count
	if len(chunks) > 0 {
		docID := chunks[0].DocumentID
		_, err := s.pool.Exec(ctx, `
			UPDATE knowledge_documents SET chunk_count = $1, updated_at = NOW() WHERE id = $2
		`, len(chunks), docID)
		if err != nil {
			return fmt.Errorf("更新文档 chunk_count 失败: %w", err)
		}
	}

	return nil
}

func (s *PgVectorStore) SearchSimilar(ctx context.Context, queryVector []float64, topK int, tenantID int64) ([]*ChunkResult, error) {
	vecStr := floatSliceToVector(queryVector)

	rows, err := s.pool.Query(ctx, `
		SELECT
			c.id, c.tenant_id, c.document_id, c.chunk_index, c.content, c.metadata, c.created_at,
			1 - (c.embedding <=> $1::vector) AS score,
			d.title AS document_title
		FROM knowledge_chunks c
		JOIN knowledge_documents d ON d.id = c.document_id
		WHERE c.tenant_id = $2
		ORDER BY c.embedding <=> $1::vector
		LIMIT $3
	`, vecStr, tenantID, topK)
	if err != nil {
		return nil, fmt.Errorf("向量检索失败: %w", err)
	}
	defer rows.Close()

	var results []*ChunkResult
	for rows.Next() {
		var r ChunkResult
		var metaJSON []byte
		if err := rows.Scan(
			&r.ID, &r.TenantID, &r.DocumentID, &r.ChunkIndex, &r.Content, &metaJSON, &r.CreatedAt,
			&r.Score, &r.DocumentTitle,
		); err != nil {
			return nil, fmt.Errorf("扫描检索结果失败: %w", err)
		}
		if len(metaJSON) > 0 {
			_ = json.Unmarshal(metaJSON, &r.Metadata)
		}
		results = append(results, &r)
	}
	return results, rows.Err()
}

// floatSliceToVector 将 float64 切片转为 pgvector 格式字符串
func floatSliceToVector(v []float64) string {
	if len(v) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(fmt.Sprintf("%f", f))
	}
	b.WriteByte(']')
	return b.String()
}
