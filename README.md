# Echo

个人知识问答平台。将知识信息向量化存储，借助 RAG 实现对个人知识的回顾与总结。

## 功能

- 📄 **多格式导入**：支持 PDF、DOCX、XLSX、Markdown、TXT
- 🔍 **RAG 问答**：基于向量检索 + LLM 生成，回答附带引用来源
- 👥 **多租户隔离**：基于 `tenant_id` 的行级数据隔离
- ⚙️ **独立配置**：向量化模型和 LLM 可分别配置，支持 OpenAI / Ollama

## 架构

```
用户 → CLI → Domain Service → Store (pgvector)
                   ↕
              Embedding Client
              LLM Client
```

### 摄入流程

```
文件 → Parser（解析为 Markdown）→ Chunker（文本切分）→ Embedding（向量化）→ pgvector（存储）
```

### RAG 问答流程

```
问题 → Embedding（向量化）→ pgvector（相似度检索 top-K）→ 组装 Prompt → LLM（生成回答）
```

## 安装

```bash
go build -o echo ./cmd/echo
```

## 配置

复制示例配置并修改：

```bash
cp config.example.yaml echo.yaml
```

关键配置项：

```yaml
# 向量化模型（独立配置）
embedding:
  provider: openai          # openai / ollama
  model: text-embedding-3-small
  api_key: ""               # 或设置环境变量 ECHO_EMBEDDING_API_KEY
  dimension: 1536

# LLM 模型（独立配置）
llm:
  provider: openai          # openai / ollama
  model: gpt-4o-mini
  api_key: ""               # 或设置环境变量 ECHO_LLM_API_KEY
```

### 使用 Ollama

```yaml
embedding:
  provider: ollama
  model: nomic-embed-text
  base_url: http://localhost:11434/v1
  api_key: ollama
  dimension: 768

llm:
  provider: ollama
  model: qwen3:8b
  base_url: http://localhost:11434/v1
  api_key: ollama
```

## 使用

```bash
# 导入知识文档
echo ingest ./notes.pdf
echo ingest ./report.docx -t "2024年度报告"
echo ingest ./data.xlsx

# RAG 问答
echo ask "什么是 RAG？"
echo ask "总结一下年度报告的关键指标" -k 10

# 知识管理
echo knowledge list
echo knowledge show 1
echo knowledge delete 1
```

## 前置依赖

- PostgreSQL 17+（需安装 pgvector 扩展）
- OpenAI API Key 或 Ollama 服务

## 项目结构

```
echo/
├── cmd/echo/main.go           # CLI 入口
├── internal/
│   ├── cli/                   # cobra 命令
│   ├── config/                # 配置加载（viper）
│   ├── chunker/               # 文本切分
│   ├── domain/
│   │   ├── ingest/            # 文档摄入编排
│   │   ├── retrieval/         # RAG 检索
│   │   └── knowledge/         # 知识 CRUD
│   ├── embedding/             # 向量化（OpenAI/Ollama）
│   ├── llm/                   # LLM 调用（OpenAI/Ollama）
│   ├── parser/                # 文档解析 → Markdown
│   └── store/                 # pgvector 存储
├── config.example.yaml
└── go.mod
```

## License

MIT
