package knowledge

import (
	"context"
	"fmt"

	"github.com/hellopoisonx/echo/internal/store"
)

// Service 知识管理服务
type Service struct {
	store store.Store
}

// NewService 创建知识管理服务
func NewService(s store.Store) *Service {
	return &Service{store: s}
}

// List 列出租户下所有文档
func (s *Service) List(ctx context.Context, tenantID int64) ([]*store.Document, error) {
	docs, err := s.store.ListDocuments(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("列出文档失败: %w", err)
	}
	return docs, nil
}

// Get 获取文档详情
func (s *Service) Get(ctx context.Context, id, tenantID int64) (*store.Document, error) {
	doc, err := s.store.GetDocument(ctx, id, tenantID)
	if err != nil {
		return nil, fmt.Errorf("获取文档失败: %w", err)
	}
	return doc, nil
}

// Delete 删除文档
func (s *Service) Delete(ctx context.Context, id, tenantID int64) error {
	if err := s.store.DeleteDocument(ctx, id, tenantID); err != nil {
		return fmt.Errorf("删除文档失败: %w", err)
	}
	return nil
}
