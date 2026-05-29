package cli

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/spf13/cobra"

	botsdk "github.com/hellopoisonx/aim/bot_sdk"

	botwebhook "github.com/hellopoisonx/echo/internal/bot/webhook"
	"github.com/hellopoisonx/echo/internal/config"
)

func newServeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "启动 AIM Bot webhook 服务",
		RunE: func(cmd *cobra.Command, args []string) error {
			// 创建 JSON 结构化日志记录器（生产环境友好）
			logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
				Level: slog.LevelInfo,
			}))

			logger.Info("启动 Echo Bot 服务",
				"api_base_url", app.Config.Bot.APIBaseURL,
				"webhook_path", app.Config.Bot.Webhook.Path,
				"rag_top_k", app.Config.Bot.RAG.TopK,
				"storage_enabled", app.Config.Storage.Enabled,
				"llm_provider", app.Config.LLM.Provider,
				"llm_model", app.Config.LLM.Model,
				"embedding_provider", app.Config.Embedding.Provider,
				"embedding_model", app.Config.Embedding.Model,
			)

			if !app.Config.Bot.Enabled {
				logger.Warn("bot.enabled=false，仍将启动 webhook 服务")
			}
			if app.Config.Bot.Token == "" {
				return fmt.Errorf("bot.token 不能为空")
			}
			if app.Config.Bot.Webhook.Secret == "" {
				return fmt.Errorf("bot.webhook.secret 不能为空")
			}

			// 使用 AIM Bot SDK 创建 REST 客户端
			botClient, err := botsdk.NewClient(
				app.Config.Bot.APIBaseURL,
				app.Config.Bot.Token,
				botsdk.WithTimeout(10*time.Second),
				botsdk.WithUserAgent("echo-bot/1.0"),
			)
			if err != nil {
				return fmt.Errorf("创建 AIM Bot SDK 客户端失败: %w", err)
			}

			// 初始化上传会话存储
			ttl := time.Duration(app.Config.Bot.Upload.SessionTTLMinutes) * time.Minute
			sessions := botwebhook.NewSessionStore(ttl)

			// 创建 Webhook 消息处理器
			handler := botwebhook.NewHandler(botwebhook.HandlerOptions{
				Config:    app.Config,
				Bot:       botClient,
				Store:     app.Store,
				BlobStore: app.BlobStore,
				Embedding: app.Embedding,
				LLM:       app.LLM,
				Sessions:  sessions,
				Logger:    logger,
			})

			// 使用 AIM Bot SDK 创建异步 Webhook 处理器（自带验签、去重、有界队列、worker pool）
			processor, err := botsdk.NewAsyncProcessor(
				app.Config.Bot.Webhook.Secret,
				handler,
				botsdk.WithProcessorWorkers(4),
				botsdk.WithProcessorQueueSize(1024),
				// 上传/导入会修改会话状态，避免非幂等业务处理被重复执行
				botsdk.WithProcessorMaxRetries(0),
				botsdk.WithProcessorFailureHandler(handler.HandleFailure),
			)
			if err != nil {
				return fmt.Errorf("创建 AIM webhook 异步处理器失败: %w", err)
			}

			// 构建 HTTP 路由
			mux := http.NewServeMux()
			mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			})
			mux.Handle(app.Config.Bot.Webhook.Path, processor)

			addr := app.Config.Bot.Webhook.ListenAddr
			if addr == "" {
				addr = ":9000"
			}
			srv := &http.Server{
				Addr:              addr,
				Handler:           mux,
				ReadHeaderTimeout: 10 * time.Second,
			}

			// 信号处理与优雅关闭
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()

			errCh := make(chan error, 1)
			go func() {
				logger.Info("webhook 服务开始监听", "addr", addr)
				errCh <- srv.ListenAndServe()
			}()

			// 向 AIM 服务器注册 webhook（非阻塞，失败只记日志）
			registerWebhook(botClient, processor, logger, app.Config)

			select {
			case <-ctx.Done():
				logger.Info("收到中断信号，开始优雅关闭...")
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()

				if err := srv.Shutdown(shutdownCtx); err != nil {
					return fmt.Errorf("关闭 HTTP 服务失败: %w", err)
				}
				if err := processor.Shutdown(shutdownCtx); err != nil {
					return fmt.Errorf("关闭 webhook 处理器失败: %w", err)
				}
				return nil

			case err := <-errCh:
				if err == http.ErrServerClosed {
					logger.Info("服务已关闭")
					return nil
				}
				return err
			}
		},
	}
	return cmd
}

// registerWebhook 向 AIM 服务器注册 webhook 回调地址。
// 仅在 bot.enabled=true 且 bot.webhook.url 已配置时执行。
// 使用 RotateSecret 自动轮换密钥，服务端只在本轮响应返回 plaintext_secret。
// 轮换后立即更新处理器和内存配置，同时持久化到 .env 文件。
func registerWebhook(client *botsdk.Client, processor *botsdk.AsyncProcessor, logger *slog.Logger, cfg *config.Config) {
	if !cfg.Bot.Enabled {
		logger.Warn("bot.enabled=false，跳过 webhook 注册")
		return
	}
	if cfg.Bot.Webhook.URL == "" {
		logger.Warn("bot.webhook.url 为空，跳过 webhook 注册")
		return
	}
	if cfg.Bot.Webhook.Secret == "" {
		logger.Warn("bot.webhook.secret 为空，跳过 webhook 注册")
		return
	}

	regCtx, regCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer regCancel()

	enabled := true
	resp, err := client.SetWebhook(regCtx, botsdk.SetWebhookRequest{
		URL:          cfg.Bot.Webhook.URL,
		Events:       []string{botsdk.EventMessageCreated},
		Enabled:      &enabled,
		RotateSecret: true,
	})
	if err != nil {
		// SDK 错误处理：检查是否为 APIError
		if apiErr, ok := botsdk.AsAPIError(err); ok {
			logger.Warn("注册 webhook 失败（AIM API 错误）",
				"http", apiErr.StatusCode,
				"code", apiErr.Code,
				"msg", apiErr.Message,
			)
		} else {
			logger.Warn("注册 webhook 失败", "error", err)
		}
		return
	}

	// RotateSecret=true 时，服务端在本次响应返回新 plaintext_secret，后续无法再次读取明文。
	// 立即更新处理器中的验签密钥，后续 webhook 请求无需重启即可通过验签。
	if resp.PlaintextSecret != "" {
		cfg.Bot.Webhook.Secret = resp.PlaintextSecret
		processor.UpdateSecret(resp.PlaintextSecret)

		if err := config.UpdateEnvValue(".env", "ECHO_BOT_WEBHOOK_SECRET", resp.PlaintextSecret); err != nil {
			logger.Warn("webhook 密钥已轮换，但保存 .env 失败，请手动设置 ECHO_BOT_WEBHOOK_SECRET",
				"error", err,
				"new_secret_prefix", resp.PlaintextSecret[:min(8, len(resp.PlaintextSecret))]+"...",
			)
		} else {
			logger.Info("webhook 密钥已轮换并保存到 .env 文件",
				"new_secret_prefix", resp.PlaintextSecret[:min(8, len(resp.PlaintextSecret))]+"...",
			)
		}
	}

	logger.Info("webhook 注册成功",
		"url", resp.Webhook.URL,
		"events", resp.Webhook.Events,
		"enabled", resp.Webhook.Enabled,
	)
}
