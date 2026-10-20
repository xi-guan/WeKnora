package interfaces

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
)

// AnswerFeedbackRepository stores answer ratings. KB queries are scoped to the
// rater's tenant so a shared KB never shows one tenant's chats to another.
type AnswerFeedbackRepository interface {
	// GetByMessage returns the feedback on a message, or nil when there is none.
	GetByMessage(ctx context.Context, tenantID uint64, messageID string) (*types.AnswerFeedback, error)
	Create(ctx context.Context, f *types.AnswerFeedback) error
	Update(ctx context.Context, f *types.AnswerFeedback) error
	ListBySession(ctx context.Context, tenantID uint64, sessionID string) ([]*types.AnswerFeedback, error)
	// ListByKnowledgeBase returns the feedback whose answer could search kbID, newest first.
	ListByKnowledgeBase(ctx context.Context, tenantID uint64, kbID string) ([]*types.AnswerFeedback, error)
	// GetInKnowledgeBase returns the feedback only when its answer could search kbID.
	GetInKnowledgeBase(ctx context.Context, tenantID uint64, kbID, id string) (*types.AnswerFeedback, error)
}

// AnswerFeedbackService rates answers in the chat and serves the KB feedback tab.
type AnswerFeedbackService interface {
	// Rate creates or replaces the caller's rating of an assistant message in their own session.
	Rate(ctx context.Context, sessionID, messageID string, in *types.AnswerFeedbackInput) (*types.AnswerFeedback, error)
	ListForSession(ctx context.Context, sessionID string) ([]*types.AnswerFeedback, error)
	ListForKnowledgeBase(ctx context.Context, kbID string) (*types.AnswerFeedbackList, error)
	// GetDetail adds the rated message, the turns before it and, when Langfuse is on, every chat model call.
	GetDetail(ctx context.Context, kbID, id string) (*types.AnswerFeedbackDetail, error)
	Triage(ctx context.Context, kbID, id string, in *types.AnswerFeedbackTriage) (*types.AnswerFeedback, error)
}
