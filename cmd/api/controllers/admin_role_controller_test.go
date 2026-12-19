package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"simple-arq-golang/cmd/api/domains/adminrole"
)

type mockAdminRoleService struct {
	grantFn  func(ctx *gin.Context, actorID int64, req *adminrole.GrantRequest) error
	revokeFn func(ctx *gin.Context, actorID int64, targetUserID int64) error
}

func (m *mockAdminRoleService) GrantAdminRole(ctx *gin.Context, actorID int64, req *adminrole.GrantRequest) error {
	if m.grantFn != nil {
		return m.grantFn(ctx, actorID, req)
	}
	return nil
}

func (m *mockAdminRoleService) RevokeAdminRole(ctx *gin.Context, actorID int64, targetUserID int64) error {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, actorID, targetUserID)
	}
	return nil
}

func TestAdminRoleController_Grant_Success(t *testing.T) {
	mockSvc := &mockAdminRoleService{
		grantFn: func(ctx *gin.Context, actorID int64, req *adminrole.GrantRequest) error {
			assert.Equal(t, int64(1), actorID)
			assert.Equal(t, int64(2), req.TargetUserID)
			return nil
		},
	}
	controller := NewAdminRoleController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/admin/roles/grant", strings.NewReader(`{"target_user_id":2}`))
	c.Request.Header.Set("Content-Type", "application/json")
	setAuthUserID(c, 1)

	controller.Grant(c)

	assert.Equal(t, http.StatusCreated, response.Code)
}

func TestAdminRoleController_Grant_InvalidBody(t *testing.T) {
	controller := NewAdminRoleController(&mockAdminRoleService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/admin/roles/grant", strings.NewReader(`{bad`))
	c.Request.Header.Set("Content-Type", "application/json")
	setAuthUserID(c, 1)

	controller.Grant(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAdminRoleController_Grant_NotAdmin(t *testing.T) {
	mockSvc := &mockAdminRoleService{
		grantFn: func(ctx *gin.Context, actorID int64, req *adminrole.GrantRequest) error {
			return errors.New("no sos administrador de la plataforma")
		},
	}
	controller := NewAdminRoleController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/admin/roles/grant", strings.NewReader(`{"target_user_id":2}`))
	c.Request.Header.Set("Content-Type", "application/json")
	setAuthUserID(c, 1)

	controller.Grant(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestAdminRoleController_Grant_SelfGrantRejected(t *testing.T) {
	mockSvc := &mockAdminRoleService{
		grantFn: func(ctx *gin.Context, actorID int64, req *adminrole.GrantRequest) error {
			return errors.New("no podés otorgarte el rol admin a vos mismo")
		},
	}
	controller := NewAdminRoleController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/admin/roles/grant", strings.NewReader(`{"target_user_id":1}`))
	c.Request.Header.Set("Content-Type", "application/json")
	setAuthUserID(c, 1)

	controller.Grant(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAdminRoleController_Revoke_Success(t *testing.T) {
	mockSvc := &mockAdminRoleService{
		revokeFn: func(ctx *gin.Context, actorID int64, targetUserID int64) error {
			assert.Equal(t, int64(1), actorID)
			assert.Equal(t, int64(2), targetUserID)
			return nil
		},
	}
	controller := NewAdminRoleController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodDelete, "/admin/roles/2", nil)
	c.Params = gin.Params{{Key: "target_user_id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.Revoke(c)

	assert.Equal(t, http.StatusOK, response.Code)
	var result map[string]string
	json.Unmarshal(response.Body.Bytes(), &result)
	assert.NotEmpty(t, result["message"])
}

func TestAdminRoleController_Revoke_InvalidTargetID(t *testing.T) {
	controller := NewAdminRoleController(&mockAdminRoleService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodDelete, "/admin/roles/notanumber", nil)
	c.Params = gin.Params{{Key: "target_user_id", Value: "notanumber"}}
	setAuthUserID(c, 1)

	controller.Revoke(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAdminRoleController_Revoke_NotFound(t *testing.T) {
	mockSvc := &mockAdminRoleService{
		revokeFn: func(ctx *gin.Context, actorID int64, targetUserID int64) error {
			return errors.New("el usuario no tiene el rol admin")
		},
	}
	controller := NewAdminRoleController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodDelete, "/admin/roles/2", nil)
	c.Params = gin.Params{{Key: "target_user_id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.Revoke(c)

	assert.Equal(t, http.StatusNotFound, response.Code)
}
