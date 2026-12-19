package controllers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/adminuser"
	"simple-arq-golang/cmd/api/domains/user"
)

type mockAdminUserService struct {
	listUsersFn    func(ctx *gin.Context, actorID int64, filter daos.AdminUserFilter, page int) (*adminuser.ListResponse, error)
	changeStatusFn func(ctx *gin.Context, actorID int64, targetUserID int64, status string) (*user.UserUpdateResponse, error)
}

func (m *mockAdminUserService) ListUsers(ctx *gin.Context, actorID int64, filter daos.AdminUserFilter, page int) (*adminuser.ListResponse, error) {
	if m.listUsersFn != nil {
		return m.listUsersFn(ctx, actorID, filter, page)
	}
	return &adminuser.ListResponse{}, nil
}

func (m *mockAdminUserService) ChangeStatus(ctx *gin.Context, actorID int64, targetUserID int64, status string) (*user.UserUpdateResponse, error) {
	if m.changeStatusFn != nil {
		return m.changeStatusFn(ctx, actorID, targetUserID, status)
	}
	return &user.UserUpdateResponse{}, nil
}

func TestAdminUserController_List_Success(t *testing.T) {
	mockSvc := &mockAdminUserService{
		listUsersFn: func(ctx *gin.Context, actorID int64, filter daos.AdminUserFilter, page int) (*adminuser.ListResponse, error) {
			assert.Equal(t, int64(1), actorID)
			assert.Equal(t, "blocked", filter.Status)
			assert.Equal(t, "admin", filter.RoleName)
			assert.Equal(t, "pepe", filter.Query)
			assert.Equal(t, 2, page)
			return &adminuser.ListResponse{Total: 0, Page: 2, PageSize: 20}, nil
		},
	}
	controller := NewAdminUserController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/users?status=blocked&role=admin&q=pepe&page=2", nil)
	setAuthUserID(c, 1)

	controller.List(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestAdminUserController_List_InvalidPage(t *testing.T) {
	controller := NewAdminUserController(&mockAdminUserService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/users?page=abc", nil)
	setAuthUserID(c, 1)

	controller.List(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAdminUserController_List_NotAdmin(t *testing.T) {
	mockSvc := &mockAdminUserService{
		listUsersFn: func(ctx *gin.Context, actorID int64, filter daos.AdminUserFilter, page int) (*adminuser.ListResponse, error) {
			return nil, errors.New("no sos administrador de la plataforma")
		},
	}
	controller := NewAdminUserController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/users", nil)
	setAuthUserID(c, 1)

	controller.List(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestAdminUserController_ChangeStatus_Success(t *testing.T) {
	mockSvc := &mockAdminUserService{
		changeStatusFn: func(ctx *gin.Context, actorID int64, targetUserID int64, status string) (*user.UserUpdateResponse, error) {
			assert.Equal(t, int64(1), actorID)
			assert.Equal(t, int64(2), targetUserID)
			assert.Equal(t, "blocked", status)
			return &user.UserUpdateResponse{UserID: targetUserID, Status: status}, nil
		},
	}
	controller := NewAdminUserController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPatch, "/admin/users/2/status", strings.NewReader(`{"status":"blocked"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.ChangeStatus(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestAdminUserController_ChangeStatus_InvalidID(t *testing.T) {
	controller := NewAdminUserController(&mockAdminUserService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPatch, "/admin/users/abc/status", strings.NewReader(`{"status":"blocked"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}
	setAuthUserID(c, 1)

	controller.ChangeStatus(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAdminUserController_ChangeStatus_InvalidBody(t *testing.T) {
	controller := NewAdminUserController(&mockAdminUserService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPatch, "/admin/users/2/status", strings.NewReader(`{bad`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.ChangeStatus(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAdminUserController_ChangeStatus_UserNotFound(t *testing.T) {
	mockSvc := &mockAdminUserService{
		changeStatusFn: func(ctx *gin.Context, actorID int64, targetUserID int64, status string) (*user.UserUpdateResponse, error) {
			return nil, errors.New("usuario no encontrado")
		},
	}
	controller := NewAdminUserController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPatch, "/admin/users/2/status", strings.NewReader(`{"status":"blocked"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.ChangeStatus(c)

	assert.Equal(t, http.StatusNotFound, response.Code)
}
