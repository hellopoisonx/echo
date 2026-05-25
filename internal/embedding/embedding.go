package embedding

import "context"

// Client 定义向量化接口
type Client interface {
	// Embed 将文本列表转为向量
	Embed(ctx context.Context, texts []string) ([][]float64, error)
	// Dimension 返回向量维度
	Dimension() int
}
