package analyzer

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hellopoisonx/echo/internal/llm"
)

const maxTagCount = 16

// DocumentAnalysis 是 LLM 对上传文档与用户描述的结构化分析结果。
type DocumentAnalysis struct {
	Title              string   `json:"title"`
	Summary            string   `json:"summary"`
	Tags               []string `json:"tags"`
	NormalizedTags     []string `json:"normalized_tags"`
	DocumentType       string   `json:"document_type"`
	Language           string   `json:"language"`
	StructuredMarkdown string   `json:"structured_markdown"`
}

// QueryAnalysis 是 LLM 对用户自然语言问题的检索分析结果。
type QueryAnalysis struct {
	Intent         string   `json:"intent"`
	RewrittenQuery string   `json:"rewritten_query"`
	Tags           []string `json:"tags"`
}

// AnalyzeDocument 将已解析出的 Markdown 与用户描述转换为结构化 Markdown、摘要和标签。
func AnalyzeDocument(ctx context.Context, client llm.Client, contentMD, description, fallbackTitle string) (*DocumentAnalysis, error) {
	if client == nil {
		return nil, fmt.Errorf("LLM 客户端为空")
	}

	prompt := fmt.Sprintf(`请分析下面的用户上传文件，并严格输出 JSON 对象，不要输出 Markdown 代码围栏或额外说明。

要求：
1. title：简洁中文标题；如果无法判断，使用默认标题。
2. summary：100-300 字中文摘要。
3. tags：3-10 个中文检索标签，尽量使用稳定概念，避免同义词重复。
4. normalized_tags：3-10 个规范标签，使用小写英文/拼音和点号分层，例如 contract.payment、project.requirement；无法规范化时可为空数组。
5. document_type：文档类型，例如 contract、note、report、config、spreadsheet、unknown。
6. language：BCP-47 语言代码，例如 zh-CN、en。
7. structured_markdown：结构清晰的 Markdown，保留原文所有事实信息，可重排标题/表格/列表，但不要编造。

JSON schema：
{
  "title": "...",
  "summary": "...",
  "tags": ["..."],
  "normalized_tags": ["..."],
  "document_type": "...",
  "language": "...",
  "structured_markdown": "..."
}

默认标题：%s
用户描述：%s

文档 Markdown：
%s`, fallbackTitle, description, contentMD)

	resp, err := client.Chat(ctx, []llm.Message{
		{Role: "system", Content: "你是知识库文档分析器。你只输出可解析 JSON，不要输出任何额外解释。"},
		{Role: "user", Content: prompt},
	})
	if err != nil {
		return nil, fmt.Errorf("LLM 分析文档失败: %w", err)
	}

	var analysis DocumentAnalysis
	if err := decodeJSONObject(resp, &analysis); err != nil {
		return nil, fmt.Errorf("解析文档分析 JSON 失败: %w", err)
	}

	analysis.Title = strings.TrimSpace(analysis.Title)
	analysis.Summary = strings.TrimSpace(analysis.Summary)
	analysis.DocumentType = strings.TrimSpace(analysis.DocumentType)
	analysis.Language = strings.TrimSpace(analysis.Language)
	analysis.StructuredMarkdown = strings.TrimSpace(analysis.StructuredMarkdown)
	analysis.Tags = NormalizeTags(analysis.Tags)
	analysis.NormalizedTags = NormalizeTags(analysis.NormalizedTags)

	if analysis.Title == "" {
		analysis.Title = fallbackTitle
	}
	if analysis.StructuredMarkdown == "" {
		analysis.StructuredMarkdown = contentMD
	}
	if analysis.DocumentType == "" {
		analysis.DocumentType = "unknown"
	}
	if analysis.Language == "" {
		analysis.Language = "unknown"
	}

	return &analysis, nil
}

// AnalyzeQuery 将用户问题改写为更适合向量检索的查询，并抽取检索标签。
func AnalyzeQuery(ctx context.Context, client llm.Client, question string) (*QueryAnalysis, error) {
	if client == nil {
		return fallbackQueryAnalysis(question), nil
	}

	prompt := fmt.Sprintf(`请分析下面的用户问题，并严格输出 JSON 对象，不要输出 Markdown 代码围栏或额外说明。

要求：
1. intent：问题意图，简短英文 snake_case。
2. rewritten_query：改写为适合知识库检索的中文查询，保留关键实体、主题、约束。
3. tags：0-8 个可能用于缩小检索范围的标签。标签要稳定、简短，不确定时少给或返回空数组。

JSON schema：
{
  "intent": "search_document_content",
  "rewritten_query": "...",
  "tags": ["..."]
}

用户问题：%s`, question)

	resp, err := client.Chat(ctx, []llm.Message{
		{Role: "system", Content: "你是知识库检索查询分析器。你只输出可解析 JSON，不要输出任何额外解释。"},
		{Role: "user", Content: prompt},
	})
	if err != nil {
		return fallbackQueryAnalysis(question), nil
	}

	var analysis QueryAnalysis
	if err := decodeJSONObject(resp, &analysis); err != nil {
		return fallbackQueryAnalysis(question), nil
	}

	analysis.Intent = strings.TrimSpace(analysis.Intent)
	analysis.RewrittenQuery = strings.TrimSpace(analysis.RewrittenQuery)
	analysis.Tags = NormalizeTags(analysis.Tags)
	if analysis.RewrittenQuery == "" {
		analysis.RewrittenQuery = question
	}
	if analysis.Intent == "" {
		analysis.Intent = "search_document_content"
	}

	return &analysis, nil
}

// NormalizeTags 清理、去重并限制标签数量。
func NormalizeTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, tag)
		if len(out) >= maxTagCount {
			break
		}
	}
	return out
}

func fallbackQueryAnalysis(question string) *QueryAnalysis {
	return &QueryAnalysis{
		Intent:         "search_document_content",
		RewrittenQuery: strings.TrimSpace(question),
		Tags:           nil,
	}
}

func decodeJSONObject(s string, v any) error {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)

	if err := json.Unmarshal([]byte(s), v); err == nil {
		return nil
	}

	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start < 0 || end <= start {
		return fmt.Errorf("未找到 JSON 对象")
	}
	if err := json.Unmarshal([]byte(s[start:end+1]), v); err != nil {
		return err
	}
	return nil
}
