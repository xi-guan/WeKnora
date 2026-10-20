package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// Feedback statuses and error types; the KB feedback tab and eval.py read the same values.
const (
	FeedbackStatusOpen    = "open"
	FeedbackStatusFixed   = "fixed"
	FeedbackStatusWontFix = "wont_fix"
)

// FeedbackErrorTypes are the kinds of bad answer the triage can record.
var FeedbackErrorTypes = []string{"no-search", "caved", "misread", "invented", "retrieval", "other"}

// FeedbackStatuses are the triage states of a feedback.
var FeedbackStatuses = []string{FeedbackStatusOpen, FeedbackStatusFixed, FeedbackStatusWontFix}

// AnswerFeedback is one user's rating of one assistant answer. It keeps its own
// copy of the turn so the KB feedback tab still works after the chat is deleted.
type AnswerFeedback struct {
	ID        string `json:"id"         gorm:"type:varchar(36);primaryKey"`
	TenantID  uint64 `json:"tenant_id"`
	UserID    string `json:"user_id"`
	SessionID string `json:"session_id"`
	MessageID string `json:"message_id"`
	AgentID   string `json:"agent_id"`
	// KnowledgeBaseIDs are the KBs the answer could search, from the message's execution context
	KnowledgeBaseIDs JSONStrings `json:"knowledge_base_ids" gorm:"type:jsonb"`
	// Rating is 1 (good) or -1 (bad)
	Rating         int    `json:"rating"`
	Comment        string `json:"comment"`
	ExpectedAnswer string `json:"expected_answer"`
	Question       string `json:"question"`
	// EarlierQuestions are the user turns before Question, oldest first, for replaying the conversation
	EarlierQuestions JSONStrings    `json:"earlier_questions" gorm:"type:jsonb"`
	Answer           string         `json:"answer"`
	ErrorType        string         `json:"error_type"`
	Status           string         `json:"status"`
	MustContain      JSONStrings    `json:"must_contain"      gorm:"type:jsonb"`
	MustNotContain   JSONStrings    `json:"must_not_contain"  gorm:"type:jsonb"`
	Regression       bool           `json:"regression"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `json:"-"                 gorm:"index"`
}

// TableName pins the table to the migration's name.
func (AnswerFeedback) TableName() string {
	return "answer_feedbacks"
}

// JSONStrings is a string list stored as a JSON array; nil is stored as [] so containment queries match.
type JSONStrings []string

// Value implements driver.Valuer.
func (s JSONStrings) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal([]string(s))
	return string(b), err
}

// Scan implements sql.Scanner; sqlite returns TEXT columns as string, postgres JSONB as []byte.
func (s *JSONStrings) Scan(value interface{}) error {
	switch v := value.(type) {
	case nil:
		*s = nil
		return nil
	case []byte:
		return json.Unmarshal(v, s)
	case string:
		return json.Unmarshal([]byte(v), s)
	default:
		return fmt.Errorf("JSONStrings: unsupported type %T", value)
	}
}

// AnswerFeedbackInput is what the user sends when rating an answer.
type AnswerFeedbackInput struct {
	Rating         int    `json:"rating"`
	Comment        string `json:"comment"`
	ExpectedAnswer string `json:"expected_answer"`
}

// AnswerFeedbackTriage holds the fields set from the KB feedback tab; nil fields stay unchanged.
type AnswerFeedbackTriage struct {
	ErrorType      *string   `json:"error_type"`
	Status         *string   `json:"status"`
	MustContain    *[]string `json:"must_contain"`
	MustNotContain *[]string `json:"must_not_contain"`
	Regression     *bool     `json:"regression"`
}

// AnswerFeedbackList is a KB's feedback, newest first, with counts for the tab header.
type AnswerFeedbackList struct {
	Items       []*AnswerFeedback `json:"items"`
	ByStatus    map[string]int    `json:"by_status"`
	ByErrorType map[string]int    `json:"by_error_type"`
}

// FeedbackTurn is one earlier message of the rated conversation.
type FeedbackTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// LangfuseModelCall is one chat model call of the rated answer as Langfuse recorded it.
type LangfuseModelCall struct {
	Name      string     `json:"name"`
	StartTime *time.Time `json:"start_time,omitempty"`
	// LatencySeconds is Langfuse's latency for the call
	LatencySeconds float64 `json:"latency_seconds"`
	// Input and Output are the raw JSON Langfuse stored: the full messages sent and the reply
	Input  string `json:"input"`
	Output string `json:"output"`
}

// AnswerFeedbackDetail is a feedback with the context the answer had.
type AnswerFeedbackDetail struct {
	Feedback *AnswerFeedback `json:"feedback"`
	// Message is the rated answer with its references and agent steps; nil when the chat was deleted
	Message *Message `json:"message"`
	// History is the conversation before the answer, oldest first
	History       []FeedbackTurn      `json:"history"`
	ModelCalls    []LangfuseModelCall `json:"model_calls"`
	LangfuseURL   string              `json:"langfuse_url,omitempty"`
	LangfuseError string              `json:"langfuse_error,omitempty"`
}
