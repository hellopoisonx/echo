package webhook

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	botsdk "github.com/hellopoisonx/aim/bot_sdk"

	"github.com/hellopoisonx/echo/internal/blob"
	"github.com/hellopoisonx/echo/internal/config"
	"github.com/hellopoisonx/echo/internal/domain/ingest"
	"github.com/hellopoisonx/echo/internal/domain/retrieval"
	"github.com/hellopoisonx/echo/internal/embedding"
	"github.com/hellopoisonx/echo/internal/llm"
	"github.com/hellopoisonx/echo/internal/parser"
	"github.com/hellopoisonx/echo/internal/store"
)

const (
	attachmentDownloadTimeout        = 10 * time.Minute
	attachmentDownloadPermissionHint = "无法下载附件：Bot token 缺少 bot.attachment.download action，" +
		"或 Bot 不是附件所属会话成员。请检查 AIM Bot 授权后重试。"
)

type Handler struct {
	cfg       *config.Config
	bot       *botsdk.Client
	store     store.Store
	blobStore blob.Store
	emb       embedding.Client
	llm       llm.Client
	sessions  *SessionStore
	logger    *slog.Logger
}

type HandlerOptions struct {
	Config    *config.Config
	Bot       *botsdk.Client
	Store     store.Store
	BlobStore blob.Store
	Embedding embedding.Client
	LLM       llm.Client
	Sessions  *SessionStore
	Logger    *slog.Logger
}

func NewHandler(opts HandlerOptions) *Handler {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	sessions := opts.Sessions
	if sessions == nil {
		sessions = NewSessionStore(30 * time.Minute)
	}

	return &Handler{
		cfg:       opts.Config,
		bot:       opts.Bot,
		store:     opts.Store,
		blobStore: opts.BlobStore,
		emb:       opts.Embedding,
		llm:       opts.LLM,
		sessions:  sessions,
		logger:    logger,
	}
}

func (h *Handler) HandleMessage(ctx context.Context, event botsdk.WebhookEvent) error {
	h.logger.Debug("处理 webhook 事件",
		"event_id", event.EventID,
		"sender_id", event.Message.SenderID,
		"msg_type", event.Message.MessageType,
	)

	if err := validateWebhookEvent(event); err != nil {
		h.logger.Warn("忽略无效 webhook 事件", "event_id", event.EventID, "error", err)
		return nil
	}
	if event.ConversationType == "group" {
		h.logger.Debug("忽略群聊消息", "event_id", event.EventID)
		return nil
	}
	if event.Message.SenderType == "bot" {
		return nil
	}

	senderID := event.Message.SenderID
	conversationID := event.ConversationID
	msgType := strings.TrimSpace(event.Message.MessageType)
	content := strings.TrimSpace(event.Message.Content)

	if sess, ok := h.sessions.Get(senderID); ok {
		return h.handleSessionMessage(ctx, sess, event)
	}

	if msgType == "text" || msgType == "" {
		return h.handleAsk(ctx, senderID, conversationID, content)
	}
	return h.handleAttachment(ctx, nil, event)
}

func (h *Handler) HandleFailure(ctx context.Context, event botsdk.WebhookEvent, err error) {
	h.logger.Error("webhook 事件处理失败",
		"event_id", event.EventID,
		"sender_id", event.Message.SenderID,
		"conversation_id", event.ConversationID,
		"error", err,
	)
	if event.ConversationID == "" {
		return
	}
	if sendErr := h.sendText(ctx, event.ConversationID, "处理消息失败，请稍后重试。"); sendErr != nil {
		h.logger.Error("发送失败提示失败",
			"event_id", event.EventID,
			"conversation_id", event.ConversationID,
			"error", sendErr,
		)
	}
}

func (h *Handler) handleAsk(ctx context.Context, senderID, conversationID, question string) error {
	if question == "" {
		return h.sendText(ctx, conversationID, "请发送问题，或直接发送文件来构建知识库。")
	}

	tenantID, ok := h.resolveTenant(ctx, senderID)
	if !ok {
		return h.sendText(ctx, conversationID, "未配置你的知识库租户，请联系管理员配置 sender_id → tenant_id 映射。")
	}

	svc := retrieval.NewService(h.store, h.emb, h.llm)
	res, err := svc.Ask(ctx, question, tenantID, h.cfg.Bot.RAG.TopK, nil)
	if err != nil {
		return fmt.Errorf("rag ask: %w", err)
	}

	h.logger.Info("RAG 问答成功",
		"sender_id", senderID,
		"tenant_id", tenantID,
		"sources", len(res.Sources),
	)
	return h.sendText(ctx, conversationID, res.Answer)
}

func (h *Handler) handleSessionMessage(ctx context.Context, sess *UploadSession, event botsdk.WebhookEvent) error {
	msgType := strings.TrimSpace(event.Message.MessageType)
	content := strings.TrimSpace(event.Message.Content)
	conversationID := event.ConversationID

	if msgType != "text" && msgType != "" {
		if sess.State == StateCollectingFiles {
			return h.handleAttachment(ctx, sess, event)
		}
		return h.sendText(ctx, conversationID, "当前正在等待描述或确认。若需继续上传，请发送“继续上传”，然后再发送附件。")
	}

	switch sess.State {
	case StateCollectingFiles:
		return h.handleCollectingFilesText(ctx, sess, conversationID, content)
	case StateWaitingDescription:
		return h.handleWaitingDescriptionText(ctx, sess, conversationID, content)
	case StateWaitingConfirm:
		return h.handleWaitingConfirmText(ctx, sess, conversationID, content)
	default:
		return h.sendText(ctx, conversationID, "上传会话状态异常，已取消本次上传会话。")
	}
}

func (h *Handler) handleCollectingFilesText(
	ctx context.Context,
	sess *UploadSession,
	conversationID string,
	content string,
) error {
	switch normalizeCommand(content) {
	case "完成上传":
		if len(sess.Attachments) == 0 {
			return h.sendText(ctx, conversationID, "还没有收到附件，请继续上传文件。")
		}
		sess.State = StateWaitingDescription
		h.sessions.Upsert(sess)
		return h.sendText(
			ctx,
			conversationID,
			fmt.Sprintf(
				"已收到 %d 个附件：\n%s\n\n请描述这批文件的来源、用途、希望重点关注的内容等。",
				len(sess.Attachments),
				attachmentList(sess),
			),
		)
	case "取消":
		return h.cancelSession(ctx, sess.SenderID, conversationID)
	default:
		return h.sendText(ctx, conversationID, "请继续上传文件；全部发送完后回复“完成上传”。如需取消，请回复“取消”。")
	}
}

func (h *Handler) handleWaitingDescriptionText(
	ctx context.Context,
	sess *UploadSession,
	conversationID string,
	content string,
) error {
	cmd := normalizeCommand(content)
	if cmd == "取消" {
		return h.cancelSession(ctx, sess.SenderID, conversationID)
	}
	if cmd == "继续上传" {
		sess.State = StateCollectingFiles
		h.sessions.Upsert(sess)
		return h.sendText(ctx, conversationID, "请继续发送附件；全部发送完后回复“完成上传”。")
	}
	if content == "" {
		return h.sendText(ctx, conversationID, "描述不能为空，请描述这批文件。")
	}

	sess.Description = content
	sess.State = StateWaitingConfirm
	h.sessions.Upsert(sess)
	return h.sendText(ctx, conversationID, confirmMessage(sess))
}

func (h *Handler) handleWaitingConfirmText(
	ctx context.Context,
	sess *UploadSession,
	conversationID string,
	content string,
) error {
	cmd := normalizeCommand(content)
	switch {
	case cmd == "确认导入":
		return h.importSession(ctx, sess)
	case cmd == "取消":
		return h.cancelSession(ctx, sess.SenderID, conversationID)
	case cmd == "继续上传":
		sess.State = StateCollectingFiles
		h.sessions.Upsert(sess)
		return h.sendText(ctx, conversationID, "请继续发送附件；全部发送完后回复“完成上传”。")
	case strings.HasPrefix(content, "修改描述：") || strings.HasPrefix(content, "修改描述:"):
		desc := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(content, "修改描述："), "修改描述:"))
		if desc == "" {
			return h.sendText(ctx, conversationID, "修改后的描述不能为空。")
		}
		sess.Description = desc
		h.sessions.Upsert(sess)
		return h.sendText(ctx, conversationID, confirmMessage(sess))
	default:
		return h.sendText(
			ctx,
			conversationID,
			"请回复“确认导入”开始构建知识库；如需修改描述，请回复“修改描述：...”；如需继续上传，请回复“继续上传”；如需取消，请回复“取消”。",
		)
	}
}

func (h *Handler) handleAttachment(ctx context.Context, sess *UploadSession, event botsdk.WebhookEvent) error {
	senderID := event.Message.SenderID
	if h.blobStore == nil {
		h.logger.Warn("附件上传被拒绝：未启用对象存储", "sender_id", senderID)
		return h.sendText(ctx, event.ConversationID, "当前未启用 SeaweedFS 附件存储，无法通过 Bot 上传文件。请先配置 storage.enabled=true。")
	}

	tenantID, ok := h.resolveTenant(ctx, senderID)
	if !ok {
		return h.sendText(ctx, event.ConversationID, "未配置你的知识库租户，请联系管理员配置 sender_id → tenant_id 映射。")
	}

	fileID := extractAttachmentID(event.Message.Content)
	if fileID == "" {
		return h.sendText(ctx, event.ConversationID, "暂不支持该附件消息格式，无法提取附件 ID。")
	}

	originalName := extractAttachmentName(event.Message.Content, fileID)
	tmpDir, err := os.MkdirTemp("", "echo-aim-upload-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}

	tmpPath, contentType, err := h.downloadAttachment(ctx, fileID, tmpDir, originalName)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		if isAttachmentDownloadPermissionError(err) {
			return h.sendText(ctx, event.ConversationID, attachmentDownloadPermissionHint)
		}
		return fmt.Errorf("download aim attachment: %w", err)
	}

	checksum, err := fileChecksum(tmpPath)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("checksum attachment: %w", err)
	}
	ref, err := h.blobStore.Put(ctx, blob.PutRequest{
		TenantID:     tenantID,
		LocalPath:    tmpPath,
		Checksum:     checksum,
		OriginalName: filepath.Base(tmpPath),
		ContentType:  contentType,
	})
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("store attachment: %w", err)
	}

	if sess == nil {
		sess = &UploadSession{
			SenderID:       event.Message.SenderID,
			ConversationID: event.ConversationID,
			TenantID:       tenantID,
			Attachments:    []UploadAttachment{},
			State:          StateCollectingFiles,
		}
	}
	sess.Attachments = append(sess.Attachments, UploadAttachment{
		ObjectRef:    *ref,
		TempPath:     tmpPath,
		DownloadID:   fileID,
		OriginalName: filepath.Base(tmpPath),
		Checksum:     checksum,
		ContentType:  contentType,
		SizeBytes:    ref.SizeBytes,
	})
	sess.State = StateCollectingFiles
	h.sessions.Upsert(sess)

	h.logger.Info("附件上传成功",
		"sender_id", senderID,
		"file_id", fileID,
		"name", filepath.Base(tmpPath),
		"size_bytes", ref.SizeBytes,
		"session_count", len(sess.Attachments),
	)
	return h.sendText(
		ctx,
		event.ConversationID,
		fmt.Sprintf("已收到 %d 个附件。你可以继续发送附件；全部发送完后请回复“完成上传”。", len(sess.Attachments)),
	)
}

func (h *Handler) importSession(ctx context.Context, sess *UploadSession) error {
	conversationID := sess.ConversationID
	h.logger.Info("开始导入上传会话",
		"sender_id", sess.SenderID,
		"tenant_id", sess.TenantID,
		"attachment_count", len(sess.Attachments),
	)

	if sess.Description == "" {
		return h.sendText(ctx, conversationID, "描述不能为空，请先发送文件描述。")
	}
	if len(sess.Attachments) == 0 {
		return h.sendText(ctx, conversationID, "没有可导入的附件，请先上传文件。")
	}

	registry := parser.NewRegistry()
	registry.Register(&parser.MarkdownParser{})
	registry.Register(&parser.PDFParser{})
	registry.Register(&parser.DOCXParser{})
	registry.Register(&parser.XLSXParser{})
	registry.Register(parser.NewLLMParser(h.llm))

	svc := ingest.NewService(
		h.store,
		h.blobStore,
		h.emb,
		h.llm,
		registry,
		h.cfg.Chunk.Size,
		h.cfg.Chunk.Overlap,
	)

	lines := make([]string, 0, len(sess.Attachments))
	for _, att := range sess.Attachments {
		res, err := svc.Ingest(
			ctx,
			att.TempPath,
			sess.TenantID,
			"",
			sess.Description,
			nil,
			true,
		)
		if err != nil {
			h.logger.Error("文档摄入失败",
				"sender_id", sess.SenderID,
				"file", att.OriginalName,
				"error", err,
			)
			lines = append(lines, fmt.Sprintf("❌ %s：%v", att.OriginalName, err))
			continue
		}
		if res.Skipped {
			h.logger.Info("文档已存在，跳过",
				"sender_id", sess.SenderID,
				"file", att.OriginalName,
				"existing_id", res.ExistingID,
			)
			lines = append(lines, fmt.Sprintf("⏭ %s：文档已存在（ID: %d）", att.OriginalName, res.ExistingID))
			continue
		}
		h.logger.Info("文档摄入成功",
			"sender_id", sess.SenderID,
			"file", att.OriginalName,
			"doc_id", res.DocumentID,
			"chunks", res.ChunkCount,
		)
		lines = append(lines, fmt.Sprintf("✅ %s：文档 ID %d，知识块 %d", att.OriginalName, res.DocumentID, res.ChunkCount))
	}

	h.sessions.Delete(sess.SenderID)
	for _, att := range sess.Attachments {
		_ = os.RemoveAll(filepath.Dir(att.TempPath))
	}
	return h.sendText(ctx, conversationID, "导入完成：\n"+strings.Join(lines, "\n"))
}

func (h *Handler) resolveTenant(ctx context.Context, senderID string) (int64, bool) {
	defaultID := h.cfg.Tenant.ID
	if defaultID <= 0 {
		return 0, false
	}

	// 先查 DB 映射
	id, err := h.store.LookupTenant(ctx, senderID)
	if err == nil {
		return id, true
	}
	if err != store.ErrTenantNotFound {
		h.logger.Warn("查询租户映射失败", "sender_id", senderID, "error", err)
		return 0, false
	}

	// 未找到：自动使用默认租户创建映射
	if err := h.store.CreateTenantMapping(ctx, senderID, defaultID); err != nil {
		h.logger.Warn("自动创建租户映射失败", "sender_id", senderID, "tenant_id", defaultID, "error", err)
		return 0, false
	}

	h.logger.Info("已自动创建租户映射", "sender_id", senderID, "tenant_id", defaultID)
	return defaultID, true
}

func (h *Handler) sendText(ctx context.Context, conversationID, text string) error {
	if h.bot == nil {
		return fmt.Errorf("aim bot client is nil")
	}
	if conversationID == "" {
		return fmt.Errorf("conversation id is empty")
	}

	_, err := h.bot.SendMessage(ctx, botsdk.SendMessageRequest{
		ConversationID: conversationID,
		MessageType:    "text",
		Content:        text,
		ClientMsgID:    newClientMsgID(),
	})
	if err != nil {
		return fmt.Errorf("send aim bot message: %w", err)
	}
	return nil
}

func (h *Handler) cancelSession(ctx context.Context, senderID, conversationID string) error {
	h.logger.Info("取消上传会话", "sender_id", senderID)
	if sess, ok := h.sessions.Get(senderID); ok {
		for _, att := range sess.Attachments {
			_ = os.RemoveAll(filepath.Dir(att.TempPath))
		}
	}
	h.sessions.Delete(senderID)
	return h.sendText(ctx, conversationID, "已取消本次上传会话。")
}

func (h *Handler) downloadAttachment(ctx context.Context, fileID, destDir, originalName string) (string, string, error) {
	if h.bot == nil {
		return "", "", fmt.Errorf("aim bot client is nil")
	}

	auth, err := h.bot.DownloadAttachment(ctx, fileID)
	if err != nil {
		return "", "", fmt.Errorf("authorize attachment download: %w", err)
	}
	return saveDownload(ctx, auth, destDir, originalName, fileID)
}

func isAttachmentDownloadPermissionError(err error) bool {
	apiErr, ok := botsdk.AsAPIError(err)
	if !ok {
		return false
	}
	return apiErr.Code == 40310 || apiErr.StatusCode == http.StatusForbidden
}

func saveDownload(
	ctx context.Context,
	auth *botsdk.DownloadAttachmentResponse,
	destDir string,
	originalName string,
	fileID string,
) (path string, contentType string, err error) {
	name := safeFileName(originalName)
	if name == "" {
		name = fileID
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", "", fmt.Errorf("create attachment download dir: %w", err)
	}

	downloadCtx, cancel := context.WithTimeout(ctx, attachmentDownloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(downloadCtx, http.MethodGet, auth.URL, nil)
	if err != nil {
		return "", "", fmt.Errorf("create attachment download request: %w", err)
	}
	for k, v := range auth.Headers {
		req.Header.Set(k, v)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("download attachment: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", "", fmt.Errorf(
			"download attachment: status=%d body=%s",
			resp.StatusCode,
			strings.TrimSpace(string(body)),
		)
	}

	// 从 HTTP 响应头获取 Content-Type
	respCT := cleanContentType(resp.Header.Get("Content-Type"))

	// Content-Disposition 可能包含更准确的文件名
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if fn := extractFilenameFromCD(cd); fn != "" {
			if safe := safeFileName(fn); safe != "" {
				name = safe
			}
		}
	}

	// 如果文件名没有扩展名，从 Content-Type 推断并追加
	if filepath.Ext(name) == "" && respCT != "" {
		if exts, _ := mime.ExtensionsByType(respCT); len(exts) > 0 {
			name += exts[0]
		}
	}

	filePath := filepath.Join(destDir, name)

	out, err := os.Create(filePath)
	if err != nil {
		return "", "", fmt.Errorf("create attachment file: %w", err)
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		_ = out.Close()
		return "", "", fmt.Errorf("write attachment file: %w", err)
	}
	if err := out.Close(); err != nil {
		return "", "", fmt.Errorf("close attachment file: %w", err)
	}

	return filePath, respCT, nil
}

func validateWebhookEvent(event botsdk.WebhookEvent) error {
	if event.Type != "" && event.Type != botsdk.EventMessageCreated {
		return fmt.Errorf("unsupported event type: %s", event.Type)
	}
	if event.Message.SenderID == "" {
		return fmt.Errorf("missing sender_id")
	}
	if event.ConversationID == "" {
		return fmt.Errorf("missing conversation_id")
	}
	return nil
}

func attachmentList(sess *UploadSession) string {
	var b strings.Builder
	for i, att := range sess.Attachments {
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(". ")
		b.WriteString(att.OriginalName)
		if att.SizeBytes > 0 {
			b.WriteString(" (")
			b.WriteString(strconv.FormatInt(att.SizeBytes, 10))
			b.WriteString(" bytes)")
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}

func confirmMessage(sess *UploadSession) string {
	return fmt.Sprintf(
		"请确认导入：\n附件：\n%s\n\n描述：%s\n\n回复“确认导入”开始构建知识库；如需修改，请回复“修改描述：...”；如需继续上传，请回复“继续上传”；如需取消，请回复“取消”。",
		attachmentList(sess),
		sess.Description,
	)
}

func normalizeCommand(s string) string { return strings.TrimSpace(s) }

func extractAttachmentID(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}

	var obj map[string]any
	if json.Unmarshal([]byte(content), &obj) == nil {
		for _, key := range []string{"file_id", "attachment_id"} {
			if v, ok := obj[key].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		for _, key := range []string{"attachments", "files"} {
			if arr, ok := obj[key].([]any); ok && len(arr) > 0 {
				if first, ok := arr[0].(map[string]any); ok {
					if v, ok := first["file_id"].(string); ok && strings.TrimSpace(v) != "" {
						return strings.TrimSpace(v)
					}
				}
			}
		}
	}
	if !strings.ContainsAny(content, "{}[]\n\t ") {
		return content
	}
	return ""
}

// extractAttachmentName 从 webhook 消息内容中尝试提取原始文件名，失败时回退到 fileID。
func extractAttachmentName(content, fileID string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return fileID
	}

	var obj map[string]any
	if json.Unmarshal([]byte(content), &obj) != nil {
		return fileID
	}
	for _, key := range []string{"original_name", "file_name", "name", "filename"} {
		if v, ok := obj[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	for _, key := range []string{"attachments", "files"} {
		if arr, ok := obj[key].([]any); ok && len(arr) > 0 {
			if first, ok := arr[0].(map[string]any); ok {
				for _, nestedKey := range []string{"original_name", "file_name", "name", "filename"} {
					if v, ok := first[nestedKey].(string); ok && strings.TrimSpace(v) != "" {
						return strings.TrimSpace(v)
					}
				}
			}
		}
	}
	return fileID
}

func detectContentType(ext string) string {
	if ext == "" {
		return "application/octet-stream"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// cleanContentType 清理 Content-Type 值，去除 charset 等参数。
func cleanContentType(ct string) string {
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		return strings.TrimSpace(ct[:idx])
	}
	return strings.TrimSpace(ct)
}

// extractFilenameFromCD 从 Content-Disposition 头提取 filename 参数。
// 支持 RFC 5987 (filename*=) 和标准格式 (filename=)。
func extractFilenameFromCD(cd string) string {
	for _, part := range strings.Split(cd, ";") {
		part = strings.TrimSpace(part)
		// 优先处理 filename*= (RFC 5987)
		if strings.HasPrefix(part, "filename*=") {
			val := strings.TrimPrefix(part, "filename*=")
			// 去掉 charset'lang' 前缀，如 UTF-8''%E6%96%87%E4%BB%B6.pdf
			if idx := strings.Index(val, "'"); idx >= 0 {
				if idx2 := strings.Index(val[idx+1:], "'"); idx2 >= 0 {
					val = val[idx+1+idx2+1:]
				}
			}
			return strings.Trim(val, `"`)
		}
		if strings.HasPrefix(part, "filename=") {
			return strings.Trim(strings.TrimPrefix(part, "filename="), `"`)
		}
	}
	return ""
}

func fileChecksum(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open file for checksum: %w", err)
	}

	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		_ = file.Close()
		return "", fmt.Errorf("read file for checksum: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close file for checksum: %w", err)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func safeFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "." || name == string(filepath.Separator) {
		return ""
	}
	return name
}

func newClientMsgID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("echo-%d", time.Now().UnixNano())
	}
	return "echo-" + hex.EncodeToString(b[:])
}
