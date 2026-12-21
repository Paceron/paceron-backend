package controllers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	return &aiassistant.SessionResponse{SessionID: "s1"}, nil
}

func (f *fakeAiAssistantService) SendMessage(ctx *gin.Context, userID int64, sessionID, text string) (*aiassistant.MessageResponse, error) {
	f.gotSID, f.gotText = sessionID, text
	if f.err != nil {
		return nil, f.err
	}
	return &aiassistant.MessageResponse{Status: "answered", Text: "ok", Thinking: []string{}}, nil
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
	assert.JSONEq(t, `{"session_id":"s1"}`, w.Body.String())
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
