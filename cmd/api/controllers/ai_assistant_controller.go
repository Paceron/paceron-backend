package controllers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/aiassistant"
	"simple-arq-golang/cmd/api/domains/apierror"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// AiAssistantControllerInterface expone el chat del entrenador con el asistente de IA.
type AiAssistantControllerInterface interface {
	CreateSession(c *gin.Context)
	SendMessage(c *gin.Context)
	ListConversations(c *gin.Context)
	GetConversation(c *gin.Context)
}

type aiAssistantController struct {
	service services.AiAssistantServiceInterface
}

func NewAiAssistantController(svc services.AiAssistantServiceInterface) AiAssistantControllerInterface {
	return &aiAssistantController{service: svc}
}

// CreateSession godoc
// @Summary      Start an AI assistant conversation
// @Description  Opens a chat session with the AI assistant (trainers only).
// @Tags         ai-assistant
// @Produce      json
// @Success      201  {object}  aiassistant.SessionResponse
// @Failure      401  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      503  {object}  apierror.APIError
// @Router       /api/v1/ai/sessions [post]
func (c *aiAssistantController) CreateSession(ctx *gin.Context) {
	userID, ok := utils.GetAuthUserID(ctx)
	if !ok || userID == 0 {
		writeAiError(ctx, &aiassistant.Error{Status: http.StatusUnauthorized, Code: "Unauthorized", Message: "no autenticado"})
		return
	}
	resp, err := c.service.CreateSession(ctx, userID)
	if err != nil {
		writeAiError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, resp)
}

// SendMessage godoc
// @Summary      Send a message to the AI assistant
// @Description  Sends the trainer's message and returns the answer with the model's thinking steps.
// @Tags         ai-assistant
// @Accept       json
// @Produce      json
// @Param        id    path      string                          true  "Session ID"
// @Param        body  body      aiassistant.SendMessageRequest  true  "Message"
// @Success      200   {object}  aiassistant.MessageResponse
// @Failure      400   {object}  apierror.APIError
// @Failure      404   {object}  apierror.APIError
// @Failure      409   {object}  apierror.APIError
// @Failure      503   {object}  apierror.APIError
// @Router       /api/v1/ai/sessions/{id}/messages [post]
func (c *aiAssistantController) SendMessage(ctx *gin.Context) {
	userID, ok := utils.GetAuthUserID(ctx)
	if !ok || userID == 0 {
		writeAiError(ctx, &aiassistant.Error{Status: http.StatusUnauthorized, Code: "Unauthorized", Message: "no autenticado"})
		return
	}
	var req aiassistant.SendMessageRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeAiError(ctx, &aiassistant.Error{Status: http.StatusBadRequest, Code: "invalid_text", Message: "Falta el texto del mensaje."})
		return
	}
	resp, err := c.service.SendMessage(ctx, userID, ctx.Param("id"), req.Text)
	if err != nil {
		writeAiError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, resp)
}

// ListConversations godoc
// @Summary      List AI assistant conversations
// @Description  The caller's conversations with the AI assistant, most recent first. harness is the conversation type (rag, sql, exercises).
// @Tags         ai-assistant
// @Produce      json
// @Success      200  {object}  aiassistant.ConversationListResponse
// @Failure      401  {object}  apierror.APIError
// @Router       /api/v1/ai/conversations [get]
func (c *aiAssistantController) ListConversations(ctx *gin.Context) {
	userID, ok := utils.GetAuthUserID(ctx)
	if !ok || userID == 0 {
		writeAiError(ctx, &aiassistant.Error{Status: http.StatusUnauthorized, Code: "Unauthorized", Message: "no autenticado"})
		return
	}
	resp, err := c.service.ListConversations(ctx, userID)
	if err != nil {
		writeAiError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, resp)
}

// GetConversation godoc
// @Summary      Get an AI assistant conversation
// @Description  One of the caller's conversations with its messages (answers include the model's thinking), to reopen it.
// @Tags         ai-assistant
// @Produce      json
// @Param        id   path      string  true  "Session ID"
// @Success      200  {object}  aiassistant.ConversationDetail
// @Failure      401  {object}  apierror.APIError
// @Failure      404  {object}  apierror.APIError
// @Failure      503  {object}  apierror.APIError
// @Router       /api/v1/ai/sessions/{id} [get]
func (c *aiAssistantController) GetConversation(ctx *gin.Context) {
	userID, ok := utils.GetAuthUserID(ctx)
	if !ok || userID == 0 {
		writeAiError(ctx, &aiassistant.Error{Status: http.StatusUnauthorized, Code: "Unauthorized", Message: "no autenticado"})
		return
	}
	resp, err := c.service.GetConversation(ctx, userID, ctx.Param("id"))
	if err != nil {
		writeAiError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, resp)
}

func writeAiError(ctx *gin.Context, err error) {
	var e *aiassistant.Error
	if !errors.As(err, &e) {
		e = &aiassistant.Error{Status: http.StatusInternalServerError, Code: "internal", Message: err.Error()}
	}
	ctx.JSON(e.Status, apierror.APIError{StatusCode: e.Status, Code: e.Code, Message: e.Message})
}
