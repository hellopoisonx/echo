package parser

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"strings"
)

// DOCXParser Word 文档解析器（基于 ZIP + XML 解析）
type DOCXParser struct{}

func (p *DOCXParser) Parse(_ context.Context, filePath string) (string, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("打开 DOCX 失败: %w", err)
	}
	defer r.Close()

	// DOCX 是 ZIP 包，核心文本在 word/document.xml
	var content strings.Builder
	for _, f := range r.File {
		if f.Name == "word/document.xml" {
			data, err := readZipFile(f)
			if err != nil {
				return "", fmt.Errorf("读取 document.xml 失败: %w", err)
			}
			text := extractTextFromDocumentXML(string(data))
			content.WriteString(text)
			break
		}
	}

	if content.Len() == 0 {
		return "", fmt.Errorf("DOCX 无法提取文本")
	}

	return content.String(), nil
}

func (p *DOCXParser) SupportedExtensions() []string {
	return []string{".docx"}
}

// readZipFile 读取 ZIP 内的文件内容
func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// extractTextFromDocumentXML 从 DOCX 的 document.xml 中提取纯文本
// 简易解析：提取 <w:t> 标签内容，按 <w:p> 分段
func extractTextFromDocumentXML(xml string) string {
	var result strings.Builder
	paragraphs := strings.Split(xml, "<w:p ")

	for _, p := range paragraphs {
		var paraText strings.Builder
		// 提取所有 <w:t> 和 <w:t xml:space="preserve"> 标签
		runs := strings.Split(p, "<w:r ")
		for _, r := range runs {
			text := extractTagContent(r, "w:t")
			if text != "" {
				paraText.WriteString(text)
			}
		}

		line := paraText.String()
		if line != "" {
			if result.Len() > 0 {
				result.WriteString("\n\n")
			}
			result.WriteString(line)
		}
	}

	return result.String()
}

// extractTagContent 提取 XML 标签内的文本内容
func extractTagContent(xml, tag string) string {
	// 处理 <w:t>content</w:t> 和 <w:t xml:space="preserve">content</w:t>
	startTag1 := "<" + tag + ">"
	startTag2 := "<" + tag + " "
	endTag := "</" + tag + ">"

	// 尝试简单标签
	if idx := strings.Index(xml, startTag1); idx != -1 {
		content := xml[idx+len(startTag1):]
		if end := strings.Index(content, endTag); end != -1 {
			return content[:end]
		}
	}

	// 尝试带属性的标签
	if idx := strings.Index(xml, startTag2); idx != -1 {
		rest := xml[idx:]
		// 找到闭合 >
		closeIdx := strings.Index(rest, ">")
		if closeIdx != -1 {
			content := rest[closeIdx+1:]
			if end := strings.Index(content, endTag); end != -1 {
				return content[:end]
			}
		}
	}

	return ""
}
