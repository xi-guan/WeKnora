package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/tracing/langfuse"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

const (
	maxFeedbackTextRunes = 4000
	maxFeedbackWordRunes = 100
	maxFeedbackWords     = 30
	// a long agent turn has a few dozen generations; the full prompts make the body large
	maxLangfuseBodyBytes = 32 << 20
)

type answerFeedbackService struct {
	feedbackRepo interfaces.AnswerFeedbackRepository
	sessionRepo  interfaces.SessionRepository
	messageRepo  interfaces.MessageRepository
	langfuse     langfuse.Config
	httpClient   *http.Client
}

// NewAnswerFeedbackService reads the Langfuse keys from the same environment as the trace exporter.
func NewAnswerFeedbackService(
	feedbackRepo interfaces.AnswerFeedbackRepository,
	sessionRepo interfaces.SessionRepository,
	messageRepo interfaces.MessageRepository,
) interfaces.AnswerFeedbackService {
	cfg := langfuse.LoadConfigFromEnv()
	return &answerFeedbackService{
		feedbackRepo: feedbackRepo,
		sessionRepo:  sessionRepo,
		messageRepo:  messageRepo,
		langfuse:     cfg,
		httpClient:   &http.Client{Timeout: cfg.RequestTimeout},
	}
}

func (s *answerFeedbackService) Rate(
	ctx context.Context, sessionID, messageID string, in *types.AnswerFeedbackInput,
) (*types.AnswerFeedback, error) {
	if in.Rating != 1 && in.Rating != -1 {
		return nil, apperrors.NewBadRequestError("rating must be 1 or -1")
	}
	if utf8.RuneCountInString(in.Comment) > maxFeedbackTextRunes ||
		utf8.RuneCountInString(in.ExpectedAnswer) > maxFeedbackTextRunes {
		return nil, apperrors.NewBadRequestError(
			fmt.Sprintf("comment and expected answer are limited to %d characters", maxFeedbackTextRunes))
	}
	tenantID := types.MustTenantIDFromContext(ctx)
	if _, err := s.sessionRepo.Get(ctx, tenantID, sessionUserIDForLookup(ctx), sessionID); err != nil {
		return nil, err
	}
	msg, err := s.messageRepo.GetMessage(ctx, sessionID, messageID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NewNotFoundError("message not found")
	}
	if err != nil {
		return nil, err
	}
	if msg.Role != "assistant" {
		return nil, apperrors.NewBadRequestError("only answers can be rated")
	}

	f, err := s.feedbackRepo.GetByMessage(ctx, tenantID, messageID)
	if err != nil {
		return nil, err
	}
	isNew := f == nil
	if isNew {
		earlier, err := s.messageRepo.ListMessagesBySessionUpTo(ctx, sessionID, msg.CreatedAt, msg.ID)
		if err != nil {
			return nil, err
		}
		userID, _ := types.UserIDFromContext(ctx)
		f = &types.AnswerFeedback{
			ID:               uuid.NewString(),
			TenantID:         tenantID,
			UserID:           userID,
			SessionID:        sessionID,
			MessageID:        messageID,
			AgentID:          msg.AgentID,
			KnowledgeBaseIDs: msg.ExecutionContext.KnowledgeBaseIDs,
			Answer:           msg.Content,
			Status:           types.FeedbackStatusOpen,
		}
		f.Question, f.EarlierQuestions = splitQuestions(earlier)
		if len(f.KnowledgeBaseIDs) == 0 {
			// with no KB picked the agent searches them all; this and earlier turns show which one the chat is about
			f.KnowledgeBaseIDs = searchedKnowledgeBases(append(earlier, msg))
		}
	}
	f.Rating, f.Comment, f.ExpectedAnswer = in.Rating, in.Comment, in.ExpectedAnswer
	if isNew {
		err = s.feedbackRepo.Create(ctx, f)
	} else {
		err = s.feedbackRepo.Update(ctx, f)
	}
	if err != nil {
		return nil, err
	}
	return f, nil
}

// splitQuestions returns the question the answer replied to and the user turns before it.
func splitQuestions(earlier []*types.Message) (string, types.JSONStrings) {
	var questions types.JSONStrings
	for _, m := range earlier {
		if m.Role == "user" {
			questions = append(questions, m.Content)
		}
	}
	if len(questions) == 0 {
		return "", nil
	}
	return questions[len(questions)-1], questions[:len(questions)-1]
}

// searchedKnowledgeBases returns the KBs the messages were scoped to or got search results from, first seen first.
func searchedKnowledgeBases(msgs []*types.Message) types.JSONStrings {
	var ids types.JSONStrings
	add := func(id string) {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, m := range msgs {
		for _, id := range m.ExecutionContext.KnowledgeBaseIDs {
			add(id)
		}
		for _, r := range m.KnowledgeReferences {
			if r != nil {
				add(r.KnowledgeBaseID)
			}
		}
		for _, step := range m.AgentSteps {
			for _, call := range step.ToolCalls {
				if call.Result == nil {
					continue
				}
				// loaded from the DB the results are decoded JSON, not []*types.SearchResult
				raw, _ := json.Marshal(call.Result.Data["results"])
				var hits []struct {
					KnowledgeBaseID string `json:"knowledge_base_id"`
				}
				_ = json.Unmarshal(raw, &hits)
				for _, h := range hits {
					add(h.KnowledgeBaseID)
				}
			}
		}
	}
	return ids
}

func (s *answerFeedbackService) ListForSession(ctx context.Context, sessionID string) ([]*types.AnswerFeedback, error) {
	tenantID := types.MustTenantIDFromContext(ctx)
	if _, err := s.sessionRepo.Get(ctx, tenantID, sessionUserIDForLookup(ctx), sessionID); err != nil {
		return nil, err
	}
	return s.feedbackRepo.ListBySession(ctx, tenantID, sessionID)
}

// callerTenant is the caller's own tenant; the KB guard swaps the context tenant to the owner's for a shared KB.
func callerTenant(ctx context.Context) uint64 {
	return types.CallerFromContext(ctx).TenantID
}

func (s *answerFeedbackService) ListForKnowledgeBase(ctx context.Context, kbID string) (*types.AnswerFeedbackList, error) {
	items, err := s.feedbackRepo.ListByKnowledgeBase(ctx, callerTenant(ctx), kbID)
	if err != nil {
		return nil, err
	}
	list := &types.AnswerFeedbackList{Items: items, ByStatus: map[string]int{}, ByErrorType: map[string]int{}}
	for _, f := range items {
		list.ByStatus[f.Status]++
		if f.ErrorType != "" {
			list.ByErrorType[f.ErrorType]++
		}
	}
	return list, nil
}

func (s *answerFeedbackService) getInKnowledgeBase(ctx context.Context, kbID, id string) (*types.AnswerFeedback, error) {
	f, err := s.feedbackRepo.GetInKnowledgeBase(ctx, callerTenant(ctx), kbID, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NewNotFoundError("feedback not found")
	}
	return f, err
}

func (s *answerFeedbackService) GetDetail(ctx context.Context, kbID, id string) (*types.AnswerFeedbackDetail, error) {
	f, err := s.getInKnowledgeBase(ctx, kbID, id)
	if err != nil {
		return nil, err
	}
	d := &types.AnswerFeedbackDetail{Feedback: f, History: []types.FeedbackTurn{}, ModelCalls: []types.LangfuseModelCall{}}
	msg, err := s.messageRepo.GetMessage(ctx, f.SessionID, f.MessageID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	d.Message = msg
	earlier, err := s.messageRepo.ListMessagesBySessionUpTo(ctx, f.SessionID, msg.CreatedAt, msg.ID)
	if err != nil {
		return nil, err
	}
	for _, m := range earlier {
		d.History = append(d.History, types.FeedbackTurn{Role: m.Role, Content: m.Content})
	}
	s.addModelCalls(ctx, d, msg.ExecutionContext.LangfuseTraceparent)
	return d, nil
}

// addModelCalls fetches the answer's chat model calls; a Langfuse failure only fills LangfuseError.
func (s *answerFeedbackService) addModelCalls(ctx context.Context, d *types.AnswerFeedbackDetail, traceparent string) {
	parts := strings.Split(traceparent, "-")
	if !s.langfuse.Enabled || len(parts) != 4 || parts[1] == "" {
		return
	}
	traceID := parts[1]
	host := strings.TrimRight(s.langfuse.Host, "/")
	query := url.Values{"traceId": {traceID}, "type": {"GENERATION"}, "fields": {"core,basic,io"}, "limit": {"100"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, host+"/api/public/v2/observations?"+query.Encode(), nil)
	if err != nil {
		d.LangfuseError = err.Error()
		return
	}
	req.SetBasicAuth(s.langfuse.PublicKey, s.langfuse.SecretKey)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		d.LangfuseError = err.Error()
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		d.LangfuseError = "Langfuse answered " + resp.Status
		return
	}
	var body struct {
		Data []struct {
			Type      string          `json:"type"`
			Name      string          `json:"name"`
			ProjectID string          `json:"projectId"`
			StartTime *time.Time      `json:"startTime"`
			Latency   float64         `json:"latency"`
			Input     json.RawMessage `json:"input"`
			Output    json.RawMessage `json:"output"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxLangfuseBodyBytes)).Decode(&body); err != nil {
		d.LangfuseError = "cannot read the Langfuse answer: " + err.Error()
		return
	}
	for _, o := range body.Data {
		if d.LangfuseURL == "" && o.ProjectID != "" {
			d.LangfuseURL = host + "/project/" + o.ProjectID + "/traces/" + traceID
		}
		// embeddings and rerank are generations too, but carry no prompt
		if o.Type != "GENERATION" || !strings.HasPrefix(o.Name, "chat.") {
			continue
		}
		d.ModelCalls = append(d.ModelCalls, types.LangfuseModelCall{
			Name: o.Name, StartTime: o.StartTime, LatencySeconds: o.Latency,
			Input: rawJSONText(o.Input), Output: rawJSONText(o.Output),
		})
	}
	sort.SliceStable(d.ModelCalls, func(i, j int) bool {
		a, b := d.ModelCalls[i].StartTime, d.ModelCalls[j].StartTime
		return a != nil && b != nil && a.Before(*b)
	})
}

// rawJSONText unwraps Langfuse's JSON-encoded string fields and keeps anything else as raw JSON.
func rawJSONText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	if string(raw) == "null" {
		return ""
	}
	return string(raw)
}

func (s *answerFeedbackService) Triage(
	ctx context.Context, kbID, id string, in *types.AnswerFeedbackTriage,
) (*types.AnswerFeedback, error) {
	if in.Status != nil && !slices.Contains(types.FeedbackStatuses, *in.Status) {
		return nil, apperrors.NewBadRequestError("unknown status " + *in.Status)
	}
	if in.ErrorType != nil && *in.ErrorType != "" && !slices.Contains(types.FeedbackErrorTypes, *in.ErrorType) {
		return nil, apperrors.NewBadRequestError("unknown error type " + *in.ErrorType)
	}
	mustContain, err := cleanFeedbackWords(in.MustContain)
	if err != nil {
		return nil, err
	}
	mustNotContain, err := cleanFeedbackWords(in.MustNotContain)
	if err != nil {
		return nil, err
	}
	f, err := s.getInKnowledgeBase(ctx, kbID, id)
	if err != nil {
		return nil, err
	}
	if in.Status != nil {
		f.Status = *in.Status
	}
	if in.ErrorType != nil {
		f.ErrorType = *in.ErrorType
	}
	if in.MustContain != nil {
		f.MustContain = mustContain
	}
	if in.MustNotContain != nil {
		f.MustNotContain = mustNotContain
	}
	if in.Regression != nil {
		f.Regression = *in.Regression
	}
	if err := s.feedbackRepo.Update(ctx, f); err != nil {
		return nil, err
	}
	return f, nil
}

// cleanFeedbackWords trims the words eval.py will look for and drops empty ones.
func cleanFeedbackWords(words *[]string) (types.JSONStrings, error) {
	if words == nil {
		return nil, nil
	}
	if len(*words) > maxFeedbackWords {
		return nil, apperrors.NewBadRequestError(fmt.Sprintf("at most %d words", maxFeedbackWords))
	}
	out := types.JSONStrings{}
	for _, w := range *words {
		w = strings.TrimSpace(w)
		if utf8.RuneCountInString(w) > maxFeedbackWordRunes {
			return nil, apperrors.NewBadRequestError(fmt.Sprintf("a word is limited to %d characters", maxFeedbackWordRunes))
		}
		if w != "" {
			out = append(out, w)
		}
	}
	return out, nil
}
