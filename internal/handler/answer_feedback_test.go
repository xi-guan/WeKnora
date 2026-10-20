package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

type stubFeedbackService struct {
	interfaces.AnswerFeedbackService
	rate   func(ctx context.Context, sessionID, messageID string, in *types.AnswerFeedbackInput) (*types.AnswerFeedback, error)
	triage func(ctx context.Context, kbID, id string, in *types.AnswerFeedbackTriage) (*types.AnswerFeedback, error)
	gotKB  string
}

func (s *stubFeedbackService) Rate(
	ctx context.Context, sessionID, messageID string, in *types.AnswerFeedbackInput,
) (*types.AnswerFeedback, error) {
	return s.rate(ctx, sessionID, messageID, in)
}

func (s *stubFeedbackService) ListForKnowledgeBase(_ context.Context, kbID string) (*types.AnswerFeedbackList, error) {
	s.gotKB = kbID
	return &types.AnswerFeedbackList{Items: []*types.AnswerFeedback{}}, nil
}

func (s *stubFeedbackService) Triage(
	ctx context.Context, kbID, id string, in *types.AnswerFeedbackTriage,
) (*types.AnswerFeedback, error) {
	return s.triage(ctx, kbID, id, in)
}

func newFeedbackTestRouter(svc interfaces.AnswerFeedbackService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	h := NewAnswerFeedbackHandler(svc)
	r.PUT("/messages/:session_id/:id/feedback", h.Rate)
	r.GET("/knowledge-bases/:id/feedback", h.ListForKnowledgeBase)
	r.PATCH("/knowledge-bases/:id/feedback/:feedback_id", h.Triage)
	return r
}

func serveFeedback(r *gin.Engine, method, url, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestRateFeedbackStatusCodes(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		err  error
		want int
	}{
		{name: "rated", body: `{"rating":-1,"comment":"编的"}`, want: http.StatusOK},
		{name: "not json", body: `{`, want: http.StatusBadRequest},
		{name: "someone else's session", body: `{"rating":-1}`, err: apperrors.ErrSessionNotFound, want: http.StatusNotFound},
		{name: "rejected by the service", body: `{"rating":5}`, err: apperrors.NewBadRequestError("rating must be 1 or -1"), want: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got *types.AnswerFeedbackInput
			svc := &stubFeedbackService{rate: func(_ context.Context, sessionID, messageID string, in *types.AnswerFeedbackInput) (*types.AnswerFeedback, error) {
				require.Equal(t, "s-1", sessionID)
				require.Equal(t, "m-4", messageID)
				got = in
				return &types.AnswerFeedback{ID: "f-1"}, tc.err
			}}
			w := serveFeedback(newFeedbackTestRouter(svc), http.MethodPut, "/messages/s-1/m-4/feedback", tc.body)
			require.Equal(t, tc.want, w.Code, w.Body.String())
			if tc.want == http.StatusOK {
				require.Equal(t, "编的", got.Comment)
				require.Contains(t, w.Body.String(), `"id":"f-1"`)
			}
		})
	}
}

func TestFeedbackKnowledgeBaseRoutesPassTheKB(t *testing.T) {
	svc := &stubFeedbackService{triage: func(_ context.Context, kbID, id string, in *types.AnswerFeedbackTriage) (*types.AnswerFeedback, error) {
		require.Equal(t, "kb-1", kbID)
		require.Equal(t, "f-1", id)
		require.True(t, *in.Regression)
		return &types.AnswerFeedback{ID: id}, nil
	}}
	r := newFeedbackTestRouter(svc)

	w := serveFeedback(r, http.MethodGet, "/knowledge-bases/kb-1/feedback", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "kb-1", svc.gotKB)

	w = serveFeedback(r, http.MethodPatch, "/knowledge-bases/kb-1/feedback/f-1", `{"regression":true}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
}
