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

//go:embed migration/002_add_tags.sql
var migrationTagsSQL string

//go:embed migration/003_add_document_analysis_and_fts.sql
var migrationAnalysisFTSSQL string

//go:embed migration/004_add_attachments.sql
var migrationAttachmentsSQL string

//go:embed migration/005_bot_user_tenants.sql
var migrationBotUserTenantsSQL string
const hnswMaxDimensions = 2000

// PgVectorStore 基于 pgx + pgvector 的存储实现
type PgVectorStore struct {
	pool *pgxpool.Pool
	dim  int // 向量维度
}

// NewPgVectorStore 创建 pgvector 存储
func NewPgVectorStore(cfg config.DatabaseConfig, dim int) (*PgVectorStore, error) {
	if dim <= 0 {
		return nil, fmt.Errorf("embedding 维度必须为正整数: %d", dim)
	}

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
	// 运行迁移。pgvector 的向量索引要求 vector 列声明固定维度。
	migration := fmt.Sprintf(migrationSQL, s.dim, vectorIndexSQL(s.dim))
	if _, err := s.pool.Exec(ctx, migration); err != nil {
		return fmt.Errorf("运行数据库迁移失败: %w", err)
	}

	// 运行增量迁移。
	if _, err := s.pool.Exec(ctx, migrationTagsSQL); err != nil {
		return fmt.Errorf("运行 tags 迁移失败: %w", err)
	}

	if _, err := s.pool.Exec(ctx, migrationAnalysisFTSSQL); err != nil {
		return fmt.Errorf("运行文档分析/全文检索迁移失败: %w", err)
	}

	if _, err := s.pool.Exec(ctx, migrationAttachmentsSQL); err != nil {
		return fmt.Errorf("运行附件引用迁移失败: %w", err)
	}

	if _, err := s.pool.Exec(ctx, migrationBotUserTenantsSQL); err != nil {
		return fmt.Errorf("运行租户映射迁移失败: %w", err)
	}

	return nil
}


func vectorIndexSQL(dim int) string {
	if dim > hnswMaxDimensions {
		return "-- embedding 维度超过 pgvector HNSW 索引限制，跳过向量索引创建"
	}

	return `-- 向量检索索引（HNSW，适合高召回场景）
CREATE INDEX IF NOT EXISTS idx_chunks_embedding ON knowledge_chunks
    USING hnsw (embedding vector_cosine_ops);`
}

func (s *PgVectorStore) Close() error {
	s.pool.Close()
	return nil
}

func (s *PgVectorStore) SaveDocument(ctx context.Context, doc *Document) error {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO knowledge_documents (
			tenant_id, title, description, summary, document_type, language,
			source_type, source_path, content_md, checksum, tags, chunk_count,
			attachment_provider, attachment_path, attachment_url, attachment_collection,
			attachment_content_type, attachment_size_bytes
		)
		VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17, $18
		)
		RETURNING id, created_at, updated_at
	`, doc.TenantID, doc.Title, doc.Description, doc.Summary, doc.DocumentType, doc.Language,
		doc.SourceType, doc.SourcePath, doc.ContentMD, doc.Checksum, doc.Tags, doc.ChunkCount,
		doc.AttachmentProvider, doc.AttachmentPath, doc.AttachmentURL, doc.AttachmentCollection,
		doc.AttachmentContentType, doc.AttachmentSizeBytes,
	).Scan(&doc.ID, &doc.CreatedAt, &doc.UpdatedAt)
	if err != nil {
		return fmt.Errorf("保存文档失败: %w", err)
	}
	return nil
}

func (s *PgVectorStore) GetDocument(ctx context.Context, id, tenantID int64) (*Document, error) {
	doc := &Document{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, tenant_id, title, description, summary, document_type, language,
			source_type, source_path, content_md, checksum, tags, chunk_count,
			attachment_provider, attachment_path, attachment_url, attachment_collection,
			attachment_content_type, attachment_size_bytes, created_at, updated_at
		FROM knowledge_documents WHERE id = $1 AND tenant_id = $2
	`, id, tenantID,
	).Scan(
		&doc.ID, &doc.TenantID, &doc.Title, &doc.Description, &doc.Summary, &doc.DocumentType, &doc.Language,
		&doc.SourceType, &doc.SourcePath, &doc.ContentMD, &doc.Checksum, &doc.Tags, &doc.ChunkCount,
		&doc.AttachmentProvider, &doc.AttachmentPath, &doc.AttachmentURL, &doc.AttachmentCollection,
		&doc.AttachmentContentType, &doc.AttachmentSizeBytes, &doc.CreatedAt, &doc.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("查询文档失败: %w", err)
	}
	return doc, nil
}

func (s *PgVectorStore) ListDocuments(ctx context.Context, tenantID int64) ([]*Document, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, tenant_id, title, description, summary, document_type, language,
			source_type, source_path, content_md, checksum, tags, chunk_count,
			attachment_provider, attachment_path, attachment_url, attachment_collection,
			attachment_content_type, attachment_size_bytes, created_at, updated_at
		FROM knowledge_documents WHERE tenant_id = $1 ORDER BY created_at DESC
	`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("列出文档失败: %w", err)
	}
	defer rows.Close()

	var docs []*Document
	for rows.Next() {
		doc := &Document{}
		if err := rows.Scan(
			&doc.ID, &doc.TenantID, &doc.Title, &doc.Description, &doc.Summary, &doc.DocumentType, &doc.Language,
			&doc.SourceType, &doc.SourcePath, &doc.ContentMD, &doc.Checksum, &doc.Tags, &doc.ChunkCount,
			&doc.AttachmentProvider, &doc.AttachmentPath, &doc.AttachmentURL, &doc.AttachmentCollection,
			&doc.AttachmentContentType, &doc.AttachmentSizeBytes, &doc.CreatedAt, &doc.UpdatedAt,
		); err != nil {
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
		SELECT id, tenant_id, title, description, summary, document_type, language,
			source_type, source_path, content_md, checksum, tags, chunk_count,
			attachment_provider, attachment_path, attachment_url, attachment_collection,
			attachment_content_type, attachment_size_bytes, created_at, updated_at
		FROM knowledge_documents WHERE checksum = $1 AND tenant_id = $2
	`, checksum, tenantID,
	).Scan(
		&doc.ID, &doc.TenantID, &doc.Title, &doc.Description, &doc.Summary, &doc.DocumentType, &doc.Language,
		&doc.SourceType, &doc.SourcePath, &doc.ContentMD, &doc.Checksum, &doc.Tags, &doc.ChunkCount,
		&doc.AttachmentProvider, &doc.AttachmentPath, &doc.AttachmentURL, &doc.AttachmentCollection,
		&doc.AttachmentContentType, &doc.AttachmentSizeBytes, &doc.CreatedAt, &doc.UpdatedAt,
	)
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
				"($%d, $%d, $%d, $%d, $%d::vector, $%d)",
				argIdx, argIdx+1, argIdx+2, argIdx+3, argIdx+4, argIdx+5,
			))
			argIdx += 6

			metaJSON, err := json.Marshal(c.Metadata)
			if err != nil {
				return fmt.Errorf("序列化知识块 metadata 失败: %w", err)
			}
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
		tenantID := chunks[0].TenantID
		_, err := s.pool.Exec(ctx, `
			UPDATE knowledge_documents SET chunk_count = $1, updated_at = NOW() WHERE id = $2 AND tenant_id = $3
		`, len(chunks), docID, tenantID)
		if err != nil {
			return fmt.Errorf("更新文档 chunk_count 失败: %w", err)
		}
	}

	return nil
}

func (s *PgVectorStore) SearchSimilar(ctx context.Context, queryVector []float64, topK int, tenantID int64, tags []string) ([]*ChunkResult, error) {
	return s.HybridSearch(ctx, "", queryVector, topK, tenantID, tags)
}

func (s *PgVectorStore) HybridSearch(ctx context.Context, queryText string, queryVector []float64, topK int, tenantID int64, tags []string) ([]*ChunkResult, error) {
	vecStr := floatSliceToVector(queryVector)
	if topK <= 0 {
		topK = 5
	}

	query := `
		WITH query_input AS (
			SELECT
				$1::vector AS query_vector,
				plainto_tsquery('simple', $2) AS text_query,
				$5::text[] AS query_tags
		), scored AS (
			SELECT
				c.id, c.tenant_id, c.document_id, c.chunk_index, c.content, c.metadata, c.created_at,
				d.title AS document_title,
				1 - (c.embedding <=> qi.query_vector) AS vector_score,
				CASE
					WHEN $2 = '' THEN 0::real
					ELSE ts_rank_cd(to_tsvector('simple', coalesce(c.content, '')), qi.text_query)
				END AS text_score,
				CASE
					WHEN qi.query_tags = '{}' THEN 0::real
					WHEN d.tags && qi.query_tags THEN 1::real
					WHEN EXISTS (
						SELECT 1
						FROM jsonb_array_elements_text(coalesce(c.metadata->'tags', '[]'::jsonb)) AS mt(tag)
						WHERE mt.tag = ANY(qi.query_tags)
					) THEN 0.8::real
					ELSE 0::real
				END AS tag_score
			FROM knowledge_chunks c
			JOIN knowledge_documents d ON d.id = c.document_id AND d.tenant_id = c.tenant_id
			CROSS JOIN query_input qi
			WHERE c.tenant_id = $3
		)
		SELECT id, tenant_id, document_id, chunk_index, content, metadata, created_at,
			(vector_score * 0.7 + LEAST(text_score, 1) * 0.2 + tag_score * 0.1) AS score,
			document_title
		FROM scored
		ORDER BY score DESC, vector_score DESC
		LIMIT $4`

	rows, err := s.pool.Query(ctx, query, vecStr, strings.TrimSpace(queryText), tenantID, topK, tags)
	if err != nil {
		return nil, fmt.Errorf("混合检索失败: %w", err)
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

func (s *PgVectorStore) LookupTenant(ctx context.Context, senderID string) (int64, error) {
	var tenantID int64
	err := s.pool.QueryRow(ctx, `
		SELECT tenant_id FROM bot_user_tenants WHERE sender_id = $1
	`, senderID).Scan(&tenantID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, ErrTenantNotFound
		}
		return 0, fmt.Errorf("查询租户映射失败: %w", err)
	}
	return tenantID, nil
}

func (s *PgVectorStore) CreateTenantMapping(ctx context.Context, senderID string, tenantID int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO bot_user_tenants (sender_id, tenant_id)
		VALUES ($1, $2)
		ON CONFLICT (sender_id) DO NOTHING
	`, senderID, tenantID)
	if err != nil {
		return fmt.Errorf("创建租户映射失败: %w", err)
	}
	return nil
}
