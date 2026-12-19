package controllers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	totpdomain "simple-arq-golang/cmd/api/domains/totp"
	"simple-arq-golang/cmd/api/services"
)

type mockUserTotpService struct {
	enrollFn func(ctx *gin.Context, userID int64) (*totpdomain.EnrollResponse, error)
	verifyFn func(ctx *gin.Context, userID int64, code string) (*totpdomain.VerifyResponse, error)
	statusFn func(ctx *gin.Context, userID int64) (*totpdomain.StatusResponse, error)
}

func (m *mockUserTotpService) Enroll(ctx *gin.Context, userID int64) (*totpdomain.EnrollResponse, error) {
	if m.enrollFn != nil {
		return m.enrollFn(ctx, userID)
	}
	return &totpdomain.EnrollResponse{}, nil
}

func (m *mockUserTotpService) Verify(ctx *gin.Context, userID int64, code string) (*totpdomain.VerifyResponse, error) {
	if m.verifyFn != nil {
		return m.verifyFn(ctx, userID, code)
	}
	return &totpdomain.VerifyResponse{Active: true}, nil
}

func (m *mockUserTotpService) Status(ctx *gin.Context, userID int64) (*totpdomain.StatusResponse, error) {
	if m.statusFn != nil {
		return m.statusFn(ctx, userID)
	}
	return &totpdomain.StatusResponse{}, nil
}

var _ services.UserTotpServiceInterface = (*mockUserTotpService)(nil)

func TestUserTotpController_Enroll_Success(t *testing.T) {
	mockSvc := &mockUserTotpService{
		enrollFn: func(ctx *gin.Context, userID int64) (*totpdomain.EnrollResponse, error) {
			assert.Equal(t, int64(1), userID)
			return &totpdomain.EnrollResponse{Secret: "ABC", OtpAuthURL: "otpauth://totp/x"}, nil
		},
	}
	controller := NewUserTotpController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/api/v1/users/1/totp/enroll", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	setAuthUserID(c, 1)

	controller.Enroll(c)

	assert.Equal(t, http.StatusCreated, response.Code)
}

func TestUserTotpController_Enroll_ForbiddenForOtherUser(t *testing.T) {
	controller := NewUserTotpController(&mockUserTotpService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/api/v1/users/2/totp/enroll", nil)
	c.Params = []gin.Param{{Key: "id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.Enroll(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestUserTotpController_Enroll_InvalidID(t *testing.T) {
	controller := NewUserTotpController(&mockUserTotpService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/api/v1/users/abc/totp/enroll", nil)
	c.Params = []gin.Param{{Key: "id", Value: "abc"}}

	controller.Enroll(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestUserTotpController_Verify_Success(t *testing.T) {
	mockSvc := &mockUserTotpService{
		verifyFn: func(ctx *gin.Context, userID int64, code string) (*totpdomain.VerifyResponse, error) {
			assert.Equal(t, int64(1), userID)
			assert.Equal(t, "123456", code)
			return &totpdomain.VerifyResponse{Active: true}, nil
		},
	}
	controller := NewUserTotpController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/api/v1/users/1/totp/verify", strings.NewReader(`{"code":"123456"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	setAuthUserID(c, 1)

	controller.Verify(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestUserTotpController_Verify_InvalidCode(t *testing.T) {
	mockSvc := &mockUserTotpService{
		verifyFn: func(ctx *gin.Context, userID int64, code string) (*totpdomain.VerifyResponse, error) {
			return nil, errors.New("código inválido")
		},
	}
	controller := NewUserTotpController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/api/v1/users/1/totp/verify", strings.NewReader(`{"code":"000000"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	setAuthUserID(c, 1)

	controller.Verify(c)

	assert.Equal(t, http.StatusUnauthorized, response.Code)
}

func TestUserTotpController_Verify_InvalidBody(t *testing.T) {
	controller := NewUserTotpController(&mockUserTotpService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/api/v1/users/1/totp/verify", strings.NewReader(`{bad`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	setAuthUserID(c, 1)

	controller.Verify(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestUserTotpController_Verify_ForbiddenForOtherUser(t *testing.T) {
	controller := NewUserTotpController(&mockUserTotpService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/api/v1/users/2/totp/verify", strings.NewReader(`{"code":"123456"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = []gin.Param{{Key: "id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.Verify(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestUserTotpController_Status_Success(t *testing.T) {
	mockSvc := &mockUserTotpService{
		statusFn: func(ctx *gin.Context, userID int64) (*totpdomain.StatusResponse, error) {
			return &totpdomain.StatusResponse{Active: true}, nil
		},
	}
	controller := NewUserTotpController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/api/v1/users/1/totp/status", nil)
	c.Params = []gin.Param{{Key: "id", Value: "1"}}
	setAuthUserID(c, 1)

	controller.Status(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestUserTotpController_Status_ForbiddenForOtherUser(t *testing.T) {
	controller := NewUserTotpController(&mockUserTotpService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/api/v1/users/2/totp/status", nil)
	c.Params = []gin.Param{{Key: "id", Value: "2"}}
	setAuthUserID(c, 1)

	controller.Status(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}
