package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hellopoisonx/echo/internal/config"
	"github.com/hellopoisonx/echo/internal/embedding"
	"github.com/hellopoisonx/echo/internal/store"
)

// App 全局应用上下文，在各命令间共享
type App struct {
	Config       *config.Config
	Store        store.Store
	Embedding    embedding.Client
}

var (
	cfgPath string
	app     *App
)

// NewRootCmd 创建根命令
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "echo",
		Short: "Echo - 个人知识问答平台",
		Long:  "Echo 将知识信息向量化存储，借助 RAG 实现对个人知识的回顾与总结。",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// 加载配置
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return fmt.Errorf("加载配置失败: %w", err)
			}

			// 初始化存储
			s, err := store.NewPgVectorStore(cfg.Database, cfg.Embedding.Dimension)
			if err != nil {
				return fmt.Errorf("初始化存储失败: %w", err)
			}

			// 运行数据库迁移
			if err := s.Init(cmd.Context()); err != nil {
				return fmt.Errorf("初始化数据库失败: %w", err)
			}

			// 初始化向量化客户端
			var emb embedding.Client
			switch cfg.Embedding.Provider {
			case "openai", "ollama":
				emb = embedding.NewOpenAIClient(cfg.Embedding)
			default:
				return fmt.Errorf("不支持的 embedding provider: %s", cfg.Embedding.Provider)
			}

			app = &App{
				Config:    cfg,
				Store:     s,
				Embedding: emb,
			}
			return nil
		},
	}

	root.PersistentFlags().StringVarP(&cfgPath, "config", "c", "", "配置文件路径")

	// 注册子命令
	root.AddCommand(
		newIngestCmd(),
		newAskCmd(),
		newKnowledgeCmd(),
	)

	return root
}
