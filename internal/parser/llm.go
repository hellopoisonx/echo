package parser

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/hellopoisonx/echo/internal/llm"
)

// LLMParser 通过 LLM 将非二进制文本文件（yaml/json/toml 等）转为结构化 Markdown
type LLMParser struct {
	client llm.Client
}

// NewLLMParser 创建 LLM 增强解析器
func NewLLMParser(client llm.Client) *LLMParser {
	return &LLMParser{client: client}
}

func (p *LLMParser) Parse(ctx context.Context, filePath string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("读取文件失败: %w", err)
	}

	raw := string(data)
	if strings.TrimSpace(raw) == "" {
		return "", fmt.Errorf("文件内容为空")
	}

	ext := strings.ToLower(extOnly(filePath))
	prompt := buildPrompt(ext, raw)

	result, err := p.client.Chat(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: prompt},
	})
	if err != nil {
		return "", fmt.Errorf("LLM 转换失败: %w", err)
	}

	result = cleanMarkdown(result)
	if strings.TrimSpace(result) == "" {
		return "", fmt.Errorf("LLM 返回内容为空")
	}

	return result, nil
}

func (p *LLMParser) SupportedExtensions() []string {
	return []string{".yaml", ".yml", ".json", ".toml", ".ini", ".cfg", ".conf", ".env", ".csv"}
}

// systemPrompt 定义 LLM 的角色和行为约束
const systemPrompt = "你是一个文档格式转换专家。你的任务是将各种非二进制文本文件内容转换为结构清晰的 Markdown 格式，以便后续进行语义检索和知识管理。\n" +
	"\n转换规则：\n" +
	"1. 保留原文的所有信息，不要遗漏任何内容\n" +
	"2. 使用合理的 Markdown 层级结构（标题、列表、表格、代码块等）组织内容\n" +
	"3. 对配置文件（YAML/JSON/TOML/INI），用标题表示顶层键，用代码块展示值，必要时用表格整理键值对\n" +
	"4. 对 CSV 数据，转换为 Markdown 表格\n" +
	"5. 在关键配置项后可添加简短的中文说明注释（以 <!-- --> 形式），帮助理解语义\n" +
	"6. 不要添加原文中没有的虚构内容\n" +
	"7. 输出纯 Markdown，不要用 ```markdown 包裹整体"

func buildPrompt(ext, content string) string {
	var fileType string
	switch ext {
	case ".yaml", ".yml":
		fileType = "YAML 配置文件"
	case ".json":
		fileType = "JSON 数据文件"
	case ".toml":
		fileType = "TOML 配置文件"
	case ".ini", ".cfg", ".conf":
		fileType = "INI 配置文件"
	case ".env":
		fileType = "环境变量文件"
	case ".csv":
		fileType = "CSV 数据文件"
	default:
		fileType = "文本文件"
	}

	return fmt.Sprintf(`请将以下 %s 内容转换为结构化的 Markdown 格式：

%s`, fileType, content)
}

// cleanMarkdown 清理 LLM 返回的 Markdown 文本
func cleanMarkdown(s string) string {
	s = strings.TrimSpace(s)

	// 去除 LLM 可能包裹的 ```markdown ... ```
	if strings.HasPrefix(s, "```markdown") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
	}
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
	}
	s = strings.TrimSuffix(s, "```")

	return strings.TrimSpace(s)
}

// extOnly 获取文件扩展名（含点号）
func extOnly(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '.' {
			return path[i:]
		}
		if path[i] == '/' || path[i] == '\\' {
			break
		}
	}
	return ""
}
