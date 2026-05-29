-- 原始附件对象引用。文件内容存储在 SeaweedFS，PG 只保存可审计的引用信息。
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS attachment_provider TEXT NOT NULL DEFAULT '';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS attachment_path TEXT NOT NULL DEFAULT '';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS attachment_url TEXT NOT NULL DEFAULT '';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS attachment_collection TEXT NOT NULL DEFAULT '';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS attachment_content_type TEXT NOT NULL DEFAULT '';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS attachment_size_bytes BIGINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_documents_attachment_path
ON knowledge_documents (tenant_id, attachment_provider, attachment_path)
WHERE attachment_path <> '';
