package parser

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// Parser 文档解析接口，将文件转为统一的 Markdown 文本
type Parser interface {
	// Parse 解析文件，返回 Markdown 格式文本
	Parse(ctx context.Context, filePath string) (string, error)
	// SupportedExtensions 返回支持的文件扩展名
	SupportedExtensions() []string
}

// Registry 解析器注册表
type Registry struct {
	parsers map[string]Parser // ext -> parser
}

// NewRegistry 创建解析器注册表
func NewRegistry() *Registry {
	r := &Registry{
		parsers: make(map[string]Parser),
	}
	return r
}

// Register 注册解析器
func (r *Registry) Register(p Parser) {
	for _, ext := range p.SupportedExtensions() {
		r.parsers[strings.ToLower(ext)] = p
	}
}

// Parse 根据文件扩展名选择解析器并解析
func (r *Registry) Parse(ctx context.Context, filePath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	p, ok := r.parsers[ext]
	if !ok {
		return "", fmt.Errorf("不支持的文件格式: %s", ext)
	}
	return p.Parse(ctx, filePath)
}

// SupportedExtensions 返回所有已注册的扩展名
func (r *Registry) SupportedExtensions() []string {
	exts := make([]string, 0, len(r.parsers))
	for ext := range r.parsers {
		exts = append(exts, ext)
	}
	return exts
}

// SourceType 根据扩展名返回源类型标识
func SourceType(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".pdf":
		return "pdf"
	case ".doc", ".docx":
		return "docx"
	case ".xls", ".xlsx":
		return "xlsx"
	case ".md", ".markdown":
		return "md"
	case ".txt":
		return "txt"
	default:
		return strings.TrimPrefix(ext, ".")
	}
}
