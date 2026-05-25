package embedding

import (
	"context"
	"fmt"

	openai "github.com/sashabaranov/go-openai"

	"github.com/hellopoisonx/echo/internal/config"
)

// OpenAIClient 基于 OpenAI 兼容 API 的向量化实现
// 支持 OpenAI、Ollama 等任何 OpenAI 兼容接口
type OpenAIClient struct {
	client    *openai.Client
	model     string
	dimension int
}

// NewOpenAIClient 创建 OpenAI 兼容的向量化客户端
func NewOpenAIClient(cfg config.EmbeddingConfig) *OpenAIClient {
	clientCfg := openai.DefaultConfig(cfg.APIKey)

	// 自定义 BaseURL（Ollama 等兼容接口）
	if cfg.BaseURL != "" {
		clientCfg.BaseURL = cfg.BaseURL
	}

	return &OpenAIClient{
		client:    openai.NewClientWithConfig(clientCfg),
		model:     cfg.Model,
		dimension: cfg.Dimension,
	}
}

func (c *OpenAIClient) Embed(ctx context.Context, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	resp, err := c.client.CreateEmbeddings(ctx, openai.EmbeddingRequest{
		Input: texts,
		Model: openai.EmbeddingModel(c.model),
	})
	if err != nil {
		return nil, fmt.Errorf("调用 embedding API 失败: %w", err)
	}

	result := make([][]float64, len(resp.Data))
	for i, d := range resp.Data {
		result[i] = make([]float64, len(d.Embedding))
		for j, v := range d.Embedding {
			result[i][j] = float64(v)
		}
	}

	return result, nil
}

func (c *OpenAIClient) Dimension() int {
	return c.dimension
}
