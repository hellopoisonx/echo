package analyzer

import "testing"

func TestNormalizeTags(t *testing.T) {
	got := NormalizeTags([]string{" 合同 ", "合同", "contract.payment", "", "CONTRACT.PAYMENT"})
	want := []string{"合同", "contract.payment"}
	if len(got) != len(want) {
		t.Fatalf("NormalizeTags() len = %d, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("NormalizeTags()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestDecodeJSONObjectWithCodeFence(t *testing.T) {
	var got QueryAnalysis
	err := decodeJSONObject("```json\n{\"intent\":\"search\",\"rewritten_query\":\"付款条款\",\"tags\":[\"合同\"]}\n```", &got)
	if err != nil {
		t.Fatalf("decodeJSONObject() error = %v", err)
	}
	if got.Intent != "search" || got.RewrittenQuery != "付款条款" || len(got.Tags) != 1 || got.Tags[0] != "合同" {
		t.Fatalf("decodeJSONObject() = %#v", got)
	}
}
