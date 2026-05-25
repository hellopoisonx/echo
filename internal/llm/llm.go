package llm

import "context"

// Message 聊天消息
type Message struct {
	Role    string `json:"role"`    // system / user / assistant
	Content string `json:"content"`
}

// Client 定义 LLM 接口
type Client interface {
	// Chat 发送消息并获取回复
	Chat(ctx context.Context, messages []Message) (string, error)
}
