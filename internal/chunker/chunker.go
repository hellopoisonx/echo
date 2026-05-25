package chunker

import (
	"strings"
	"unicode/utf8"
)

// Chunk 表示一个文本块
type Chunk struct {
	Index   int    `json:"index"`
	Content string `json:"content"`
}

// Chunker 文本切分器
type Chunker struct {
	size    int // 块大小（字符数）
	overlap int // 重叠字符数
}

// New 创建切分器
func New(size, overlap int) *Chunker {
	if size <= 0 {
		size = 2000
	}
	if overlap < 0 || overlap >= size {
		overlap = size / 10
	}
	return &Chunker{size: size, overlap: overlap}
}

// Chunk 将文本切分为多个块
// 优先在段落/句子边界切分，避免截断语义
func (c *Chunker) Chunk(text string) []*Chunk {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	// 如果文本小于块大小，直接返回
	if utf8.RuneCountInString(text) <= c.size {
		return []*Chunk{{Index: 0, Content: text}}
	}

	var chunks []*Chunk
	var current strings.Builder
	currentLen := 0
	idx := 0

	// 按段落分割
	paragraphs := splitParagraphs(text)

	for _, para := range paragraphs {
		paraLen := utf8.RuneCountInString(para)

		// 当前段落能直接加入当前块
		if currentLen+paraLen <= c.size {
			if currentLen > 0 {
				current.WriteString("\n\n")
				currentLen += 2
			}
			current.WriteString(para)
			currentLen += paraLen
			continue
		}

		// 当前块非空，先保存
		if currentLen > 0 {
			chunks = append(chunks, &Chunk{Index: idx, Content: current.String()})
			idx++

			// 保留重叠部分
			overlapText := getOverlap(current.String(), c.overlap)
			current.Reset()
			current.WriteString(overlapText)
			currentLen = utf8.RuneCountInString(overlapText)
		}

		// 段落本身超过块大小，按句子切分
		if paraLen > c.size {
			sentences := splitSentences(para)
			for _, sent := range sentences {
				sentLen := utf8.RuneCountInString(sent)

				if currentLen+sentLen > c.size && currentLen > 0 {
					chunks = append(chunks, &Chunk{Index: idx, Content: current.String()})
					idx++

					overlapText := getOverlap(current.String(), c.overlap)
					current.Reset()
					current.WriteString(overlapText)
					currentLen = utf8.RuneCountInString(overlapText)
				}

				if currentLen > 0 {
					current.WriteString(" ")
					currentLen++
				}
				current.WriteString(sent)
				currentLen += sentLen
			}
			continue
		}

		// 段落加入新块
		if currentLen > 0 {
			current.WriteString("\n\n")
			currentLen += 2
		}
		current.WriteString(para)
		currentLen += paraLen
	}

	// 保存最后一个块
	if currentLen > 0 {
		chunks = append(chunks, &Chunk{Index: idx, Content: current.String()})
	}

	return chunks
}

// splitParagraphs 按空行分割段落
func splitParagraphs(text string) []string {
	var paragraphs []string
	parts := strings.Split(text, "\n\n")

	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			paragraphs = append(paragraphs, p)
		}
	}
	return paragraphs
}

// splitSentences 按标点分割句子
func splitSentences(text string) []string {
	var sentences []string
	var current strings.Builder

	for _, r := range text {
		current.WriteRune(r)
		if r == '。' || r == '！' || r == '？' || r == '.' || r == '!' || r == '?' || r == '\n' {
			s := strings.TrimSpace(current.String())
			if s != "" {
				sentences = append(sentences, s)
			}
			current.Reset()
		}
	}

	if current.Len() > 0 {
		s := strings.TrimSpace(current.String())
		if s != "" {
			sentences = append(sentences, s)
		}
	}

	return sentences
}

// getOverlap 获取文本末尾的重叠部分
func getOverlap(text string, overlapLen int) string {
	runes := []rune(text)
	if len(runes) <= overlapLen {
		return text
	}
	return string(runes[len(runes)-overlapLen:])
}
