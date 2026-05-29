package webhook

import (
	"sync"
	"time"

	"github.com/hellopoisonx/echo/internal/blob"
)

// UploadState 表示 AIM Bot 多附件上传会话的当前状态。
type UploadState string

const (
	StateCollectingFiles    UploadState = "collecting_files"
	StateWaitingDescription UploadState = "waiting_description"
	StateWaitingConfirm     UploadState = "waiting_confirm"
)

// UploadAttachment 单个附件引用。
type UploadAttachment struct {
	ObjectRef    blob.ObjectRef // SeaweedFS 对象引用
	TempPath     string         // 本地临时文件路径（会话结束时清理）
	DownloadID   string         // AIM Bot 附件下载 ID
	OriginalName string         // 原始文件名
	Checksum     string         // 文件 SHA-256 校验和
	ContentType  string         // MIME 类型
	SizeBytes    int64          // 文件大小
}

// UploadSession 多附件上传会话。
type UploadSession struct {
	SenderID       string             // AIM 发送者 ID
	ConversationID string             // AIM 会话 ID
	TenantID       int64              // Echo 租户 ID
	Attachments    []UploadAttachment // 已上传附件列表
	Description    string             // 用户对这批文件的自然语言描述
	State          UploadState        // 当前状态
	ExpiresAt      time.Time          // 过期时间
}

// SessionStore 内存会话存储，支持 TTL 过期。
type SessionStore struct {
	mu       sync.Mutex
	ttl      time.Duration
	sessions map[string]*UploadSession
}

// NewSessionStore 创建会话存储，ttl 为会话过期时间。
func NewSessionStore(ttl time.Duration) *SessionStore {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	return &SessionStore{ttl: ttl, sessions: make(map[string]*UploadSession)}
}

// Get 获取会话（若已过期则自动删除并返回 nil）。
func (s *SessionStore) Get(senderID string) (*UploadSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.sessions[senderID]
	if !ok {
		return nil, false
	}
	if time.Now().After(sess.ExpiresAt) {
		delete(s.sessions, senderID)
		return nil, false
	}
	clone := cloneSession(sess)
	return clone, true
}

// Upsert 插入或更新会话，刷新 TTL。
func (s *SessionStore) Upsert(sess *UploadSession) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	sess.ExpiresAt = now.Add(s.ttl)
	s.sessions[sess.SenderID] = cloneSession(sess)
}

// Delete 删除会话。
func (s *SessionStore) Delete(senderID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, senderID)
}

// cloneSession 深拷贝会话（附件切片独立）。
func cloneSession(sess *UploadSession) *UploadSession {
	if sess == nil {
		return nil
	}
	clone := *sess
	clone.Attachments = make([]UploadAttachment, len(sess.Attachments))
	copy(clone.Attachments, sess.Attachments)
	return &clone
}
