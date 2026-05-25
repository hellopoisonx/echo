package parser

import (
	"context"
	"fmt"
	"strings"

	"github.com/extrame/xlsx"
)

// XLSXParser Excel 文档解析器
type XLSXParser struct{}

func (p *XLSXParser) Parse(_ context.Context, filePath string) (string, error) {
	xlFile, err := xlsx.OpenFile(filePath)
	if err != nil {
		return "", fmt.Errorf("打开 XLSX 失败: %w", err)
	}

	var buf strings.Builder

	for _, sheet := range xlFile.Sheets {
		if buf.Len() > 0 {
			buf.WriteString("\n\n")
		}

		// 工作表名作为标题
		buf.WriteString(fmt.Sprintf("## %s\n\n", sheet.Name))

		if len(sheet.Rows) == 0 {
			continue
		}

		// 构建 Markdown 表格
		// 第一行作为表头
		header := sheet.Rows[0]
		maxCols := len(header.Cells)

		// 表头行
		buf.WriteString("| ")
		for i := 0; i < maxCols; i++ {
			if i > 0 {
				buf.WriteString(" | ")
			}
			buf.WriteString(getCellText(header, i))
		}
		buf.WriteString(" |\n")

		// 分隔行
		buf.WriteString("| ")
		for i := 0; i < maxCols; i++ {
			if i > 0 {
				buf.WriteString(" | ")
			}
			buf.WriteString("---")
		}
		buf.WriteString(" |\n")

		// 数据行
		for rowIdx := 1; rowIdx < len(sheet.Rows); rowIdx++ {
			row := sheet.Rows[rowIdx]
			buf.WriteString("| ")
			for i := 0; i < maxCols; i++ {
				if i > 0 {
					buf.WriteString(" | ")
				}
				buf.WriteString(getCellText(row, i))
			}
			buf.WriteString(" |\n")
		}
	}

	if buf.Len() == 0 {
		return "", fmt.Errorf("XLSX 无法提取文本")
	}

	return buf.String(), nil
}

func (p *XLSXParser) SupportedExtensions() []string {
	return []string{".xlsx"}
}

// getCellText 安全获取单元格文本
func getCellText(row *xlsx.Row, colIdx int) string {
	if colIdx >= len(row.Cells) {
		return ""
	}
	return row.Cells[colIdx].FormattedValue()
}
