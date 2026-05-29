# AGENTS.md

## 项目

`Echo` — 个人知识问答平台 (RAG)。模块路径 `github.com/hellopoisonx/echo`，Go 1.26。

项目介绍与使用说明见 [README.md](./README.md)。

## 开发手册

AIM Bot OpenAPI Go SDK 文档：[`https://github.com/hellopoisonx/aim/raw/refs/heads/main/docs/bot-developer-guide.md` `https://raw.githubusercontent.com/hellopoisonx/aim/refs/heads/main/bot_sdk/README.md`]

## 关键文件与目录

| 路径 | 说明 |
|------|------|
| [cmd/echo/main.go](./cmd/echo/main.go) | CLI 入口 |
| [internal/cli/](./internal/cli/) | cobra 命令 |
| [internal/config/](./internal/config/) | viper 配置加载 |
| [internal/domain/](./internal/domain/) | 核心领域：ingest / retrieval / knowledge |
| [internal/embedding/](./internal/embedding/) | 向量化 (OpenAI / Ollama / 火山方舟) |
| [internal/llm/](./internal/llm/) | LLM 调用 |
| [internal/parser/](./internal/parser/) | 文档解析 → Markdown |
| [internal/chunker/](./internal/chunker/) | 文本切分 |
| [internal/store/](./internal/store/) | pgvector 存储 |
| [internal/bot/webhook/](./internal/bot/webhook/) | AIM Bot Webhook 处理器（基于 SDK AsyncProcessor） |
| [go.mod](./go.mod) | 依赖声明 |
| [.env.example](./.env.example) | 环境变量模板 |
| [docker-compose.yaml](./docker-compose.yaml) | Docker Compose 部署 |

## 技术栈

- **CLI**: cobra + viper
- **数据库**: PostgreSQL + pgvector (pgx/v5)
- **LLM**: OpenAI Go SDK (sashabaranov/go-openai)
- **AIM Bot SDK**: `github.com/hellopoisonx/aim/bot_sdk`（REST Client + AsyncProcessor + 验签）
- **存储**: SeaweedFS (可选，Bot 附件上传)

## 编码约定

- 自然语言以简体中文为主
- 代码注释使用简体中文
- 遵循 Go 标准项目布局 (`cmd/` + `internal/`)
- 配置通过 `ECHO_` 前缀环境变量注入
