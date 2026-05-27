package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hellopoisonx/echo/internal/blob"
	"github.com/hellopoisonx/echo/internal/config"
	"github.com/hellopoisonx/echo/internal/embedding"
	"github.com/hellopoisonx/echo/internal/llm"
	"github.com/hellopoisonx/echo/internal/store"
)

// App 全局应用上下文，在各命令间共享
type App struct {
	Config    *config.Config
	Store     store.Store
	BlobStore blob.Store
	Embedding embedding.Client
	LLM       llm.Client
}

var (
	app     *App
)

// InitApp 使用配置初始化 Echo 应用上下文，供 CLI 与 serve 命令共用。
func InitApp(cfg *config.Config) (*App, error) {
	return InitAppWithContext(context.Background(), cfg)
}

// InitAppWithContext 使用配置初始化 Echo 应用上下文。
func InitAppWithContext(ctx context.Context, cfg *config.Config) (*App, error) {
	// 初始化存储
	s, err := store.NewPgVectorStore(cfg.Database, cfg.Embedding.Dimension)
	if err != nil {
		return nil, fmt.Errorf("初始化存储失败: %w", err)
	}

	// 运行数据库迁移
	if err := s.Init(ctx); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("初始化数据库失败: %w", err)
	}

	// 初始化向量化客户端
	var emb embedding.Client
	switch cfg.Embedding.Provider {
	case "openai", "ollama":
		emb = embedding.NewOpenAIClient(cfg.Embedding)
	case "volcark", "ark":
		emb = embedding.NewVolcArkClient(cfg.Embedding)
	default:
		_ = s.Close()
		return nil, fmt.Errorf("不支持的 embedding provider: %s", cfg.Embedding.Provider)
	}

	// 初始化 LLM 客户端
	var llmClient llm.Client
	switch cfg.LLM.Provider {
	case "openai", "ollama":
		llmClient = llm.NewOpenAIClient(cfg.LLM)
	default:
		_ = s.Close()
		return nil, fmt.Errorf("不支持的 llm provider: %s", cfg.LLM.Provider)
	}

	// 初始化附件对象存储。启用后，原始上传文件写入 SeaweedFS，PG 只保存对象引用。
	var blobStore blob.Store
	if cfg.Storage.Enabled {
		switch cfg.Storage.Provider {
		case "seaweedfs":
			blobStore, err = blob.NewSeaweedFSStore(cfg.Storage.SeaweedFS)
			if err != nil {
				_ = s.Close()
				return nil, fmt.Errorf("初始化 SeaweedFS 附件存储失败: %w", err)
			}
		default:
			_ = s.Close()
			return nil, fmt.Errorf("不支持的 storage provider: %s", cfg.Storage.Provider)
		}
	}

	return &App{
		Config:    cfg,
		Store:     s,
		BlobStore: blobStore,
		Embedding: emb,
		LLM:       llmClient,
	}, nil
}

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "echo",
		Short:         "Echo - 个人知识问答平台",
		Long:          "Echo 将知识信息向量化存储，借助 RAG 实现对个人知识的回顾与总结。",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if !requiresAppInit(cmd) {
				return nil
			}

			// 加载配置（从环境变量 ECHO_*）
			cfg, err := config.Load("")
			if err != nil {
				return fmt.Errorf("加载配置失败: %w", err)
			}

			app, err = InitAppWithContext(cmd.Context(), cfg)
			return err
		},
	}

	// 注册子命令
	root.AddCommand(
		newIngestCmd(),
		newAskCmd(),
		newKnowledgeCmd(),
		newServeCmd(),
	)

	return root
}

func requiresAppInit(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "help", "completion", "__complete", "__completeNoDesc":
			return false
		}
	}

	return true
}
