-- 确保 pgvector 扩展已安装
CREATE EXTENSION IF NOT EXISTS vector;

-- 知识文档表
CREATE TABLE IF NOT EXISTS knowledge_documents (
    id                      BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    tenant_id               BIGINT NOT NULL,
    title                   TEXT NOT NULL,
    source_type             VARCHAR(16) NOT NULL,       -- pdf/docx/xlsx/md/txt
    source_path             TEXT,
    content_md              TEXT NOT NULL,              -- 统一 Markdown 格式
    checksum                VARCHAR(64),               -- SHA-256 文件去重
    chunk_count             INT NOT NULL DEFAULT 0,
    attachment_provider     TEXT NOT NULL DEFAULT '',
    attachment_path         TEXT NOT NULL DEFAULT '',
    attachment_url          TEXT NOT NULL DEFAULT '',
    attachment_collection   TEXT NOT NULL DEFAULT '',
    attachment_content_type TEXT NOT NULL DEFAULT '',
    attachment_size_bytes   BIGINT NOT NULL DEFAULT 0,
    created_at              TIMESTAMPTZ DEFAULT NOW(),
    updated_at              TIMESTAMPTZ DEFAULT NOW()
);

-- 知识块表（向量存储）
CREATE TABLE IF NOT EXISTS knowledge_chunks (
    id          BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    tenant_id   BIGINT NOT NULL,
    document_id BIGINT NOT NULL REFERENCES knowledge_documents(id) ON DELETE CASCADE,
    chunk_index INT NOT NULL,
    content     TEXT NOT NULL,
    embedding   vector(%[1]d) NOT NULL,
    metadata    JSONB DEFAULT '{}',
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 兼容早期无维度约束的表结构；向量索引要求 vector 列声明固定维度
ALTER TABLE knowledge_chunks
    ALTER COLUMN embedding TYPE vector(%[1]d) USING embedding::vector(%[1]d),
    ALTER COLUMN embedding SET NOT NULL;

%[2]s

-- 租户隔离索引
CREATE INDEX IF NOT EXISTS idx_chunks_tenant ON knowledge_chunks (tenant_id);
CREATE INDEX IF NOT EXISTS idx_documents_tenant ON knowledge_documents (tenant_id);
CREATE INDEX IF NOT EXISTS idx_documents_attachment_path
ON knowledge_documents (tenant_id, attachment_provider, attachment_path)
WHERE attachment_path <> '';
CREATE INDEX IF NOT EXISTS idx_chunks_document ON knowledge_chunks (document_id);
