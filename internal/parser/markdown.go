package parser

import (
	"context"
	"os"
)

// MarkdownParser Markdown / 纯文本直通解析器
type MarkdownParser struct{}

func (p *MarkdownParser) Parse(_ context.Context, filePath string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (p *MarkdownParser) SupportedExtensions() []string {
	return []string{".md", ".markdown", ".txt"}
}
