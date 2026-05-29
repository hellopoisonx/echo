package embedding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hellopoisonx/echo/internal/config"
)

func TestVolcArkClientEmbedUsesConfiguredEndpoint(t *testing.T) {
	t.Parallel()

	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++

		if r.URL.Path != "/api/v3/embeddings/multimodal" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Fatalf("unexpected authorization header: %q", got)
		}

		var req volcArkEmbeddingRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if req.Model != "doubao-embedding-vision-251215" {
			t.Fatalf("unexpected model: %q", req.Model)
		}
		if req.Dimensions != 1024 {
			t.Fatalf("unexpected dimensions: %d", req.Dimensions)
		}
		if req.Instructions != "为这个句子生成表示以用于检索相关文章" {
			t.Fatalf("unexpected instructions: %q", req.Instructions)
		}
		if len(req.Input) != 1 || req.Input[0].Type != "text" || req.Input[0].Text != "天很蓝" {
			t.Fatalf("unexpected input: %#v", req.Input)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"embedding":[0.1,0.2,0.3],"object":"embedding"}}`))
	}))
	defer server.Close()

	client := NewVolcArkClient(config.EmbeddingConfig{
		Model:        "doubao-embedding-vision-251215",
		EndpointURL:  server.URL + "/api/v3/embeddings/multimodal",
		APIKey:       "test-key",
		Dimension:    1024,
		Instructions: "为这个句子生成表示以用于检索相关文章",
	})
	client.httpClient = server.Client()

	vectors, err := client.Embed(context.Background(), []string{"天很蓝"})
	if err != nil {
		t.Fatalf("Embed returned error: %v", err)
	}
	if calls != 1 {
		t.Fatalf("unexpected call count: %d", calls)
	}
	if len(vectors) != 1 || len(vectors[0]) != 3 {
		t.Fatalf("unexpected vectors: %#v", vectors)
	}
	if vectors[0][0] != 0.1 || vectors[0][1] != 0.2 || vectors[0][2] != 0.3 {
		t.Fatalf("unexpected vector values: %#v", vectors[0])
	}
}

func TestResolveVolcArkEndpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  config.EmbeddingConfig
		want string
	}{
		{
			name: "default endpoint",
			cfg:  config.EmbeddingConfig{},
			want: defaultVolcArkMultimodalEmbeddingEndpoint,
		},
		{
			name: "endpoint url wins",
			cfg: config.EmbeddingConfig{
				EndpointURL: "https://example.com/custom/",
				BaseURL:     "https://example.com/base",
			},
			want: "https://example.com/custom",
		},
		{
			name: "append multimodal path to base url",
			cfg: config.EmbeddingConfig{
				BaseURL: "https://ark.cn-beijing.volces.com/api/v3/",
			},
			want: "https://ark.cn-beijing.volces.com/api/v3/embeddings/multimodal",
		},
		{
			name: "base url may already include multimodal path",
			cfg: config.EmbeddingConfig{
				BaseURL: "https://ark.cn-beijing.volces.com/api/v3/embeddings/multimodal/",
			},
			want: "https://ark.cn-beijing.volces.com/api/v3/embeddings/multimodal",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := resolveVolcArkEndpoint(tt.cfg)
			if got != tt.want {
				t.Fatalf("resolveVolcArkEndpoint() = %q, want %q", got, tt.want)
			}
		})
	}
}
