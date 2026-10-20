package router

import (
	"net/http"
	"testing"

	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

// rating rides the chat capability like the rest of a conversation; the KB tab
// shows other users' chats, so a scoped key never reaches it
func TestAnswerFeedbackRoutesDeclareAPIKeyPolicies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	g := &rbacGuards{}
	v1 := gin.New().Group("/api/v1")
	RegisterAnswerFeedbackRoutes(v1, &handler.AnswerFeedbackHandler{}, g)

	for _, tc := range []struct {
		method string
		path   string
		chat   bool
	}{
		{http.MethodPut, "/api/v1/messages/:session_id/:id/feedback", true},
		{http.MethodGet, "/api/v1/messages/:session_id/feedback", true},
		{http.MethodGet, "/api/v1/knowledge-bases/:id/feedback", false},
		{http.MethodGet, "/api/v1/knowledge-bases/:id/feedback/:feedback_id", false},
		{http.MethodPatch, "/api/v1/knowledge-bases/:id/feedback/:feedback_id", false},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			policy := mustLookupAPIKeyPolicy(t, g, tc.method, tc.path)
			if !policy.RequireFullAccess {
				t.Fatal("policy should require full access without a matching capability")
			}
			if got := policyHasCapability(policy, types.APIKeyCapabilityChat); got != tc.chat {
				t.Fatalf("chat capability = %v, want %v", got, tc.chat)
			}
			if !tc.chat && len(policy.Capabilities) > 0 {
				t.Fatalf("KB feedback routes take no capability, got %#v", policy.Capabilities)
			}
		})
	}
}
