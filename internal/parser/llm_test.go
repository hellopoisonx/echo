package parser

import (
	"context"
	"testing"

	"github.com/hellopoisonx/echo/internal/llm"
)

// mockLLMClient 是 llm.Client 的测试替身
type mockLLMClient struct {
	response string
	err      error
}

func (m *mockLLMClient) Chat(_ context.Context, _ []llm.Message) (string, error) {
	return m.response, m.err
}

func TestLLMParser_SupportedExtensions(t *testing.T) {
	p := NewLLMParser(nil)
	exts := p.SupportedExtensions()

	want := map[string]bool{
		".yaml": true, ".yml": true, ".json": true, ".toml": true,
		".ini": true, ".cfg": true, ".conf": true, ".env": true, ".csv": true,
	}

	for _, ext := range exts {
		if !want[ext] {
			t.Errorf("意外的扩展名: %s", ext)
		}
	}
	if len(exts) != len(want) {
		t.Errorf("扩展名数量: got %d, want %d", len(exts), len(want))
	}
}

func TestBuildPrompt(t *testing.T) {
	tests := []struct {
		ext      string
		contains string
	}{
		{".yaml", "YAML"},
		{".yml", "YAML"},
		{".json", "JSON"},
		{".toml", "TOML"},
		{".ini", "INI"},
		{".cfg", "INI"},
		{".conf", "INI"},
		{".env", "环境变量"},
		{".csv", "CSV"},
		{".xyz", "文本文件"},
	}

	for _, tt := range tests {
		result := buildPrompt(tt.ext, "test content")
		if !contains(result, tt.contains) {
			t.Errorf("buildPrompt(%s): 期望包含 %q, 实际: %s", tt.ext, tt.contains, result)
		}
	}
}

func TestCleanMarkdown(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "去除 ```markdown 包裹",
			input: "```markdown\n# 标题\n内容\n```",
			want:  "# 标题\n内容",
		},
		{
			name:  "去除 ``` 包裹",
			input: "```\n# 标题\n```",
			want:  "# 标题",
		},
		{
			name:  "无需清理",
			input: "# 标题\n\n内容",
			want:  "# 标题\n\n内容",
		},
		{
			name:  "去除前后空白",
			input: "  \n# 标题\n  ",
			want:  "# 标题",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cleanMarkdown(tt.input)
			if got != tt.want {
				t.Errorf("cleanMarkdown():\ngot  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestExtOnly(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"config.yaml", ".yaml"},
		{"data.json", ".json"},
		{"/etc/app.toml", ".toml"},
		{"/path/to/file.cfg", ".cfg"},
		{"noext", ""},
	}

	for _, tt := range tests {
		got := extOnly(tt.path)
		if got != tt.want {
			t.Errorf("extOnly(%s) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstr(s, substr))
}

func containsSubstr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
