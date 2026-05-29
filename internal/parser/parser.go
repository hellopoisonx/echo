package parser

import (
	"archive/zip"
	"context"
	"fmt"
	"net/http"
	"os"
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

// Parse 根据文件扩展名选择解析器并解析；扩展名未知时通过文件魔数检测类型作为 fallback
func (r *Registry) Parse(ctx context.Context, filePath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	p, ok := r.parsers[ext]
	if !ok {
		// 扩展名未知时，尝试通过文件内容魔数检测类型
		if detected := detectExtByContent(filePath); detected != "" {
			if p, ok = r.parsers[detected]; ok {
				return p.Parse(ctx, filePath)
			}
		}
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
	case ".yaml", ".yml":
		return "yaml"
	case ".json":
		return "json"
	case ".toml":
		return "toml"
	case ".ini", ".cfg", ".conf":
		return "ini"
	case ".env":
		return "env"
	case ".csv":
		return "csv"
	default:
		return strings.TrimPrefix(ext, ".")
	}
}

// detectExtByContent 通过读取文件头部魔数检测文件类型，返回匹配的扩展名（含点号）。
// 用于处理无扩展名或扩展名未知的文件。
func detectExtByContent(filePath string) string {
	f, err := os.Open(filePath)
	if err != nil {
		return ""
	}
	defer f.Close()

	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	if n == 0 {
		return ""
	}
	buf = buf[:n]

	mimeType := http.DetectContentType(buf)
	switch {
	case mimeType == "application/pdf":
		return ".pdf"
	case mimeType == "application/zip":
		// ZIP 可能是 DOCX、XLSX 等 Office 格式，检查内部文件结构
		if ext := detectOfficeExt(filePath); ext != "" {
			return ext
		}
		return ""
	case mimeType == "application/json":
		return ".json"
	case strings.HasPrefix(mimeType, "text/"):
		// 文本类型统一交给 MarkdownParser（.txt）处理
		return ".txt"
	default:
		// application/octet-stream 等未知类型：若内容无 NULL 字节则当作文本处理
		if isTextContent(buf) {
			return ".txt"
		}
		return ""
	}
}

// detectOfficeExt 检测 ZIP 格式的 Office 文档类型（DOCX / XLSX）
func detectOfficeExt(filePath string) string {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return ""
	}
	defer r.Close()

	for _, f := range r.File {
		switch f.Name {
		case "word/document.xml":
			return ".docx"
		case "xl/workbook.xml":
			return ".xlsx"
		}
	}
	return ""
}

// isTextContent 检查字节内容是否为文本（无 NULL 字节，排除二进制文件）
func isTextContent(data []byte) bool {
	for _, b := range data {
		if b == 0 {
			return false
		}
	}
	return true
}
