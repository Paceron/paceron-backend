package controllers

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"simple-arq-golang/cmd/api/domains/tos"
)

type mockTosService struct {
	publishVersionFn     func(ctx *gin.Context, actorID int64, req tos.PublishVersionRequest) (*tos.VersionWithStats, error)
	listVersionsFn       func(ctx *gin.Context, actorID int64) (*tos.ListVersionsResponse, error)
	getAcceptanceStatsFn func(ctx *gin.Context, actorID int64, versionID int64) (*tos.AcceptanceStatsResponse, error)
	getCurrentFn         func(ctx *gin.Context, userID int64) (*tos.CurrentResponse, error)
	acceptFn             func(ctx *gin.Context, userID int64, versionID int64) error
}

func (m *mockTosService) PublishVersion(ctx *gin.Context, actorID int64, req tos.PublishVersionRequest) (*tos.VersionWithStats, error) {
	if m.publishVersionFn != nil {
		return m.publishVersionFn(ctx, actorID, req)
	}
	return &tos.VersionWithStats{}, nil
}

func (m *mockTosService) ListVersions(ctx *gin.Context, actorID int64) (*tos.ListVersionsResponse, error) {
	if m.listVersionsFn != nil {
		return m.listVersionsFn(ctx, actorID)
	}
	return &tos.ListVersionsResponse{}, nil
}

func (m *mockTosService) GetAcceptanceStats(ctx *gin.Context, actorID int64, versionID int64) (*tos.AcceptanceStatsResponse, error) {
	if m.getAcceptanceStatsFn != nil {
		return m.getAcceptanceStatsFn(ctx, actorID, versionID)
	}
	return &tos.AcceptanceStatsResponse{}, nil
}

func (m *mockTosService) GetCurrent(ctx *gin.Context, userID int64) (*tos.CurrentResponse, error) {
	if m.getCurrentFn != nil {
		return m.getCurrentFn(ctx, userID)
	}
	return &tos.CurrentResponse{}, nil
}

func (m *mockTosService) Accept(ctx *gin.Context, userID int64, versionID int64) error {
	if m.acceptFn != nil {
		return m.acceptFn(ctx, userID, versionID)
	}
	return nil
}

func TestTosController_PublishVersion_Success(t *testing.T) {
	mockSvc := &mockTosService{
		publishVersionFn: func(ctx *gin.Context, actorID int64, req tos.PublishVersionRequest) (*tos.VersionWithStats, error) {
			assert.Equal(t, int64(1), actorID)
			assert.Equal(t, "v1", req.VersionLabel)
			return &tos.VersionWithStats{Version: tos.Version{ID: 1, VersionLabel: "v1"}}, nil
		},
	}
	controller := NewTosController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	body := bytes.NewBufferString(`{"version_label":"v1","content":"contenido"}`)
	c.Request, _ = http.NewRequest(http.MethodPost, "/admin/tos-versions", body)
	c.Request.Header.Set("Content-Type", "application/json")
	setAuthUserID(c, 1)

	controller.PublishVersion(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestTosController_PublishVersion_InvalidBody(t *testing.T) {
	controller := NewTosController(&mockTosService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/admin/tos-versions", bytes.NewBufferString(`not json`))
	c.Request.Header.Set("Content-Type", "application/json")
	setAuthUserID(c, 1)

	controller.PublishVersion(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestTosController_PublishVersion_NotAdmin(t *testing.T) {
	mockSvc := &mockTosService{
		publishVersionFn: func(ctx *gin.Context, actorID int64, req tos.PublishVersionRequest) (*tos.VersionWithStats, error) {
			return nil, errors.New("no sos administrador de la plataforma")
		},
	}
	controller := NewTosController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	body := bytes.NewBufferString(`{"version_label":"v1","content":"contenido"}`)
	c.Request, _ = http.NewRequest(http.MethodPost, "/admin/tos-versions", body)
	c.Request.Header.Set("Content-Type", "application/json")
	setAuthUserID(c, 1)

	controller.PublishVersion(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestTosController_ListVersions_Success(t *testing.T) {
	controller := NewTosController(&mockTosService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/tos-versions", nil)
	setAuthUserID(c, 1)

	controller.ListVersions(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestTosController_GetAcceptanceStats_InvalidID(t *testing.T) {
	controller := NewTosController(&mockTosService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/tos-versions/abc/acceptance-stats", nil)
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}
	setAuthUserID(c, 1)

	controller.GetAcceptanceStats(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestTosController_GetAcceptanceStats_Success(t *testing.T) {
	mockSvc := &mockTosService{
		getAcceptanceStatsFn: func(ctx *gin.Context, actorID int64, versionID int64) (*tos.AcceptanceStatsResponse, error) {
			assert.Equal(t, int64(2), versionID)
			return &tos.AcceptanceStatsResponse{VersionID: versionID}, nil
		},
	}
	controller := NewTosController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/tos-versions/2/acceptance-stats", nil)
	c.Params = []gin.Param{{Key: "id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.GetAcceptanceStats(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestTosController_GetCurrent_Unauthorized(t *testing.T) {
	controller := NewTosController(&mockTosService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/tos-versions/current", nil)

	controller.GetCurrent(c)

	assert.Equal(t, http.StatusUnauthorized, response.Code)
}

func TestTosController_GetCurrent_Success(t *testing.T) {
	mockSvc := &mockTosService{
		getCurrentFn: func(ctx *gin.Context, userID int64) (*tos.CurrentResponse, error) {
			assert.Equal(t, int64(42), userID)
			return &tos.CurrentResponse{Accepted: true}, nil
		},
	}
	controller := NewTosController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/tos-versions/current", nil)
	setAuthUserID(c, 42)

	controller.GetCurrent(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestTosController_Accept_Unauthorized(t *testing.T) {
	controller := NewTosController(&mockTosService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/tos-versions/2/accept", nil)
	c.Params = []gin.Param{{Key: "id", Value: "2"}}

	controller.Accept(c)

	assert.Equal(t, http.StatusUnauthorized, response.Code)
}

func TestTosController_Accept_InvalidID(t *testing.T) {
	controller := NewTosController(&mockTosService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/tos-versions/abc/accept", nil)
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}
	setAuthUserID(c, 42)

	controller.Accept(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestTosController_Accept_NotFound(t *testing.T) {
	mockSvc := &mockTosService{
		acceptFn: func(ctx *gin.Context, userID int64, versionID int64) error {
			return errors.New("versión no encontrada")
		},
	}
	controller := NewTosController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/tos-versions/99/accept", nil)
	c.Params = []gin.Param{{Key: "id", Value: "99"}}
	setAuthUserID(c, 42)

	controller.Accept(c)

	assert.Equal(t, http.StatusNotFound, response.Code)
}

func TestTosController_Accept_Success(t *testing.T) {
	mockSvc := &mockTosService{
		acceptFn: func(ctx *gin.Context, userID int64, versionID int64) error {
			assert.Equal(t, int64(42), userID)
			assert.Equal(t, int64(2), versionID)
			return nil
		},
	}
	controller := NewTosController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/tos-versions/2/accept", nil)
	c.Params = []gin.Param{{Key: "id", Value: "2"}}
	setAuthUserID(c, 42)

	controller.Accept(c)
	// Llamando al controller directo (sin pasar por el engine de gin), el
	// header no se flushea solo al recorder hasta el fin del request
	// lifecycle -- WriteHeaderNow() lo fuerza, mismo motivo por el que
	// exercise_controller_test.go prueba su 204 vía router.ServeHTTP en vez
	// de esta forma directa.
	c.Writer.WriteHeaderNow()

	assert.Equal(t, http.StatusNoContent, response.Code)
}
