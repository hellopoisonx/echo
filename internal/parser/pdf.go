package parser

import (
	"context"
	"fmt"
	"strings"

	"github.com/ledongthuc/pdf"
)

// PDFParser PDF 文档解析器
type PDFParser struct{}

func (p *PDFParser) Parse(_ context.Context, filePath string) (string, error) {
	f, r, err := pdf.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("打开 PDF 失败: %w", err)
	}
	defer f.Close()

	var buf strings.Builder
	pageCount := r.NumPage()

	for i := 1; i <= pageCount; i++ {
		page := r.Page(i)
		if page.V.IsNull() {
			continue
		}

		text, err := page.GetPlainText(nil)
		if err != nil {
			// 单页提取失败不中断，跳过继续
			continue
		}

		if buf.Len() > 0 {
			buf.WriteString("\n\n")
		}
		// 每页之间用分页符分隔，方便后续切片
		if pageCount > 1 {
			buf.WriteString(fmt.Sprintf("--- 第 %d 页 ---\n\n", i))
		}
		buf.WriteString(strings.TrimSpace(text))
	}

	content := buf.String()
	if content == "" {
		return "", fmt.Errorf("PDF 无法提取文本（可能是扫描件或图片 PDF）")
	}

	return content, nil
}

func (p *PDFParser) SupportedExtensions() []string {
	return []string{".pdf"}
}
