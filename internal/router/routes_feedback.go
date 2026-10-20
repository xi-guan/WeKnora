package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/handler"
)

// RegisterAnswerFeedbackRoutes registers rating an answer and the per-KB feedback tab.
//
// Rating sits on the message routes: the service enforces that the caller
// owns the session, so it rides the chat capability like loading messages.
// The KB tab lists other users' questions and answers, so it takes the same
// owner-or-admin gate as the KB activity feed, and API keys need full access.
func RegisterAnswerFeedbackRoutes(r *gin.RouterGroup, feedbackHandler *handler.AnswerFeedbackHandler, g *rbacGuards) {
	if feedbackHandler == nil {
		return
	}
	chat := apiKeyChat(apiKeyFullAccess())
	g.apiKeyRoute(r, http.MethodPut, "/messages/:session_id/:id/feedback", chat, g.Viewer(), feedbackHandler.Rate)
	g.apiKeyRoute(r, http.MethodGet, "/messages/:session_id/feedback", chat, g.Viewer(), feedbackHandler.ListForSession)

	kb := g.apiKeyGroup(r.Group("/knowledge-bases/:id/feedback", g.OwnedKBOrAdmin()), apiKeyFullAccess())
	{
		kb.GET("", g.KBAccessRead("id"), feedbackHandler.ListForKnowledgeBase)
		kb.GET("/:feedback_id", g.KBAccessRead("id"), feedbackHandler.GetDetail)
		kb.PATCH("/:feedback_id", g.KBAccessWrite("id"), feedbackHandler.Triage)
	}
}
