package controllers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"simple-arq-golang/cmd/api/domains/aiassistant"
	"simple-arq-golang/cmd/api/utils"
)

type fakeAiAssistantService struct {
	err     error
	gotText string
	gotSID  string
}

func (f *fakeAiAssistantService) CreateSession(ctx *gin.Context, userID int64) (*aiassistant.SessionResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &aiassistant.SessionResponse{SessionID: "s1", Device: "cpu"}, nil
}

func (f *fakeAiAssistantService) SendMessage(ctx *gin.Context, userID int64, sessionID, text string) (*aiassistant.MessageResponse, error) {
	f.gotSID, f.gotText = sessionID, text
	if f.err != nil {
		return nil, f.err
	}
	return &aiassistant.MessageResponse{Status: "answered", Text: "ok", Thinking: []string{}}, nil
}

func (f *fakeAiAssistantService) ListConversations(ctx *gin.Context, userID int64) (*aiassistant.ConversationListResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &aiassistant.ConversationListResponse{Conversations: []aiassistant.ConversationSummary{
		{SessionID: "s1", Harness: "rag", Title: "hola", Status: "open", MessageCount: 1, UpdatedAt: time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC)},
	}}, nil
}

func (f *fakeAiAssistantService) GetConversation(ctx *gin.Context, userID int64, sessionID string) (*aiassistant.ConversationDetail, error) {
	f.gotSID = sessionID
	if f.err != nil {
		return nil, f.err
	}
	return &aiassistant.ConversationDetail{
		ConversationSummary: aiassistant.ConversationSummary{SessionID: sessionID, Harness: "sql", Status: "open"},
		Messages:            []aiassistant.ConversationMessage{{Role: "assistant", Text: "ok", Thinking: []string{"p"}}},
	}, nil
}

func aiRouter(svc *fakeAiAssistantService, auth bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if auth {
		r.Use(func(c *gin.Context) { c.Set(utils.AuthUserIDKey, int64(5)) })
	}
	ctrl := NewAiAssistantController(svc)
	r.POST("/api/v1/ai/sessions", ctrl.CreateSession)
	r.POST("/api/v1/ai/sessions/:id/messages", ctrl.SendMessage)
	r.GET("/api/v1/ai/sessions/:id", ctrl.GetConversation)
	r.GET("/api/v1/ai/conversations", ctrl.ListConversations)
	return r
}

func aiDo(r *gin.Engine, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestAiControllerCreaSesion(t *testing.T) {
	w := aiDo(aiRouter(&fakeAiAssistantService{}, true), "/api/v1/ai/sessions", "")
	assert.Equal(t, http.StatusCreated, w.Code)
	assert.JSONEq(t, `{"session_id":"s1","device":"cpu"}`, w.Body.String())
}

func TestAiControllerMandaMensaje(t *testing.T) {
	svc := &fakeAiAssistantService{}
	w := aiDo(aiRouter(svc, true), "/api/v1/ai/sessions/s1/messages", `{"text":"hola"}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"status":"answered","text":"ok","thinking":[]}`, w.Body.String())
	assert.Equal(t, "s1", svc.gotSID)
	assert.Equal(t, "hola", svc.gotText)
}

func TestAiControllerSinAuth(t *testing.T) {
	r := aiRouter(&fakeAiAssistantService{}, false)
	assert.Equal(t, http.StatusUnauthorized, aiDo(r, "/api/v1/ai/sessions", "").Code)
	assert.Equal(t, http.StatusUnauthorized, aiDo(r, "/api/v1/ai/sessions/s1/messages", `{"text":"x"}`).Code)
}

func TestAiControllerCuerpoInvalido(t *testing.T) {
	w := aiDo(aiRouter(&fakeAiAssistantService{}, true), "/api/v1/ai/sessions/s1/messages", `{}`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAiControllerErrores(t *testing.T) {
	svc := &fakeAiAssistantService{err: &aiassistant.Error{Status: 503, Code: "ai_unavailable", Message: "no"}}
	w := aiDo(aiRouter(svc, true), "/api/v1/ai/sessions", "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"ai_unavailable"`)

	svc.err = errors.New("boom")
	w = aiDo(aiRouter(svc, true), "/api/v1/ai/sessions/s1/messages", `{"text":"x"}`)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func aiGet(r *gin.Engine, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestAiControllerListaConversaciones(t *testing.T) {
	w := aiGet(aiRouter(&fakeAiAssistantService{}, true), "/api/v1/ai/conversations")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"conversations":[{"session_id":"s1","harness":"rag","title":"hola","status":"open",
		"message_count":1,"updated_at":"2026-12-21T03:00:00Z"}]}`, w.Body.String())
}

func TestAiControllerTraeConversacion(t *testing.T) {
	svc := &fakeAiAssistantService{}
	w := aiGet(aiRouter(svc, true), "/api/v1/ai/sessions/s9")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "s9", svc.gotSID)
	assert.Contains(t, w.Body.String(), `"messages":[{"role":"assistant","text":"ok","thinking":["p"]}]`)
	assert.Contains(t, w.Body.String(), `"harness":"sql"`)
}

func TestAiControllerHistorialErrores(t *testing.T) {
	noAuth := aiRouter(&fakeAiAssistantService{}, false)
	assert.Equal(t, http.StatusUnauthorized, aiGet(noAuth, "/api/v1/ai/conversations").Code)
	assert.Equal(t, http.StatusUnauthorized, aiGet(noAuth, "/api/v1/ai/sessions/s1").Code)

	notFound := aiRouter(&fakeAiAssistantService{err: &aiassistant.Error{Status: http.StatusNotFound, Code: "session_not_found", Message: "no"}}, true)
	assert.Equal(t, http.StatusNotFound, aiGet(notFound, "/api/v1/ai/sessions/s1").Code)

	broken := aiRouter(&fakeAiAssistantService{err: errors.New("db")}, true)
	assert.Equal(t, http.StatusInternalServerError, aiGet(broken, "/api/v1/ai/conversations").Code)
}
