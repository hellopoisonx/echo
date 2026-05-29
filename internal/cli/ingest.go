package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/hellopoisonx/echo/internal/domain/ingest"
	"github.com/hellopoisonx/echo/internal/parser"
)

func newIngestCmd() *cobra.Command {
	var title string
	var tagsStr string
	var description string
	var analyze bool

	cmd := &cobra.Command{
		Use:   "ingest <file>",
		Short: "导入知识文档",
		Long:  "将文档解析、切片、向量化后存入知识库。\\n支持格式：pdf, docx, xlsx, md, txt, yaml/yml, json, toml, ini/cfg/conf, env, csv",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			filePath := args[0]
			tenantID := app.Config.Tenant.ID

			// 解析 tags
			var tags []string
			if tagsStr != "" {
				for _, t := range strings.Split(tagsStr, ",") {
					t = strings.TrimSpace(t)
					if t != "" {
						tags = append(tags, t)
					}
				}
			}

			// 构建解析器注册表
			registry := parser.NewRegistry()
			registry.Register(&parser.MarkdownParser{})
			registry.Register(&parser.PDFParser{})
			registry.Register(&parser.DOCXParser{})
			registry.Register(&parser.XLSXParser{})
			registry.Register(parser.NewLLMParser(app.LLM))

			// 创建摄入服务
			svc := ingest.NewService(
				app.Store,
				app.BlobStore,
				app.Embedding,
				app.LLM,
				registry,
				app.Config.Chunk.Size,
				app.Config.Chunk.Overlap,
			)

			cmd.Println("📄 正在导入文档...")

			result, err := svc.Ingest(cmd.Context(), filePath, tenantID, title, description, tags, analyze)
			if err != nil {
				return err
			}

			if result.Skipped {
				cmd.Printf("⏭ 文档已存在（ID: %d），跳过导入\n", result.ExistingID)
				return nil
			}

			cmd.Printf("✅ 导入成功！文档 ID: %d，知识块数: %d\n", result.DocumentID, result.ChunkCount)
			return nil
		},
	}

	cmd.Flags().StringVarP(&title, "title", "t", "", "文档标题（默认：文件名）")
	cmd.Flags().StringVarP(&tagsStr, "tags", "g", "", "文档标签，逗号分隔（如：Go,架构设计,笔记）")
	cmd.Flags().StringVarP(&description, "description", "d", "", "用户对文档的自然语言描述，用于 LLM 分析标签和摘要")
	cmd.Flags().BoolVar(&analyze, "analyze", true, "启用 LLM 文档分析，生成 tags、摘要和结构化 Markdown")

	return cmd
}
