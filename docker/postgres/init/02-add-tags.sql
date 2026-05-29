-- 新增 tags 列
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS tags TEXT[] DEFAULT '{}';

-- tags 数组 GIN 索引，加速 && 重叠查询
CREATE INDEX IF NOT EXISTS idx_documents_tags ON knowledge_documents USING GIN (tags);
