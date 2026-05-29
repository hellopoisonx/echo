-- 文档分析结果字段
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS summary TEXT NOT NULL DEFAULT '';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS document_type TEXT NOT NULL DEFAULT 'unknown';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS language TEXT NOT NULL DEFAULT 'unknown';

-- 全文检索索引。使用 expression index 避免兼容旧表生成列变更。
CREATE INDEX IF NOT EXISTS idx_chunks_content_fts
ON knowledge_chunks USING GIN (to_tsvector('simple', coalesce(content, '')));

-- chunk metadata 中 tags/headings 等结构字段的 JSONB 检索索引。
CREATE INDEX IF NOT EXISTS idx_chunks_metadata_gin
ON knowledge_chunks USING GIN (metadata jsonb_path_ops);
