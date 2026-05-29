package chunker

import "testing"

func TestChunkPreservesMarkdownHeadingPath(t *testing.T) {
	c := New(20, 0)
	chunks := c.Chunk(`# 合同

## 付款方式

首付款 30%。

## 验收

验收通过后付款。`)
	if len(chunks) < 2 {
		t.Fatalf("Chunk() len = %d, want at least 2", len(chunks))
	}

	var sawPayment bool
	for _, chunk := range chunks {
		if len(chunk.HeadingPath) == 2 && chunk.HeadingPath[0] == "合同" && chunk.HeadingPath[1] == "付款方式" {
			sawPayment = true
		}
	}
	if !sawPayment {
		t.Fatalf("Chunk() did not preserve payment heading path: %#v", chunks)
	}
}
