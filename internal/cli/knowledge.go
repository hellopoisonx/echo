package cli

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hellopoisonx/echo/internal/domain/knowledge"
)

func newKnowledgeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "knowledge",
		Short: "知识库管理",
	}

	cmd.AddCommand(
		newKnowledgeListCmd(),
		newKnowledgeShowCmd(),
		newKnowledgeDeleteCmd(),
	)

	return cmd
}

func newKnowledgeListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "列出所有知识文档",
		RunE: func(cmd *cobra.Command, args []string) error {
			tenantID := app.Config.Tenant.ID
			svc := knowledge.NewService(app.Store, app.BlobStore)

			docs, err := svc.List(cmd.Context(), tenantID)
			if err != nil {
				return err
			}

			if len(docs) == 0 {
				cmd.Println("📭 知识库为空，使用 echo ingest <file> 导入文档")
				return nil
			}

			cmd.Printf("📚 共 %d 篇文档：\n\n", len(docs))
			cmd.Println("  ID    | 类型       | 知识块 | 标签               | 标题")
			cmd.Println("  ------|------------|--------|--------------------|------")
			for _, d := range docs {
				tagStr := strings.Join(d.Tags, ",")
				if tagStr == "" {
					tagStr = "-"
				}
				cmd.Printf("  %-5d | %-10s | %-6d | %-18s | %s\n", d.ID, d.DocumentType, d.ChunkCount, tagStr, d.Title)
			}

			return nil
		},
	}
}

func newKnowledgeShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>",
		Short: "查看文档详情",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return fmt.Errorf("无效的文档 ID: %s", args[0])
			}

			tenantID := app.Config.Tenant.ID
			svc := knowledge.NewService(app.Store, app.BlobStore)

			doc, err := svc.Get(cmd.Context(), id, tenantID)
			if err != nil {
				return err
			}

			cmd.Printf("📝 文档详情：\n")
			cmd.Printf("  ID:       %d\n", doc.ID)
			cmd.Printf("  标题:     %s\n", doc.Title)
			cmd.Printf("  类型:     %s\n", doc.SourceType)
			cmd.Printf("  文档类型: %s\n", doc.DocumentType)
			cmd.Printf("  语言:     %s\n", doc.Language)
			cmd.Printf("  来源:     %s\n", doc.SourcePath)
			cmd.Printf("  知识块:   %d\n", doc.ChunkCount)
			cmd.Printf("  校验和:   %s\n", doc.Checksum)
			tagStr := strings.Join(doc.Tags, ", ")
			if tagStr == "" {
				tagStr = "(无)"
			}
			cmd.Printf("  标签:     %s\n", tagStr)
			if doc.Description != "" {
				cmd.Printf("  描述:     %s\n", doc.Description)
			}
			if doc.Summary != "" {
				cmd.Printf("  摘要:     %s\n", doc.Summary)
			}
			if doc.AttachmentPath != "" {
				cmd.Printf("  附件对象: %s\n", doc.AttachmentPath)
				if doc.AttachmentURL != "" {
					cmd.Printf("  附件 URL: %s\n", doc.AttachmentURL)
				}
				if doc.AttachmentContentType != "" {
					cmd.Printf("  附件类型: %s\n", doc.AttachmentContentType)
				}
				if doc.AttachmentSizeBytes > 0 {
					cmd.Printf("  附件大小: %d bytes\n", doc.AttachmentSizeBytes)
				}
			}
			cmd.Printf("  创建时间: %s\n", doc.CreatedAt.Format("2006-01-02 15:04:05"))
			cmd.Printf("  更新时间: %s\n", doc.UpdatedAt.Format("2006-01-02 15:04:05"))

			return nil
		},
	}
}

func newKnowledgeDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id>",
		Short: "删除知识文档（级联删除知识块）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return fmt.Errorf("无效的文档 ID: %s", args[0])
			}

			tenantID := app.Config.Tenant.ID
			svc := knowledge.NewService(app.Store, app.BlobStore)

			if err := svc.Delete(cmd.Context(), id, tenantID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					cmd.Printf("❌ 文档 %d 不存在\n", id)
					return nil
				}
				return err
			}

			cmd.Printf("🗑 已删除文档 %d 及其知识块\n", id)
			return nil
		},
	}
}
