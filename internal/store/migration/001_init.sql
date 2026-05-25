-- 确保 pgvector 扩展已安装
CREATE EXTENSION IF NOT EXISTS vector;

-- 知识文档表
CREATE TABLE IF NOT EXISTS knowledge_documents (
    id          BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    tenant_id   BIGINT NOT NULL,
    title       TEXT NOT NULL,
    source_type VARCHAR(16) NOT NULL,       -- pdf/docx/xlsx/md/txt
    source_path TEXT,
    content_md  TEXT NOT NULL,              -- 统一 Markdown 格式
    checksum    VARCHAR(64),               -- SHA-256 文件去重
    chunk_count INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 知识块表（向量存储）
-- 注意：embedding 列的维度在初始化时根据配置动态创建
CREATE TABLE IF NOT EXISTS knowledge_chunks (
    id          BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    tenant_id   BIGINT NOT NULL,
    document_id BIGINT NOT NULL REFERENCES knowledge_documents(id) ON DELETE CASCADE,
    chunk_index INT NOT NULL,
    content     TEXT NOT NULL,
    embedding   vector,                     -- 无维度约束，插入时校验
    metadata    JSONB DEFAULT '{}',
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 向量检索索引（HNSW，适合高召回场景）
CREATE INDEX IF NOT EXISTS idx_chunks_embedding ON knowledge_chunks
    USING hnsw (embedding vector_cosine_ops);

-- 租户隔离索引
CREATE INDEX IF NOT EXISTS idx_chunks_tenant ON knowledge_chunks (tenant_id);
CREATE INDEX IF NOT EXISTS idx_documents_tenant ON knowledge_documents (tenant_id);
CREATE INDEX IF NOT EXISTS idx_chunks_document ON knowledge_chunks (document_id);
