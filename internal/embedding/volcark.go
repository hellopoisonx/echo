package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/hellopoisonx/echo/internal/config"
)

const defaultVolcArkMultimodalEmbeddingEndpoint = "https://ark.cn-beijing.volces.com/api/v3/embeddings/multimodal"

// VolcArkClient 调用火山方舟多模态向量化接口。
type VolcArkClient struct {
	httpClient   *http.Client
	endpointURL  string
	apiKey       string
	model        string
	dimension    int
	instructions string
}

// NewVolcArkClient 创建火山方舟多模态向量化客户端。
func NewVolcArkClient(cfg config.EmbeddingConfig) *VolcArkClient {
	return &VolcArkClient{
		httpClient:   http.DefaultClient,
		endpointURL:  resolveVolcArkEndpoint(cfg),
		apiKey:       cfg.APIKey,
		model:        cfg.Model,
		dimension:    cfg.Dimension,
		instructions: cfg.Instructions,
	}
}

func (c *VolcArkClient) Embed(ctx context.Context, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	result := make([][]float64, 0, len(texts))
	for _, text := range texts {
		vector, err := c.embedOne(ctx, text)
		if err != nil {
			return nil, err
		}

		result = append(result, vector)
	}

	return result, nil
}

func (c *VolcArkClient) Dimension() int {
	return c.dimension
}

func (c *VolcArkClient) embedOne(ctx context.Context, text string) ([]float64, error) {
	body := volcArkEmbeddingRequest{
		Model:          c.model,
		EncodingFormat: "float",
		Input: []volcArkEmbeddingInput{
			{
				Type: "text",
				Text: text,
			},
		},
	}
	if c.dimension > 0 {
		body.Dimensions = c.dimension
	}
	if c.instructions != "" {
		body.Instructions = c.instructions
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化火山方舟 embedding 请求失败: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.endpointURL,
		bytes.NewReader(payload),
	)
	if err != nil {
		return nil, fmt.Errorf("创建火山方舟 embedding 请求失败: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用火山方舟 embedding API 失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取火山方舟 embedding 响应失败: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf(
			"调用火山方舟 embedding API 失败: HTTP %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(respBody)),
		)
	}

	var parsed volcArkEmbeddingResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("解析火山方舟 embedding 响应失败: %w", err)
	}

	vector := parsed.embedding()
	if len(vector) == 0 {
		return nil, fmt.Errorf("火山方舟 embedding 响应缺少 data.embedding")
	}

	return vector, nil
}

func resolveVolcArkEndpoint(cfg config.EmbeddingConfig) string {
	if cfg.EndpointURL != "" {
		return strings.TrimRight(cfg.EndpointURL, "/")
	}
	if cfg.BaseURL == "" {
		return defaultVolcArkMultimodalEmbeddingEndpoint
	}

	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	if strings.HasSuffix(baseURL, "/embeddings/multimodal") {
		return baseURL
	}

	return baseURL + "/embeddings/multimodal"
}

type volcArkEmbeddingRequest struct {
	Model          string                  `json:"model"`
	Instructions   string                  `json:"instructions,omitempty"`
	EncodingFormat string                  `json:"encoding_format"`
	Input          []volcArkEmbeddingInput `json:"input"`
	Dimensions     int                     `json:"dimensions,omitempty"`
}

type volcArkEmbeddingInput struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type volcArkEmbeddingResponse struct {
	Data volcArkEmbeddingData `json:"data"`
}

type volcArkEmbeddingData struct {
	Embedding []float64 `json:"embedding"`
}

func (r volcArkEmbeddingResponse) embedding() []float64 {
	return r.Data.Embedding
}
