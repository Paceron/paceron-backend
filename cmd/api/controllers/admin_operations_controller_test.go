package controllers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"simple-arq-golang/cmd/api/domains/adminoperations"
)

type mockAdminOperationsService struct {
	listOnlineUsersFn       func(ctx *gin.Context, actorID int64, page int) (*adminoperations.OnlineUsersResponse, error)
	getOperationalSummaryFn func(ctx *gin.Context, actorID int64) (*adminoperations.OperationalSummaryResponse, error)
}

func (m *mockAdminOperationsService) ListOnlineUsers(ctx *gin.Context, actorID int64, page int) (*adminoperations.OnlineUsersResponse, error) {
	if m.listOnlineUsersFn != nil {
		return m.listOnlineUsersFn(ctx, actorID, page)
	}
	return &adminoperations.OnlineUsersResponse{}, nil
}

func (m *mockAdminOperationsService) GetOperationalSummary(ctx *gin.Context, actorID int64) (*adminoperations.OperationalSummaryResponse, error) {
	if m.getOperationalSummaryFn != nil {
		return m.getOperationalSummaryFn(ctx, actorID)
	}
	return &adminoperations.OperationalSummaryResponse{}, nil
}

func TestAdminOperationsController_ListOnlineUsers_Success(t *testing.T) {
	mockSvc := &mockAdminOperationsService{
		listOnlineUsersFn: func(ctx *gin.Context, actorID int64, page int) (*adminoperations.OnlineUsersResponse, error) {
			assert.Equal(t, int64(1), actorID)
			assert.Equal(t, 2, page)
			return &adminoperations.OnlineUsersResponse{Total: 0, Page: 2}, nil
		},
	}
	controller := NewAdminOperationsController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/online-users?page=2", nil)
	setAuthUserID(c, 1)

	controller.ListOnlineUsers(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestAdminOperationsController_ListOnlineUsers_InvalidPage(t *testing.T) {
	controller := NewAdminOperationsController(&mockAdminOperationsService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/online-users?page=abc", nil)
	setAuthUserID(c, 1)

	controller.ListOnlineUsers(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAdminOperationsController_ListOnlineUsers_NotAdmin(t *testing.T) {
	mockSvc := &mockAdminOperationsService{
		listOnlineUsersFn: func(ctx *gin.Context, actorID int64, page int) (*adminoperations.OnlineUsersResponse, error) {
			return nil, errors.New("no sos administrador de la plataforma")
		},
	}
	controller := NewAdminOperationsController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/online-users", nil)
	setAuthUserID(c, 1)

	controller.ListOnlineUsers(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestAdminOperationsController_GetOperationalSummary_Success(t *testing.T) {
	mockSvc := &mockAdminOperationsService{
		getOperationalSummaryFn: func(ctx *gin.Context, actorID int64) (*adminoperations.OperationalSummaryResponse, error) {
			assert.Equal(t, int64(1), actorID)
			return &adminoperations.OperationalSummaryResponse{UsersOnline: 3}, nil
		},
	}
	controller := NewAdminOperationsController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/operational-summary", nil)
	setAuthUserID(c, 1)

	controller.GetOperationalSummary(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestAdminOperationsController_GetOperationalSummary_NotAdmin(t *testing.T) {
	mockSvc := &mockAdminOperationsService{
		getOperationalSummaryFn: func(ctx *gin.Context, actorID int64) (*adminoperations.OperationalSummaryResponse, error) {
			return nil, errors.New("no sos administrador de la plataforma")
		},
	}
	controller := NewAdminOperationsController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/operational-summary", nil)
	setAuthUserID(c, 1)

	controller.GetOperationalSummary(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}
