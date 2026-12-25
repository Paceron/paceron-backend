package controllers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"simple-arq-golang/cmd/api/domains/adminfinance"
	"simple-arq-golang/cmd/api/services"
)

type mockAdminFinanceService struct {
	getGlobalSummaryFn func(ctx *gin.Context, actorID int64, months int, until string) (*adminfinance.GlobalReceivedSummaryResponse, error)
}

func (m *mockAdminFinanceService) GetGlobalSummary(ctx *gin.Context, actorID int64, months int, until string) (*adminfinance.GlobalReceivedSummaryResponse, error) {
	if m.getGlobalSummaryFn != nil {
		return m.getGlobalSummaryFn(ctx, actorID, months, until)
	}
	return &adminfinance.GlobalReceivedSummaryResponse{}, nil
}

func TestAdminFinanceController_GetGlobalSummary_Success(t *testing.T) {
	mockSvc := &mockAdminFinanceService{
		getGlobalSummaryFn: func(ctx *gin.Context, actorID int64, months int, until string) (*adminfinance.GlobalReceivedSummaryResponse, error) {
			assert.Equal(t, int64(1), actorID)
			assert.Equal(t, 6, months)
			assert.Equal(t, "2026-09", until)
			return &adminfinance.GlobalReceivedSummaryResponse{Months: months}, nil
		},
	}
	controller := NewAdminFinanceController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/finance/summary?months=6&until=2026-09", nil)
	setAuthUserID(c, 1)

	controller.GetGlobalSummary(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestAdminFinanceController_GetGlobalSummary_DefaultMonths(t *testing.T) {
	mockSvc := &mockAdminFinanceService{
		getGlobalSummaryFn: func(ctx *gin.Context, actorID int64, months int, until string) (*adminfinance.GlobalReceivedSummaryResponse, error) {
			assert.Equal(t, services.PaymentSummaryDefaultMonths, months)
			return &adminfinance.GlobalReceivedSummaryResponse{}, nil
		},
	}
	controller := NewAdminFinanceController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/finance/summary", nil)
	setAuthUserID(c, 1)

	controller.GetGlobalSummary(c)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestAdminFinanceController_GetGlobalSummary_InvalidMonthsQuery(t *testing.T) {
	controller := NewAdminFinanceController(&mockAdminFinanceService{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/finance/summary?months=abc", nil)
	setAuthUserID(c, 1)

	controller.GetGlobalSummary(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestAdminFinanceController_GetGlobalSummary_NotAdmin(t *testing.T) {
	mockSvc := &mockAdminFinanceService{
		getGlobalSummaryFn: func(ctx *gin.Context, actorID int64, months int, until string) (*adminfinance.GlobalReceivedSummaryResponse, error) {
			return nil, errors.New("no sos administrador de la plataforma")
		},
	}
	controller := NewAdminFinanceController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/finance/summary", nil)
	setAuthUserID(c, 1)

	controller.GetGlobalSummary(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestAdminFinanceController_GetGlobalSummary_InvalidQueryFromService(t *testing.T) {
	mockSvc := &mockAdminFinanceService{
		getGlobalSummaryFn: func(ctx *gin.Context, actorID int64, months int, until string) (*adminfinance.GlobalReceivedSummaryResponse, error) {
			return nil, errors.Join(services.ErrInvalidPaymentHistoryQuery, errors.New("months debe estar entre 2 y 12"))
		},
	}
	controller := NewAdminFinanceController(mockSvc)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodGet, "/admin/finance/summary?months=1", nil)
	setAuthUserID(c, 1)

	controller.GetGlobalSummary(c)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}
