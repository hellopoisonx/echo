# Echo

个人知识问答平台。将知识信息向量化存储，借助 RAG 实现对个人知识的回顾与总结。

## 功能

- 📄 **多格式导入**：支持 PDF、DOCX、XLSX、Markdown、TXT、YAML/JSON/TOML/INI/ENV/CSV
- 🧠 **LLM 文档分析**：上传时结合自然语言描述自动生成摘要、标签和结构化 Markdown
- 🔍 **RAG 问答**：LLM 分析问题后进行 tags + 全文 + pgvector 混合检索，回答附带引用来源
- 👥 **多租户隔离**：基于 `tenant_id` 的行级数据隔离
- ⚙️ **独立配置**：向量化模型和 LLM 可分别配置，支持 OpenAI / Ollama / 火山方舟向量化

## 架构

```
用户 → CLI → Domain Service → Store (pgvector)
                   ↕
              Embedding Client
              LLM Client
```

### 摄入流程

```
文件 + 自然语言描述 → Parser → LLM 分析（tags/summary/structured markdown）→ Chunker（保留标题路径）→ Embedding → pgvector + metadata
```

### RAG 问答流程

```
问题 → LLM 分析（改写查询/tags）→ Embedding → pgvector 混合检索（向量 + 全文 + tag 加权）→ 组装 Prompt → LLM（生成回答）
```

## 安装

```bash
go build -o echo ./cmd/echo
```

## 配置

> 所有配置项通过环境变量设置（`ECHO_` 前缀），支持 `.env` 文件或系统环境变量。

> 将 `.env.example` 复制为 `.env` 并修改：

> ```bash
cp .env.example .env
```

> 关键配置项：

> ```ini
# 向量化模型
ECHO_EMBEDDING_PROVIDER=openai       # openai / ollama / volcark
ECHO_EMBEDDING_MODEL=text-embedding-3-small
ECHO_EMBEDDING_BASE_URL=              # OpenAI 兼容 base URL
ECHO_EMBEDDING_ENDPOINT_URL=          # 可选：完整 embedding 端点 URL
ECHO_EMBEDDING_API_KEY=               # Bearer Token
ECHO_EMBEDDING_DIMENSION=1536

# LLM 模型
ECHO_LLM_PROVIDER=openai              # openai / ollama
ECHO_LLM_MODEL=gpt-4o-mini
ECHO_LLM_API_KEY=                     # Bearer Token
ECHO_LLM_TEMPERATURE=0.7
ECHO_LLM_MAX_TOKENS=2048
```

### 使用 Ollama

> ```ini
ECHO_EMBEDDING_PROVIDER=ollama
ECHO_EMBEDDING_MODEL=nomic-embed-text
ECHO_EMBEDDING_BASE_URL=http://localhost:11434/v1
ECHO_EMBEDDING_API_KEY=ollama
ECHO_EMBEDDING_DIMENSION=768

ECHO_LLM_PROVIDER=ollama
ECHO_LLM_MODEL=qwen3:8b
ECHO_LLM_BASE_URL=http://localhost:11434/v1
ECHO_LLM_API_KEY=ollama
```

### 使用火山方舟多模态向量化

> 火山方舟多模态向量化的完整端点是 `/api/v3/embeddings/multimodal`，不能直接用 OpenAI SDK 的 `/embeddings` 路径。将 `ECHO_EMBEDDING_PROVIDER` 设置为 `volcark` 后，Echo 会直接请求完整端点，不会再追加 `/embeddings`。

> ```ini
ECHO_EMBEDDING_PROVIDER=volcark
ECHO_EMBEDDING_MODEL=doubao-embedding-vision-251215
ECHO_EMBEDDING_ENDPOINT_URL=https://ark.cn-beijing.volces.com/api/v3/embeddings/multimodal
ECHO_EMBEDDING_API_KEY=               # Bearer Token
ECHO_EMBEDDING_DIMENSION=1024
ECHO_EMBEDDING_INSTRUCTIONS=为这个句子生成表示以用于检索相关文章
```

> 也可以只配置 `ECHO_EMBEDDING_BASE_URL=https://ark.cn-beijing.volces.com/api/v3`，程序会自动拼接为 `/embeddings/multimodal`。
## 使用

```bash
# 导入知识文档
# 默认启用 LLM 分析：生成摘要、标签和结构化 Markdown
echo ingest ./notes.pdf
echo ingest ./report.docx -t "2024年度报告" -d "公司年度经营报告，关注收入、利润、现金流" -g "年度报告,财务"
echo ingest ./data.xlsx --analyze=false

# RAG 问答
# ask 会先用 LLM 改写问题并抽取 tags，然后做向量 + 全文 + tag 混合检索
echo ask "什么是 RAG？"
echo ask "总结一下年度报告的关键指标" -k 10
echo ask "付款方式怎么写的" -g "合同,付款"

# 知识管理
echo knowledge list
echo knowledge show 1
echo knowledge delete 1
```

### AIM Bot 服务

Echo 可以作为 AIM 私聊 Bot 使用，支持：

- 文本私聊 → RAG 问答
- 发送附件 → 多附件上传会话 → 用户补充描述 → 确认导入知识库
- `sender_id → tenant_id` 映射，保证不同 AIM 用户的知识隔离

配置示例：

> ```ini
ECHO_BOT_ENABLED=true
ECHO_BOT_API_BASE_URL=http://127.0.0.1:8888
ECHO_BOT_TOKEN=aim_bot_xxx
ECHO_BOT_WEBHOOK_LISTEN_ADDR=:9000
ECHO_BOT_WEBHOOK_PATH=/aim/webhook
ECHO_BOT_WEBHOOK_SECRET=webhook_plaintext_secret
ECHO_BOT_WEBHOOK_URL=https://example.com/aim/webhook
ECHO_BOT_RAG_TOP_K=5
ECHO_BOT_UPLOAD_SESSION_TTL_MINUTES=30

ECHO_STORAGE_ENABLED=true              # Bot 文件上传建议启用 SeaweedFS
ECHO_STORAGE_PROVIDER=seaweedfs
ECHO_STORAGE_SEAWEEDFS_FILER_URL=http://localhost:8888
ECHO_STORAGE_SEAWEEDFS_PUBLIC_URL=
ECHO_STORAGE_SEAWEEDFS_ROOT=/echo
ECHO_STORAGE_SEAWEEDFS_COLLECTION=echo
```

启动：

> ```bash
echo serve
```

AIM webhook 配置到：`https://your-domain.example/aim/webhook`。本地联调可用 ngrok 暴露 `:9000`。

Bot token 至少需要包含以下 AIM action：
- `bot.message.send`：发送问答、上传状态与错误提示。
- `bot.attachment.download`：下载用户通过 AIM 发送的附件（附件导入必需）。
- `bot.webhook.write`、`bot.webhook.subscribe.message_created`：启动时自动注册/轮换 webhook。

文件上传状态机：

1. 用户发送一个或多个附件。Echo 下载附件并先保存到 SeaweedFS，回复“继续上传或发送完成上传”。
2. 用户发送 `完成上传`。Echo 列出附件并询问描述。
3. 用户发送描述文本。Echo 回显附件清单与描述摘要。
4. 用户发送 `确认导入`。Echo 对每个附件执行等价 `echo ingest <file> --description <描述>` 的摄入流程。

可用指令：

- `完成上传`：附件已全部发送，进入描述填写
- `确认导入`：描述已完整，开始摄入
- `修改描述：...`：更新描述
- `继续上传`：继续追加附件
- `取消`：取消本次上传会话

### Docker Compose 部署

`docker-compose.yaml` 已包含：

- `postgres`：pgvector 数据库
- `seaweedfs`：本地对象存储，用于保存 Bot 上传的原始附件
- `echo-migrate`：启动时执行数据库迁移
- `echo`：运行 `echo serve`，默认监听 `:9000`

启动前先配置必要环境变量：

```bash
export ECHO_BOT_TOKEN=aim_bot_xxx
export ECHO_BOT_WEBHOOK_SECRET=your_webhook_plaintext_secret
export ECHO_BOT_API_BASE_URL=http://host.docker.internal:8888

# LLM / Embedding 根据实际 provider 配置
export ECHO_LLM_API_KEY=...
export ECHO_EMBEDDING_API_KEY=...
```

启动：

```bash
docker compose up -d --build
```

Webhook 地址：`http://<docker-host>:9000/aim/webhook`。

首次收到某 AIM 用户的消息时，Echo 会自动在数据库创建 `sender_id → 默认租户 ID` 的映射。如需为特定用户分配不同租户，在配置完映射后可通过 `echo tenant set <sender_id> <tenant_id>` 命令调整。

## 前置依赖

- PostgreSQL 17+（需安装 pgvector 扩展）
- OpenAI API Key 或 Ollama 服务
- SeaweedFS（可选；启用 Bot 附件/原始文件对象存储时需要）
- AIM Gateway（可选；启用 AIM Bot webhook 服务时需要）

## 项目结构

```
echo/
├── cmd/echo/main.go           # CLI 入口
├── internal/
│   ├── analyzer/              # LLM 文档/查询分析
│   ├── blob/                  # SeaweedFS 原始附件对象存储
│   ├── bot/webhook/           # AIM Bot Webhook 与上传会话
│   ├── cli/                   # cobra 命令
│   ├── config/                # 配置加载（viper + .env）
│   ├── chunker/               # 文本切分（保留 Markdown 标题路径）
│   ├── domain/
│   │   ├── ingest/            # 文档摄入编排
│   │   ├── retrieval/         # RAG 混合检索
│   │   └── knowledge/         # 知识 CRUD
│   ├── embedding/             # 向量化（OpenAI/Ollama/火山方舟）
│   ├── llm/                   # LLM 调用（OpenAI/Ollama）
│   ├── parser/                # 文档解析 → Markdown
│   └── store/                 # pgvector 存储与迁移
├── .env.example
├── .env
└── go.mod

## License

MIT
