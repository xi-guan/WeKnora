package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/WeKnora/internal/application/repository"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/tracing/langfuse"
	"github.com/Tencent/WeKnora/internal/types"
)

const (
	feedbackKB      = "kb-novel"
	feedbackOtherKB = "kb-swedish"
	feedbackTrace   = "3377a9563b5acd30f3f6a950fc28c597"
)

func feedbackCtx(userID string) context.Context {
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(1))
	return context.WithValue(ctx, types.UserIDContextKey, userID)
}

// newFeedbackFixture stores one session of user u-1: two turns, the second answer is the one rated.
func newFeedbackFixture(t *testing.T, langfuseHost string) (*answerFeedbackService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Session{}, &types.Message{}, &types.MessageArtifactRecord{}, &types.AnswerFeedback{}))
	// BeforeCreate on sessions and messages replaces the ids the test refers to
	fixed := db.Session(&gorm.Session{SkipHooks: true})
	require.NoError(t, fixed.Create(&types.Session{ID: "s-1", TenantID: 1, UserID: "u-1"}).Error)
	start := time.Now().Add(-time.Hour)
	for i, m := range []*types.Message{
		{ID: "m-1", Role: "user", Content: "武功排名"},
		{ID: "m-2", Role: "assistant", Content: "良玉榜……"},
		{ID: "m-3", Role: "user", Content: "那这里没有了道剑仙?"},
		{ID: "m-4", Role: "assistant", Content: "赵玉真与萧崇联手对抗雷家堡", AgentID: "builtin-smart-reasoning",
			ExecutionContext: types.MessageExecutionContext{
				KnowledgeBaseIDs:    []string{feedbackKB},
				LangfuseTraceparent: "00-" + feedbackTrace + "-df837a6eba1e54a7-01",
			}},
	} {
		m.SessionID, m.CreatedAt = "s-1", start.Add(time.Duration(i)*time.Minute)
		require.NoError(t, fixed.Create(m).Error)
	}
	svc := &answerFeedbackService{
		feedbackRepo: repository.NewAnswerFeedbackRepository(db),
		sessionRepo:  repository.NewSessionRepository(db),
		messageRepo:  repository.NewMessageRepository(db),
		langfuse: langfuse.Config{Enabled: langfuseHost != "", Host: langfuseHost,
			PublicKey: "pk-test", SecretKey: "sk-test"},
		httpClient: http.DefaultClient,
	}
	return svc, db
}

func TestRateCopiesTheTurnAndItsKnowledgeBases(t *testing.T) {
	svc, _ := newFeedbackFixture(t, "")
	ctx := feedbackCtx("u-1")

	f, err := svc.Rate(ctx, "s-1", "m-4", &types.AnswerFeedbackInput{Rating: -1, Comment: "萧崇是编的"})
	require.NoError(t, err)
	require.Equal(t, "那这里没有了道剑仙?", f.Question)
	require.Equal(t, types.JSONStrings{"武功排名"}, f.EarlierQuestions)
	require.Equal(t, "赵玉真与萧崇联手对抗雷家堡", f.Answer)
	require.Equal(t, types.JSONStrings{feedbackKB}, f.KnowledgeBaseIDs)
	require.Equal(t, "builtin-smart-reasoning", f.AgentID)
	require.Equal(t, types.FeedbackStatusOpen, f.Status)

	// rating again updates the same row and keeps the triage
	_, err = svc.Triage(ctx, feedbackKB, f.ID, &types.AnswerFeedbackTriage{Regression: ptr(true)})
	require.NoError(t, err)
	again, err := svc.Rate(ctx, "s-1", "m-4", &types.AnswerFeedbackInput{Rating: 1})
	require.NoError(t, err)
	require.Equal(t, f.ID, again.ID)
	require.Equal(t, 1, again.Rating)
	require.True(t, again.Regression)

	mine, err := svc.ListForSession(ctx, "s-1")
	require.NoError(t, err)
	require.Len(t, mine, 1)
}

func TestRateWithoutPickedKnowledgeBaseTakesThemFromTheSearches(t *testing.T) {
	svc, db := newFeedbackFixture(t, "")
	fixed := db.Session(&gorm.Session{SkipHooks: true})
	require.NoError(t, fixed.Create(&types.Session{ID: "s-2", TenantID: 1, UserID: "u-1"}).Error)
	searched := types.AgentSteps{{ToolCalls: []types.ToolCall{{Name: "search_knowledge", Result: &types.ToolResult{
		Data: map[string]interface{}{"results": []interface{}{map[string]interface{}{"knowledge_base_id": feedbackKB}}},
	}}}}}
	start := time.Now().Add(-time.Hour)
	for i, m := range []*types.Message{
		{ID: "n-1", Role: "user", Content: "全书的反面角色有哪些?"},
		{ID: "n-2", Role: "assistant", Content: "执伞鬼, 已死", AgentSteps: searched},
		{ID: "n-3", Role: "user", Content: "等等, 这个对吗?"},
		// the caved answer searched nothing, so only the earlier turn knows the KB
		{ID: "n-4", Role: "assistant", Content: "伞仙姬千凡"},
		{ID: "n-5", Role: "user", Content: "瑞典那边呢?"},
		{ID: "n-6", Role: "assistant", Content: "1177", KnowledgeReferences: types.References{{KnowledgeBaseID: feedbackOtherKB}}},
	} {
		m.SessionID, m.CreatedAt = "s-2", start.Add(time.Duration(i)*time.Minute)
		require.NoError(t, fixed.Create(m).Error)
	}
	ctx := feedbackCtx("u-1")

	caved, err := svc.Rate(ctx, "s-2", "n-4", &types.AnswerFeedbackInput{Rating: -1})
	require.NoError(t, err)
	require.Equal(t, types.JSONStrings{feedbackKB}, caved.KnowledgeBaseIDs)

	quick, err := svc.Rate(ctx, "s-2", "n-6", &types.AnswerFeedbackInput{Rating: -1})
	require.NoError(t, err)
	require.Equal(t, types.JSONStrings{feedbackKB, feedbackOtherKB}, quick.KnowledgeBaseIDs)
}

func TestRateRejects(t *testing.T) {
	svc, _ := newFeedbackFixture(t, "")
	for _, tc := range []struct {
		name          string
		user, message string
		in            *types.AnswerFeedbackInput
		wantNotFound  bool
	}{
		{name: "another user's session", user: "u-2", message: "m-4", in: &types.AnswerFeedbackInput{Rating: -1}, wantNotFound: true},
		{name: "a user message", user: "u-1", message: "m-3", in: &types.AnswerFeedbackInput{Rating: -1}},
		{name: "a rating other than 1 or -1", user: "u-1", message: "m-4", in: &types.AnswerFeedbackInput{Rating: 5}},
		{name: "an over-long comment", user: "u-1", message: "m-4",
			in: &types.AnswerFeedbackInput{Rating: -1, Comment: strings.Repeat("错", maxFeedbackTextRunes+1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Rate(feedbackCtx(tc.user), "s-1", tc.message, tc.in)
			require.Error(t, err)
			if tc.wantNotFound {
				require.ErrorIs(t, err, apperrors.ErrSessionNotFound)
				return
			}
			appErr, ok := apperrors.IsAppError(err)
			require.True(t, ok, "want a 400, got %v", err)
			require.Equal(t, http.StatusBadRequest, appErr.HTTPCode)
		})
	}
}

func TestKnowledgeBaseSeesOnlyItsOwnFeedback(t *testing.T) {
	svc, _ := newFeedbackFixture(t, "")
	ctx := feedbackCtx("u-1")
	f, err := svc.Rate(ctx, "s-1", "m-4", &types.AnswerFeedbackInput{Rating: -1})
	require.NoError(t, err)
	_, err = svc.Triage(ctx, feedbackKB, f.ID, &types.AnswerFeedbackTriage{ErrorType: ptr("invented")})
	require.NoError(t, err)

	list, err := svc.ListForKnowledgeBase(ctx, feedbackKB)
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	require.Equal(t, 1, list.ByStatus[types.FeedbackStatusOpen])
	require.Equal(t, 1, list.ByErrorType["invented"])

	other, err := svc.ListForKnowledgeBase(ctx, feedbackOtherKB)
	require.NoError(t, err)
	require.Empty(t, other.Items)
	_, err = svc.GetDetail(ctx, feedbackOtherKB, f.ID)
	require.Error(t, err, "a feedback is reachable only through a KB the answer searched")
	_, err = svc.Triage(ctx, feedbackOtherKB, f.ID, &types.AnswerFeedbackTriage{Status: ptr(types.FeedbackStatusFixed)})
	require.Error(t, err)
}

func TestTriageRejectsUnknownValues(t *testing.T) {
	svc, _ := newFeedbackFixture(t, "")
	ctx := feedbackCtx("u-1")
	f, err := svc.Rate(ctx, "s-1", "m-4", &types.AnswerFeedbackInput{Rating: -1})
	require.NoError(t, err)
	for _, in := range []*types.AnswerFeedbackTriage{
		{Status: ptr("done")},
		{ErrorType: ptr("bad")},
		{MustNotContain: &[]string{strings.Repeat("词", maxFeedbackWordRunes+1)}},
	} {
		_, err := svc.Triage(ctx, feedbackKB, f.ID, in)
		appErr, ok := apperrors.IsAppError(err)
		require.True(t, ok, "want a 400, got %v", err)
		require.Equal(t, http.StatusBadRequest, appErr.HTTPCode)
	}
}

func TestDetailShowsTheTurnAndEveryModelCall(t *testing.T) {
	var gotQuery, gotUser string
	lf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		gotUser, _, _ = r.BasicAuth()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{"type":"GENERATION","name":"embedding.embed","traceId":"t","projectId":"p-1","input":"x","output":"y"},
			{"type":"GENERATION","name":"chat.completion.stream","traceId":"t","projectId":"p-1",
			 "startTime":"2026-10-06T09:11:47Z","latency":7.5,
			 "input":"[{\"role\":\"system\",\"content\":\"You are WeKnora\"}]","output":"赵玉真……"},
			{"type":"SPAN","name":"agent.execute","traceId":"t","projectId":"p-1"}]}`))
	}))
	defer lf.Close()
	svc, _ := newFeedbackFixture(t, lf.URL)
	ctx := feedbackCtx("u-1")
	f, err := svc.Rate(ctx, "s-1", "m-4", &types.AnswerFeedbackInput{Rating: -1})
	require.NoError(t, err)

	d, err := svc.GetDetail(ctx, feedbackKB, f.ID)
	require.NoError(t, err)
	require.NotNil(t, d.Message)
	require.Equal(t, "m-4", d.Message.ID)
	require.Len(t, d.History, 3)
	require.Equal(t, "武功排名", d.History[0].Content)
	require.Contains(t, gotQuery, "traceId="+feedbackTrace)
	require.Equal(t, "pk-test", gotUser)
	require.Len(t, d.ModelCalls, 1, "only chat model calls, not embeddings or spans")
	require.Equal(t, "chat.completion.stream", d.ModelCalls[0].Name)
	require.Contains(t, d.ModelCalls[0].Input, "You are WeKnora")
	require.Equal(t, lf.URL+"/project/p-1/traces/"+feedbackTrace, d.LangfuseURL)
	require.Empty(t, d.LangfuseError)
}

// the tab must keep working when Langfuse is off or the chat was deleted
func TestDetailWithoutLangfuseOrMessage(t *testing.T) {
	svc, db := newFeedbackFixture(t, "")
	ctx := feedbackCtx("u-1")
	f, err := svc.Rate(ctx, "s-1", "m-4", &types.AnswerFeedbackInput{Rating: -1})
	require.NoError(t, err)
	require.NoError(t, db.Where("session_id = ?", "s-1").Delete(&types.Message{}).Error)

	d, err := svc.GetDetail(ctx, feedbackKB, f.ID)
	require.NoError(t, err)
	require.Nil(t, d.Message)
	require.Empty(t, d.ModelCalls)
	require.Equal(t, "赵玉真与萧崇联手对抗雷家堡", d.Feedback.Answer)
}
