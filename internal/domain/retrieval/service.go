package retrieval

import (
	"context"
	"fmt"
	"strings"

	"github.com/hellopoisonx/echo/internal/analyzer"
	"github.com/hellopoisonx/echo/internal/embedding"
	"github.com/hellopoisonx/echo/internal/llm"
	"github.com/hellopoisonx/echo/internal/store"
)

// Service RAG 检索服务
type Service struct {
	store store.Store
	emb   embedding.Client
	llm   llm.Client
}

// NewService 创建检索服务
func NewService(s store.Store, e embedding.Client, l llm.Client) *Service {
	return &Service{store: s, emb: e, llm: l}
}

// AskResult 问答结果
type AskResult struct {
	Answer  string               `json:"answer"`
	Sources []*store.ChunkResult `json:"sources"`
}

// Ask 执行 RAG 问答：LLM 分析问题 → 向量化改写查询 → 混合检索 → LLM 生成回答
func (s *Service) Ask(ctx context.Context, question string, tenantID int64, topK int, tags []string) (*AskResult, error) {
	if topK <= 0 {
		topK = 5
	}

	analysis, err := analyzer.AnalyzeQuery(ctx, s.llm, question)
	if err != nil {
		return nil, fmt.Errorf("分析问题失败: %w", err)
	}
	queryText := analysis.RewrittenQuery
	if queryText == "" {
		queryText = question
	}
	searchTags := analyzer.NormalizeTags(append(tags, analysis.Tags...))

	// 1. 向量化改写后的查询
	vectors, err := s.emb.Embed(ctx, []string{queryText})
	if err != nil {
		return nil, fmt.Errorf("向量化问题失败: %w", err)
	}
	if len(vectors) == 0 {
		return nil, fmt.Errorf("向量化结果为空")
	}

	// 2. tags + 全文 + 向量混合检索
	results, err := s.store.HybridSearch(ctx, queryText, vectors[0], topK, tenantID, searchTags)
	if err != nil {
		return nil, fmt.Errorf("检索知识块失败: %w", err)
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("未找到相关知识")
	}

	// 3. 构建上下文
	contextText := buildContext(results)

	// 4. 调用 LLM
	messages := []llm.Message{
		{
			Role: "system",
			Content: `你是一个知识助手。根据以下参考资料回答用户的问题。
如果参考资料中没有相关内容，请明确说明你不知道，不要编造信息。
回答时请引用来源，使用 [1]、[2] 等标注。`,
		},
		{
			Role:    "user",
			Content: fmt.Sprintf("参考资料：\n%s\n\n用户问题：%s\n检索改写：%s\n检索标签：%s", contextText, question, queryText, strings.Join(searchTags, ", ")),
		},
	}

	answer, err := s.llm.Chat(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("LLM 生成回答失败: %w", err)
	}

	return &AskResult{
		Answer:  answer,
		Sources: results,
	}, nil
}

// buildContext 将检索结果组装为上下文文本
func buildContext(results []*store.ChunkResult) string {
	var buf strings.Builder
	for i, r := range results {
		if i > 0 {
			buf.WriteString("\n\n")
		}
		buf.WriteString(fmt.Sprintf("[%d] (来源：%s，分数：%.4f)\n%s", i+1, r.DocumentTitle, r.Score, r.Content))
	}
	return buf.String()
}
