package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
)

type answerFeedbackRepository struct {
	db *gorm.DB
}

// NewAnswerFeedbackRepository constructs the GORM-backed implementation.
func NewAnswerFeedbackRepository(db *gorm.DB) interfaces.AnswerFeedbackRepository {
	return &answerFeedbackRepository{db: db}
}

func (r *answerFeedbackRepository) GetByMessage(
	ctx context.Context, tenantID uint64, messageID string,
) (*types.AnswerFeedback, error) {
	var f types.AnswerFeedback
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND message_id = ?", tenantID, messageID).First(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *answerFeedbackRepository) Create(ctx context.Context, f *types.AnswerFeedback) error {
	return r.db.WithContext(ctx).Create(f).Error
}

func (r *answerFeedbackRepository) Update(ctx context.Context, f *types.AnswerFeedback) error {
	return r.db.WithContext(ctx).Save(f).Error
}

func (r *answerFeedbackRepository) ListBySession(
	ctx context.Context, tenantID uint64, sessionID string,
) ([]*types.AnswerFeedback, error) {
	var list []*types.AnswerFeedback
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND session_id = ?", tenantID, sessionID).
		Order("created_at").Find(&list).Error
	return list, err
}

func (r *answerFeedbackRepository) ListByKnowledgeBase(
	ctx context.Context, tenantID uint64, kbID string,
) ([]*types.AnswerFeedback, error) {
	list := []*types.AnswerFeedback{}
	err := r.inKnowledgeBase(ctx, tenantID, kbID).Order("created_at DESC").Find(&list).Error
	return list, err
}

func (r *answerFeedbackRepository) GetInKnowledgeBase(
	ctx context.Context, tenantID uint64, kbID, id string,
) (*types.AnswerFeedback, error) {
	var f types.AnswerFeedback
	if err := r.inKnowledgeBase(ctx, tenantID, kbID).Where("id = ?", id).First(&f).Error; err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *answerFeedbackRepository) inKnowledgeBase(ctx context.Context, tenantID uint64, kbID string) *gorm.DB {
	db := r.db.WithContext(ctx).Where("tenant_id = ?", tenantID)
	if r.db.Dialector.Name() == "sqlite" {
		return db.Where("EXISTS (SELECT 1 FROM json_each(knowledge_base_ids) WHERE value = ?)", kbID)
	}
	contains, _ := json.Marshal([]string{kbID})
	return db.Where("knowledge_base_ids @> ?::jsonb", string(contains))
}
