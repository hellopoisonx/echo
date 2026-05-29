package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/hellopoisonx/echo/internal/domain/retrieval"
)

func newAskCmd() *cobra.Command {
	var topK int
	var tagsStr string

	cmd := &cobra.Command{
		Use:   "ask <question>",
		Short: "RAG 知识问答",
		Long:  "基于个人知识库做向量 + 全文 + tag 混合检索，由 LLM 生成回答。",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			question := args[0]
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

			// 创建检索服务
			svc := retrieval.NewService(app.Store, app.Embedding, app.LLM)

			cmd.Println("🔍 正在检索知识...")

			result, err := svc.Ask(cmd.Context(), question, tenantID, topK, tags)
			if err != nil {
				return err
			}

			// 输出回答
			cmd.Println()
			cmd.Printf("💡 %s\n", result.Answer)

			// 输出引用来源
			if len(result.Sources) > 0 {
				cmd.Println()
				cmd.Println("📖 引用来源：")
				for i, src := range result.Sources {
					preview := src.Content
					if len(preview) > 80 {
						preview = preview[:80] + "..."
					}
					cmd.Printf("  [%d] %s — %s\n", i+1, src.DocumentTitle, preview)
				}
			}

			return nil
		},
	}

	cmd.Flags().IntVarP(&topK, "top-k", "k", 5, "检索知识块数量")
	cmd.Flags().StringVarP(&tagsStr, "tags", "g", "", "检索标签加权，逗号分隔（如：Go,架构设计）")

	return cmd
}
