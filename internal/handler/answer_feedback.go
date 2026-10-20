package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// AnswerFeedbackHandler serves rating answers in the chat and the KB feedback tab.
type AnswerFeedbackHandler struct {
	service interfaces.AnswerFeedbackService
}

func NewAnswerFeedbackHandler(service interfaces.AnswerFeedbackService) *AnswerFeedbackHandler {
	return &AnswerFeedbackHandler{service: service}
}

// Rate godoc
// @Summary      评价一条回答
// @Description  对自己会话中的助手消息点赞或点踩, 再次评价会覆盖上一次; 同时保存问题和回答的副本
// @Tags         回答反馈
// @Accept       json
// @Produce      json
// @Param        session_id  path  string                     true  "会话 ID"
// @Param        id          path  string                     true  "助手消息 ID"
// @Param        request     body  types.AnswerFeedbackInput  true  "评价"
// @Success      200  {object}  map[string]interface{}
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /messages/{session_id}/{id}/feedback [put]
func (h *AnswerFeedbackHandler) Rate(c *gin.Context) {
	var in types.AnswerFeedbackInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.Error(apperrors.NewBadRequestError("invalid request body"))
		return
	}
	f, err := h.service.Rate(c.Request.Context(), c.Param("session_id"), c.Param("id"), &in)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": f})
}

// ListForSession godoc
// @Summary      获取会话中的回答评价
// @Tags         回答反馈
// @Produce      json
// @Param        session_id  path  string  true  "会话 ID"
// @Success      200  {object}  map[string]interface{}
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /messages/{session_id}/feedback [get]
func (h *AnswerFeedbackHandler) ListForSession(c *gin.Context) {
	list, err := h.service.ListForSession(c.Request.Context(), c.Param("session_id"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": list})
}

// ListForKnowledgeBase godoc
// @Summary      获取知识库的回答反馈
// @Description  列出检索范围包含该知识库的回答评价 (仅本租户), 附按状态和错误类型的计数
// @Tags         回答反馈
// @Produce      json
// @Param        id  path  string  true  "知识库 ID"
// @Success      200  {object}  map[string]interface{}
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /knowledge-bases/{id}/feedback [get]
func (h *AnswerFeedbackHandler) ListForKnowledgeBase(c *gin.Context) {
	list, err := h.service.ListForKnowledgeBase(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": list})
}

// GetDetail godoc
// @Summary      获取一条回答反馈的上下文
// @Description  返回回答、引用和工具调用、之前的对话; Langfuse 开启时还返回每次模型调用的完整输入输出
// @Tags         回答反馈
// @Produce      json
// @Param        id           path  string  true  "知识库 ID"
// @Param        feedback_id  path  string  true  "反馈 ID"
// @Success      200  {object}  map[string]interface{}
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /knowledge-bases/{id}/feedback/{feedback_id} [get]
func (h *AnswerFeedbackHandler) GetDetail(c *gin.Context) {
	d, err := h.service.GetDetail(c.Request.Context(), c.Param("id"), c.Param("feedback_id"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": d})
}

// Triage godoc
// @Summary      归类一条回答反馈
// @Description  设置错误类型、状态、必须出现和不许出现的词、是否作为回归题; 未传的字段不变
// @Tags         回答反馈
// @Accept       json
// @Produce      json
// @Param        id           path  string                      true  "知识库 ID"
// @Param        feedback_id  path  string                      true  "反馈 ID"
// @Param        request      body  types.AnswerFeedbackTriage  true  "归类"
// @Success      200  {object}  map[string]interface{}
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /knowledge-bases/{id}/feedback/{feedback_id} [patch]
func (h *AnswerFeedbackHandler) Triage(c *gin.Context) {
	var in types.AnswerFeedbackTriage
	if err := c.ShouldBindJSON(&in); err != nil {
		c.Error(apperrors.NewBadRequestError("invalid request body"))
		return
	}
	f, err := h.service.Triage(c.Request.Context(), c.Param("id"), c.Param("feedback_id"), &in)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": f})
}

func (h *AnswerFeedbackHandler) writeError(c *gin.Context, err error) {
	if _, ok := apperrors.IsAppError(err); ok {
		c.Error(err)
		return
	}
	// ErrSessionNotFound is a bare errors.New, so it needs its own branch to be a 404
	if errors.Is(err, apperrors.ErrSessionNotFound) {
		c.Error(apperrors.NewNotFoundError("session not found"))
		return
	}
	logger.Error(c.Request.Context(), "answer feedback operation failed", err)
	c.Error(apperrors.NewInternalServerError("answer feedback operation failed"))
}
