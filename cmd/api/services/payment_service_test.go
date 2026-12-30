package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	mpsdk "github.com/mercadopago/sdk-go/pkg/payment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/payment"
	"simple-arq-golang/cmd/api/restclients/mercadopagoclient"
	"simple-arq-golang/cmd/api/testutils"
	"simple-arq-golang/cmd/api/utils"
)

func TestMain(m *testing.M) {
	config.MyMP = config.MercadoPago{
		AccessToken:   "test-access-token",
		PublicKey:     "test-public-key",
		WebhookSecret: "test-secret",
		WebhookURL:    "https://test.com/webhook",
		CurrencyID:    "ARS",
	}
	os.Exit(m.Run())
}

func int64Ptr(v int64) *int64 {
	return &v
}

type mockPaymentDao struct {
	mock.Mock
}

func (m *mockPaymentDao) Create(ctx *gin.Context, p *dbs.Payment) error {
	args := m.Called(ctx, p)
	return args.Error(0)
}

func (m *mockPaymentDao) UpdateStatus(ctx *gin.Context, paymentID int64, status, statusDetail string) error {
	args := m.Called(ctx, paymentID, status, statusDetail)
	return args.Error(0)
}

func (m *mockPaymentDao) UpdatePaymentID(ctx *gin.Context, paymentID int64, mpPaymentID string) error {
	args := m.Called(ctx, paymentID, mpPaymentID)
	return args.Error(0)
}

func (m *mockPaymentDao) UpdateRawResponse(ctx *gin.Context, paymentID int64, rawResponse string) error {
	args := m.Called(ctx, paymentID, rawResponse)
	return args.Error(0)
}

func (m *mockPaymentDao) UpdateExternalRef(ctx *gin.Context, paymentID int64, externalRef string) error {
	args := m.Called(ctx, paymentID, externalRef)
	return args.Error(0)
}

func (m *mockPaymentDao) FindByID(ctx *gin.Context, id int64) (*dbs.Payment, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*dbs.Payment), args.Error(1)
}

func (m *mockPaymentDao) FindByPaymentID(ctx *gin.Context, mpPaymentID string) (*dbs.Payment, error) {
	args := m.Called(ctx, mpPaymentID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*dbs.Payment), args.Error(1)
}

func (m *mockPaymentDao) FindByExternalReference(ctx *gin.Context, externalRef string) (*dbs.Payment, error) {
	args := m.Called(ctx, externalRef)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*dbs.Payment), args.Error(1)
}

type mockMercadoPagoClient struct {
	mock.Mock
}

func (m *mockMercadoPagoClient) CreatePreference(ctx context.Context, accessToken string, items []mercadopagoclient.PreferenceItem, externalRef, notificationURL, marketplaceFee string, currencyID string) (string, error) {
	args := m.Called(ctx, accessToken, items, externalRef, notificationURL, marketplaceFee, currencyID)
	return args.String(0), args.Error(1)
}

func (m *mockMercadoPagoClient) CreatePayment(ctx context.Context, accessToken string, req mercadopagoclient.CreatePaymentRequest) (*mercadopagoclient.PaymentResult, error) {
	args := m.Called(ctx, accessToken, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mercadopagoclient.PaymentResult), args.Error(1)
}

func (m *mockMercadoPagoClient) GetPayment(ctx context.Context, accessToken string, paymentID int) (*mpsdk.Response, error) {
	args := m.Called(ctx, accessToken, paymentID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mpsdk.Response), args.Error(1)
}

func (m *mockMercadoPagoClient) ValidateWebhookSignature(xSignature, xRequestID, dataID, secret string) error {
	args := m.Called(xSignature, xRequestID, dataID, secret)
	return args.Error(0)
}

func (m *mockMercadoPagoClient) GenerateCardToken(ctx context.Context, accessToken string, cardNumber, expirationMonth, expirationYear, cvv, cardholderName, identificationType, identificationNumber, siteID string) (string, error) {
	args := m.Called(ctx, accessToken, cardNumber, expirationMonth, expirationYear, cvv, cardholderName, identificationType, identificationNumber, siteID)
	return args.String(0), args.Error(1)
}

func (m *mockMercadoPagoClient) GetAuthURL(redirectURI string, state string) string {
	args := m.Called(redirectURI, state)
	return args.String(0)
}

func (m *mockMercadoPagoClient) ExchangeCodeForToken(ctx context.Context, clientID, clientSecret, redirectURI, code string) (*mercadopagoclient.OAuthTokenResponse, error) {
	args := m.Called(ctx, clientID, clientSecret, redirectURI, code)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mercadopagoclient.OAuthTokenResponse), args.Error(1)
}

func (m *mockMercadoPagoClient) RefreshAccessToken(ctx context.Context, clientID, clientSecret, refreshToken string) (*mercadopagoclient.OAuthTokenResponse, error) {
	args := m.Called(ctx, clientID, clientSecret, refreshToken)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mercadopagoclient.OAuthTokenResponse), args.Error(1)
}

func (m *mockMercadoPagoClient) GetUserInfo(ctx context.Context, accessToken string) (*mercadopagoclient.UserInfoResponse, error) {
	args := m.Called(ctx, accessToken)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mercadopagoclient.UserInfoResponse), args.Error(1)
}

func TestNewPaymentService(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)
	assert.NotNil(t, svc)
}

func TestPaymentService_ImplementsInterface(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)
	var iface PaymentServiceInterface = svc
	_ = iface
}

func TestCreatePreference_Success(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	req := payment.CreatePreferenceRequest{
		Concept:     "order",
		Description: "Test preference",
		Items: []payment.PreferenceItem{
			{Title: "Item 1", Quantity: 1, UnitPrice: 100},
		},
	}

	dao.On("Create", ctx, mock.AnythingOfType("*dbs.Payment")).Return(nil)
	dao.On("UpdateExternalRef", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)
	client.On("CreatePreference", ctx, "test-access-token", mock.AnythingOfType("[]mercadopagoclient.PreferenceItem"), mock.AnythingOfType("string"), "https://test.com/webhook", "0.00", "ARS").Return("pref-123", nil)

	resp, err := svc.CreatePreference(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "pref-123", resp.PreferenceID)
	assert.Equal(t, "test-public-key", resp.PublicKey)
	dao.AssertExpectations(t)
	client.AssertExpectations(t)
}

func TestCreatePreference_DaoError(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	req := payment.CreatePreferenceRequest{
		Concept:     "order",
		Description: "Test",
		Items: []payment.PreferenceItem{
			{Title: "Item", Quantity: 1, UnitPrice: 50},
		},
	}

	dao.On("Create", ctx, mock.Anything).Return(fmt.Errorf("db error"))

	resp, err := svc.CreatePreference(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "error creating payment record")
}

func TestCreatePreference_MPClientError(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	req := payment.CreatePreferenceRequest{
		Concept:     "order",
		Description: "Test",
		Items: []payment.PreferenceItem{
			{Title: "Item", Quantity: 1, UnitPrice: 75},
		},
	}

	dao.On("Create", ctx, mock.Anything).Return(nil)
	dao.On("UpdateExternalRef", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)
	client.On("CreatePreference", ctx, "test-access-token", mock.AnythingOfType("[]mercadopagoclient.PreferenceItem"), mock.AnythingOfType("string"), "https://test.com/webhook", "0.00", "ARS").Return("", fmt.Errorf("mp error"))

	resp, err := svc.CreatePreference(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "error creating MP preference")
}

func TestProcessPayment_Success(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	req := payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1500,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		PreferenceID:      "pref-999",
	}

	dao.On("FindByExternalReference", ctx, "pref-999").Return(nil, nil)
	dao.On("Create", ctx, mock.Anything).Return(nil)
	client.On("CreatePayment", ctx, "test-access-token", mock.AnythingOfType("mercadopagoclient.CreatePaymentRequest")).Return(&mercadopagoclient.PaymentResult{
		ID:           12345,
		Status:       "approved",
		StatusDetail: "accredited",
	}, nil)
	dao.On("UpdatePaymentID", ctx, mock.AnythingOfType("int64"), "12345").Return(nil)
	dao.On("UpdateStatus", ctx, mock.AnythingOfType("int64"), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)

	resp, err := svc.ProcessPayment(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
	assert.Equal(t, "accredited", resp.StatusDetail)
	dao.AssertExpectations(t)
	client.AssertExpectations(t)
}

func TestProcessPayment_CreatePaymentError(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	req := payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1000,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
	}

	dao.On("FindByExternalReference", ctx, "").Return(nil, nil)
	dao.On("Create", ctx, mock.Anything).Return(nil)
	client.On("CreatePayment", ctx, "test-access-token", mock.AnythingOfType("mercadopagoclient.CreatePaymentRequest")).Return(nil, fmt.Errorf("mp create error"))

	resp, err := svc.ProcessPayment(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "error creating MP payment")
}

func TestProcessPayment_InstallmentNotFound(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return nil, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(501)
	req := payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1500,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		InstallmentID:     &insID,
	}

	resp, err := svc.ProcessPayment(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "cuota de suscripcion no encontrada")
	// No debe llegar a Mercado Pago
	client.AssertNotCalled(t, "CreatePayment", mock.Anything, mock.Anything, mock.Anything)
}

func TestProcessPayment_InstallmentOfAnotherUser(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return &dbs.Installment{ID: id, UserID: 999}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(501)
	req := payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1500,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		InstallmentID:     &insID,
	}

	resp, err := svc.ProcessPayment(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "la cuota no pertenece al usuario autenticado")
	client.AssertNotCalled(t, "CreatePayment", mock.Anything, mock.Anything, mock.Anything)
}

func TestProcessPayment_InstallmentOfOwnUser_Tier(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return &dbs.Installment{ID: id, UserID: 100, Amount: 1500}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(501)
	req := payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1500,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		PreferenceID:      "pref-501",
		InstallmentID:     &insID,
	}

	dao.On("FindByExternalReference", ctx, "pref-501").Return(nil, nil)
	dao.On("Create", ctx, mock.Anything).Return(nil)
	client.On("CreatePayment", ctx, "test-access-token", mock.AnythingOfType("mercadopagoclient.CreatePaymentRequest")).Return(&mercadopagoclient.PaymentResult{
		ID:           12345,
		Status:       "approved",
		StatusDetail: "accredited",
	}, nil)
	dao.On("UpdatePaymentID", ctx, mock.AnythingOfType("int64"), "12345").Return(nil)
	dao.On("UpdateStatus", ctx, mock.AnythingOfType("int64"), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)

	resp, err := svc.ProcessPayment(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
}

func TestProcessPayment_InstallmentOfOwnUser_Team(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return &dbs.Installment{ID: id, UserID: 100, TeamID: int64Ptr(7), Amount: 1500}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(801)
	req := payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1500,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		PreferenceID:      "pref-801",
		InstallmentID:     &insID,
	}

	dao.On("FindByExternalReference", ctx, "pref-801").Return(nil, nil)
	dao.On("Create", ctx, mock.Anything).Return(nil)
	client.On("CreatePayment", ctx, "test-access-token", mock.AnythingOfType("mercadopagoclient.CreatePaymentRequest")).Return(&mercadopagoclient.PaymentResult{
		ID:           12346,
		Status:       "approved",
		StatusDetail: "accredited",
	}, nil)
	dao.On("UpdatePaymentID", ctx, mock.AnythingOfType("int64"), "12346").Return(nil)
	dao.On("UpdateStatus", ctx, mock.AnythingOfType("int64"), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)

	resp, err := svc.ProcessPayment(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
}

// Cubre el fix del split: antes de este cambio, marketplaceFee se calculaba
// acá (resolveTeamSplitConfig) pero nunca llegaba a
// mercadopagoclient.CreatePaymentRequest — Paceron se quedaba sin comisión en
// cada pago de cuota de equipo aprobado. Mismo setup que
// TestCreatePreference_TeamSubscription_SellerPublicKey (installment de
// equipo, vendedor conectado, fee default 5%), pero sobre ProcessPayment.
func TestProcessPayment_TeamSubscription_SendsApplicationFee(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			teamID := int64(20)
			return &dbs.Installment{ID: id, UserID: 100, TeamID: &teamID, Amount: 1500}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: id, OwnerID: 3}, nil
		},
	}
	connDao := &mockSellerConnectionDao{
		findByUserAndClFn: func(ctx *gin.Context, userID int64, _ string) (*dbs.SellerConnection, error) {
			return &dbs.SellerConnection{
				UserID:      userID,
				AccessToken: "enc(seller-access)",
				PublicKey:   "TEST-seller-public-key",
				Status:      string(constants.SellerConnectionStatusAuthorized),
			}, nil
		},
	}
	settingDao := &mockPlatformSettingDao{}
	enc := &mockEncryptor{}

	svc := NewPaymentService(dao, client, nil, connDao, teamDao, nil, settingDao, installDao, enc)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(5)
	req := payment.ProcessPaymentRequest{
		Token:             "tok_master",
		TransactionAmount: 1500,
		PaymentMethodID:   "master",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		PreferenceID:      "pref-team-1",
		InstallmentID:     &insID,
		Concept:           string(constants.PaymentConceptTeamSubscription),
	}

	dao.On("FindByExternalReference", ctx, "pref-team-1").Return(nil, nil)
	dao.On("Create", ctx, mock.Anything).Return(nil)
	client.On("CreatePayment", ctx, "seller-access", mock.MatchedBy(func(r mercadopagoclient.CreatePaymentRequest) bool {
		// 1500 * 5% (default de platform_settings) = 75.
		return r.ApplicationFee == 75
	})).Return(&mercadopagoclient.PaymentResult{ID: 999, Status: "approved", StatusDetail: "accredited"}, nil)
	dao.On("UpdatePaymentID", ctx, mock.AnythingOfType("int64"), "999").Return(nil)
	dao.On("UpdateStatus", ctx, mock.AnythingOfType("int64"), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)

	resp, err := svc.ProcessPayment(ctx, req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
	client.AssertExpectations(t)
}

// P5: ProcessPayment reutiliza la cuota ya validada en resolveTeamSplitConfig —
// un solo FindByID sobre installDao por request, no dos.
func TestProcessPayment_TeamSubscription_SingleInstallmentLookup(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)

	var lookups atomic.Int64
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			lookups.Add(1)
			teamID := int64(20)
			return &dbs.Installment{ID: id, UserID: 100, TeamID: &teamID, Amount: 1500}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: id, OwnerID: 3}, nil
		},
	}
	connDao := &mockSellerConnectionDao{
		findByUserAndClFn: func(ctx *gin.Context, userID int64, _ string) (*dbs.SellerConnection, error) {
			return &dbs.SellerConnection{
				UserID:      userID,
				AccessToken: "enc(seller-access)",
				PublicKey:   "TEST-seller-public-key",
				Status:      string(constants.SellerConnectionStatusAuthorized),
			}, nil
		},
	}
	settingDao := &mockPlatformSettingDao{}
	enc := &mockEncryptor{}

	svc := NewPaymentService(dao, client, nil, connDao, teamDao, nil, settingDao, installDao, enc)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(5)
	req := payment.ProcessPaymentRequest{
		Token:             "tok_master",
		TransactionAmount: 1500,
		PaymentMethodID:   "master",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		PreferenceID:      "pref-team-count",
		InstallmentID:     &insID,
		Concept:           string(constants.PaymentConceptTeamSubscription),
	}

	dao.On("FindByExternalReference", ctx, "pref-team-count").Return(nil, nil)
	dao.On("Create", ctx, mock.Anything).Return(nil)
	client.On("CreatePayment", ctx, "seller-access", mock.AnythingOfType("mercadopagoclient.CreatePaymentRequest")).Return(&mercadopagoclient.PaymentResult{ID: 999, Status: "approved", StatusDetail: "accredited"}, nil)
	dao.On("UpdatePaymentID", ctx, mock.AnythingOfType("int64"), "999").Return(nil)
	dao.On("UpdateStatus", ctx, mock.AnythingOfType("int64"), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)

	resp, err := svc.ProcessPayment(ctx, req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, int64(1), lookups.Load())
	client.AssertExpectations(t)
}

func TestProcessPayment_OrderWithoutInstallment_DoesNotValidateOwnership(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	req := payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1000,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		PreferenceID:      "pref-order",
	}

	dao.On("FindByExternalReference", ctx, "pref-order").Return(nil, nil)
	dao.On("Create", ctx, mock.Anything).Return(nil)
	client.On("CreatePayment", ctx, "test-access-token", mock.AnythingOfType("mercadopagoclient.CreatePaymentRequest")).Return(&mercadopagoclient.PaymentResult{
		ID:           12347,
		Status:       "approved",
		StatusDetail: "accredited",
	}, nil)
	dao.On("UpdatePaymentID", ctx, mock.AnythingOfType("int64"), "12347").Return(nil)
	dao.On("UpdateStatus", ctx, mock.AnythingOfType("int64"), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)

	resp, err := svc.ProcessPayment(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
}

func TestProcessPayment_PreferenceOfAnotherUser_ReturnsNotFoundWithoutMutating(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(200))

	existing := &dbs.Payment{ID: 9, PreferenceID: "pref-ajena", Status: "pending", UserID: int64Ptr(100)}
	dao.On("FindByExternalReference", ctx, "pref-ajena").Return(existing, nil)

	resp, err := svc.ProcessPayment(ctx, payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1500,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		PreferenceID:      "pref-ajena",
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "payment not found")
	dao.AssertNotCalled(t, "UpdateStatus", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	dao.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	client.AssertNotCalled(t, "CreatePayment", mock.Anything, mock.Anything, mock.Anything)
}

func TestProcessPayment_ExistingOwnPreference_ReturnsPaymentWithoutMP(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))

	existing := &dbs.Payment{ID: 9, PreferenceID: "pref-propia", Status: "pending", UserID: int64Ptr(100)}
	dao.On("FindByExternalReference", ctx, "pref-propia").Return(existing, nil)
	dao.On("UpdateStatus", ctx, int64(9), "in_process", "").Return(nil)

	resp, err := svc.ProcessPayment(ctx, payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1500,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		PreferenceID:      "pref-propia",
	})

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, int64(9), resp.ID)
	assert.Equal(t, "in_process", resp.Status)
	dao.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	client.AssertNotCalled(t, "CreatePayment", mock.Anything, mock.Anything, mock.Anything)
}

func TestProcessPayment_InstallmentAmountMismatch_ReturnsAmountErrorWithoutMP(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return &dbs.Installment{ID: id, UserID: 100, Amount: 1500}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(501)

	resp, err := svc.ProcessPayment(ctx, payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1000,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		InstallmentID:     &insID,
	})

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.True(t, errors.Is(err, ErrPaymentAmountMismatch), "esperaba ErrPaymentAmountMismatch, tuve: %v", err)
	dao.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	client.AssertNotCalled(t, "CreatePayment", mock.Anything, mock.Anything, mock.Anything)
}

func TestProcessPayment_InstallmentAmountExact_Succeeds(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return &dbs.Installment{ID: id, UserID: 100, Amount: 1500}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(501)

	dao.On("Create", ctx, mock.Anything).Return(nil)
	client.On("CreatePayment", ctx, "test-access-token", mock.AnythingOfType("mercadopagoclient.CreatePaymentRequest")).Return(&mercadopagoclient.PaymentResult{
		ID:           12348,
		Status:       "approved",
		StatusDetail: "accredited",
	}, nil)
	dao.On("UpdatePaymentID", ctx, mock.AnythingOfType("int64"), "12348").Return(nil)
	dao.On("UpdateStatus", ctx, mock.AnythingOfType("int64"), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)

	resp, err := svc.ProcessPayment(ctx, payment.ProcessPaymentRequest{
		Token:             "tok_visa",
		TransactionAmount: 1500,
		PaymentMethodID:   "visa",
		Installments:      1,
		PayerEmail:        "payer@example.com",
		InstallmentID:     &insID,
	})

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
}

func TestGetPaymentStatus_Success(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	paymentRecord := &dbs.Payment{
		ID:           1,
		PaymentID:    "12345",
		Status:       "pending",
		StatusDetail: "",
		Concept:      "order",
		Description:  "Test",
		Amount:       500,
		CurrencyID:   "ARS",
		PayerEmail:   "payer@example.com",
		UserID:       int64Ptr(100),
	}

	dao.On("FindByID", ctx, int64(1)).Return(paymentRecord, nil)
	client.On("GetPayment", ctx, "test-access-token", 12345).Return(&mpsdk.Response{
		ID:           12345,
		Status:       "approved",
		StatusDetail: "accredited",
	}, nil)
	dao.On("UpdateStatus", ctx, int64(1), "approved", "accredited").Return(nil)

	resp, err := svc.GetPaymentStatus(ctx, 1)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
}

func TestGetPaymentStatus_NotFound(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()

	dao.On("FindByID", ctx, int64(999)).Return(nil, nil)

	resp, err := svc.GetPaymentStatus(ctx, 999)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "payment not found")
}

func TestGetPaymentStatus_NotOwner_ReturnsNotFoundWithoutMP(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(200))
	paymentRecord := &dbs.Payment{ID: 1, PaymentID: "12345", Status: "approved", UserID: int64Ptr(100)}

	dao.On("FindByID", ctx, int64(1)).Return(paymentRecord, nil)

	resp, err := svc.GetPaymentStatus(ctx, 1)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "payment not found")
	dao.AssertNumberOfCalls(t, "FindByID", 1)
	dao.AssertNotCalled(t, "UpdateStatus")
	client.AssertNotCalled(t, "GetPayment")
}

func TestGetPaymentStatus_SellerSeesPayment(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(77))
	paymentRecord := &dbs.Payment{ID: 1, Status: "approved", UserID: int64Ptr(100), SellerUserID: int64Ptr(77)}

	dao.On("FindByID", ctx, int64(1)).Return(paymentRecord, nil)

	resp, err := svc.GetPaymentStatus(ctx, 1)

	assert.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
}

func TestGetPaymentStatusFromMP_Success(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	dao.On("FindByPaymentID", ctx, "1351279383").Return(&dbs.Payment{ID: 7, PaymentID: "1351279383", UserID: int64Ptr(100)}, nil)
	dao.On("FindByExternalReference", ctx, "1351279383").Return(nil, nil)
	expMonth := 11
	expYear := 2030
	client.On("GetPayment", ctx, "test-access-token", 1351279383).Return(&mpsdk.Response{
		ID:                1351279383,
		Status:            "approved",
		StatusDetail:      "accredited",
		OperationType:     "regular_payment",
		Description:       "Pago con tarjeta",
		ExternalReference: "ext-ref-1",
		TransactionAmount: 1000,
		CurrencyID:        "ARS",
		PaymentMethodID:   "master",
		PaymentTypeID:     "credit_card",
		Installments:      1,
		IssuerID:          "25",
		LiveMode:          false,
		Captured:          true,
		Payer: mpsdk.PayerResponse{
			ID:    "123",
			Email: "buyer@test.com",
		},
		Card: mpsdk.CardResponse{
			ID:              "card-1",
			LastFourDigits:  "0604",
			FirstSixDigits:  "503175",
			ExpirationMonth: mpsdk.MaskedInt{Value: &expMonth},
			ExpirationYear:  mpsdk.MaskedInt{Value: &expYear},
			Cardholder: mpsdk.CardholderResponse{
				Name: "APRO Test User",
			},
		},
		FeeDetails: []mpsdk.FeeDetailResponse{
			{Type: "commission", FeePayer: "collector", Amount: 3.5},
		},
	}, nil)

	resp, err := svc.GetPaymentStatusFromMP(ctx, "1351279383")

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, 1351279383, resp.ID)
	assert.Equal(t, "approved", resp.Status)
	assert.Equal(t, "accredited", resp.StatusDetail)
	assert.Equal(t, float64(1000), resp.TransactionAmount)
	assert.Equal(t, "ARS", resp.CurrencyID)
	assert.Equal(t, "master", resp.PaymentMethodID)
	assert.Equal(t, "buyer@test.com", resp.Payer.Email)
	assert.Equal(t, "0604", resp.Card.LastFourDigits)
	assert.Equal(t, "11", resp.Card.ExpirationMonth)
	assert.Equal(t, "2030", resp.Card.ExpirationYear)
	assert.Equal(t, "APRO Test User", resp.Card.CardholderName)
	assert.Len(t, resp.FeeDetails, 1)
	assert.Equal(t, float64(3.5), resp.FeeDetails[0].Amount)
}

func TestGetPaymentStatusFromMP_InvalidID(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()

	resp, err := svc.GetPaymentStatusFromMP(ctx, "not-a-number")

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "invalid payment ID")
}

func TestGetPaymentStatusFromMP_NotOwner_ReturnsNotFoundWithoutMP(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(200))
	localPayment := &dbs.Payment{ID: 7, PaymentID: "1351279383", UserID: int64Ptr(100)}

	dao.On("FindByPaymentID", ctx, "1351279383").Return(localPayment, nil)

	resp, err := svc.GetPaymentStatusFromMP(ctx, "1351279383")

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "payment not found")
	dao.AssertNotCalled(t, "FindByExternalReference")
	client.AssertNotCalled(t, "GetPayment")
}

func TestGetPaymentStatusFromMP_UnknownLocalPayment_ReturnsNotFoundWithoutMP(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))

	dao.On("FindByPaymentID", ctx, "1351279383").Return(nil, nil)
	dao.On("FindByExternalReference", ctx, "1351279383").Return(nil, nil)

	resp, err := svc.GetPaymentStatusFromMP(ctx, "1351279383")

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "payment not found")
	dao.AssertNumberOfCalls(t, "FindByExternalReference", 1)
	client.AssertNotCalled(t, "GetPayment")
}

func TestGetPaymentStatusFromMP_FallsBackToExternalReferenceAndAllowsOwner(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))

	dao.On("FindByPaymentID", ctx, "1351279383").Return(nil, nil)
	dao.On("FindByExternalReference", ctx, "1351279383").Return(&dbs.Payment{ID: 7, PaymentID: "1351279383", UserID: int64Ptr(100)}, nil)
	client.On("GetPayment", ctx, "test-access-token", 1351279383).Return(&mpsdk.Response{ID: 1351279383, Status: "approved"}, nil)

	resp, err := svc.GetPaymentStatusFromMP(ctx, "1351279383")

	assert.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
}

func TestGetPaymentStatus_PayerViaInstallment_PollOK(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	insID := int64(42)
	var installmentLookups int
	installDao := &mockInstallmentDao{
		findByIDFn: func(_ *gin.Context, id int64) (*dbs.Installment, error) {
			installmentLookups++
			return &dbs.Installment{ID: id, UserID: 100}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	// Flujo real (ProcessPayment): UserID queda nil y la propiedad del pagador
	// vive en installments.user_id.
	paymentRecord := &dbs.Payment{ID: 1, PaymentID: "12345", Status: "approved", InstallmentID: &insID}

	dao.On("FindByID", ctx, int64(1)).Return(paymentRecord, nil)
	client.On("GetPayment", ctx, "test-access-token", 12345).Return(&mpsdk.Response{ID: 12345, Status: "approved"}, nil)

	resp, err := svc.GetPaymentStatus(ctx, 1)

	assert.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
	assert.Equal(t, 1, installmentLookups)
}

func TestGetPaymentStatus_PayerViaInstallmentOfAnotherUser_NotFound(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	insID := int64(42)
	installDao := &mockInstallmentDao{
		findByIDFn: func(_ *gin.Context, id int64) (*dbs.Installment, error) {
			return &dbs.Installment{ID: id, UserID: 100}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(200))
	paymentRecord := &dbs.Payment{ID: 1, Status: "approved", UserID: int64Ptr(300), InstallmentID: &insID}

	dao.On("FindByID", ctx, int64(1)).Return(paymentRecord, nil)

	resp, err := svc.GetPaymentStatus(ctx, 1)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "payment not found")
	client.AssertNotCalled(t, "GetPayment")
}

func TestGetPaymentStatus_NoAuthInContext_ReturnsNotFoundWithoutInstallmentQuery(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	var installmentLookups int
	installDao := &mockInstallmentDao{
		findByIDFn: func(_ *gin.Context, id int64) (*dbs.Installment, error) {
			installmentLookups++
			return &dbs.Installment{ID: id, UserID: 100}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	paymentRecord := &dbs.Payment{ID: 1, Status: "approved"}

	dao.On("FindByID", ctx, int64(1)).Return(paymentRecord, nil)

	resp, err := svc.GetPaymentStatus(ctx, 1)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "payment not found")
	assert.Equal(t, 0, installmentLookups)
	client.AssertNotCalled(t, "GetPayment")
}

func TestGetPaymentStatusFromMP_SellerSeesPayment(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(77))
	dao.On("FindByPaymentID", ctx, "1351279383").Return(&dbs.Payment{ID: 7, PaymentID: "1351279383", UserID: int64Ptr(100), SellerUserID: int64Ptr(77)}, nil)
	client.On("GetPayment", ctx, "test-access-token", 1351279383).Return(&mpsdk.Response{ID: 1351279383, Status: "approved"}, nil)

	resp, err := svc.GetPaymentStatusFromMP(ctx, "1351279383")

	assert.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "approved", resp.Status)
}

func TestGetPaymentStatusFromMP_ExternalRefMismatch_ReturnsNotFound(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))

	dao.On("FindByPaymentID", ctx, "1351279383").Return(nil, nil)
	dao.On("FindByExternalReference", ctx, "1351279383").Return(&dbs.Payment{ID: 7, PaymentID: "999"}, nil)

	resp, err := svc.GetPaymentStatusFromMP(ctx, "1351279383")

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "payment not found")
	client.AssertNotCalled(t, "GetPayment")
}

func TestHandleWebhook_IgnoresNonPaymentType(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{
		Type: "merchant_order",
		Data: struct {
			ID string `json:"id"`
		}{ID: "123"},
	}

	err := svc.HandleWebhook(ctx, notification)

	assert.NoError(t, err)
	dao.AssertNotCalled(t, "FindByPaymentID")
}

func TestHandleWebhook_MissingDataID(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{
		Type: "payment",
		Data: struct {
			ID string `json:"id"`
		}{ID: ""},
	}

	err := svc.HandleWebhook(ctx, notification)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "missing data.id")
}

func TestHandleWebhook_Success(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{
		Type: "payment",
		Data: struct {
			ID string `json:"id"`
		}{ID: "12345"},
	}

	paymentRecord := &dbs.Payment{
		ID:        1,
		PaymentID: "12345",
		Status:    "pending",
	}

	client.On("GetPayment", ctx, "test-access-token", 12345).Return(&mpsdk.Response{
		ID:           12345,
		Status:       "approved",
		StatusDetail: "accredited",
	}, nil)
	dao.On("FindByPaymentID", ctx, "12345").Return(paymentRecord, nil)
	dao.On("UpdateStatus", ctx, int64(1), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, int64(1), mock.AnythingOfType("string")).Return(nil)

	err := svc.HandleWebhook(ctx, notification)

	assert.NoError(t, err)
	dao.AssertExpectations(t)
}

func TestHandleWebhook_ApprovedInstallmentUnderpayment_DoesNotMarkPaid(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	insID := int64(77)
	var lookups int
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			lookups++
			return &dbs.Installment{ID: id, UserID: 100, Amount: 1500}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{
		Type: "payment",
		Data: struct {
			ID string `json:"id"`
		}{ID: "60001"},
	}

	paymentRecord := &dbs.Payment{ID: 601, PaymentID: "60001", Status: "pending", InstallmentID: &insID}
	client.On("GetPayment", ctx, "test-access-token", 60001).Return(&mpsdk.Response{
		ID:                60001,
		Status:            "approved",
		StatusDetail:      "accredited",
		TransactionAmount: 1000,
	}, nil)
	dao.On("FindByPaymentID", ctx, "60001").Return(paymentRecord, nil)

	err := svc.HandleWebhook(ctx, notification)

	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrPaymentAmountMismatch), "esperaba ErrPaymentAmountMismatch, tuve: %v", err)
	assert.Equal(t, 1, lookups)
	// El mismatch no debe dejar el pago local como approved.
	dao.AssertNotCalled(t, "UpdateStatus", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	dao.AssertNotCalled(t, "UpdateRawResponse", mock.Anything, mock.Anything, mock.Anything)
	// Y no debe marcar la cuota como paid (el camino de apply crea sus propios DAOs
	// sobre tx, así que acá se cubre con el test Postgres de abajo).
}

func TestHandleWebhook_ApprovedInstallmentLoadFailure_FailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		findFn  func(ctx *gin.Context, id int64) (*dbs.Installment, error)
		wantErr string
	}{
		{
			name: "dao error",
			findFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
				return nil, errors.New("db unavailable")
			},
			wantErr: "error consultando cuota",
		},
		{
			name: "dao returns nil",
			findFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
				return nil, nil
			},
			wantErr: "cuota no encontrada",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dao := new(mockPaymentDao)
			client := new(mockMercadoPagoClient)
			insID := int64(88)
			installDao := &mockInstallmentDao{findByIDFn: tc.findFn}
			svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

			ctx := config.GetTestContext()
			notification := payment.WebhookNotification{
				Type: "payment",
				Data: struct {
					ID string `json:"id"`
				}{ID: "70001"},
			}

			paymentRecord := &dbs.Payment{ID: 701, PaymentID: "70001", Status: "pending", InstallmentID: &insID}
			client.On("GetPayment", ctx, "test-access-token", 70001).Return(&mpsdk.Response{
				ID:                70001,
				Status:            "approved",
				StatusDetail:      "accredited",
				TransactionAmount: 1500,
			}, nil)
			dao.On("FindByPaymentID", ctx, "70001").Return(paymentRecord, nil)

			err := svc.HandleWebhook(ctx, notification)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
			// Fail-closed: si no se puede cargar la cuota no se muta el pago local.
			dao.AssertNotCalled(t, "UpdateStatus", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			dao.AssertNotCalled(t, "UpdateRawResponse", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestHandleWebhook_PaymentNotFoundLocally(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{
		Type: "payment",
		Data: struct {
			ID string `json:"id"`
		}{ID: "99999"},
	}

	client.On("GetPayment", ctx, "test-access-token", 99999).Return(&mpsdk.Response{
		ID:     99999,
		Status: "approved",
	}, nil)
	dao.On("FindByPaymentID", ctx, "99999").Return(nil, nil)
	dao.On("FindByExternalReference", ctx, "99999").Return(nil, nil)

	err := svc.HandleWebhook(ctx, notification)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "payment not found locally")
}

func TestHandleWebhook_ApprovedInstallmentUnderpayment_RequiresPostgres(t *testing.T) {
	db := testutils.SetupTestDB(t)

	user := &dbs.User{
		Name:      "Under",
		Surname:   "Pay",
		Email:     "webhook-underpay@test.com",
		DNI:       "30000009",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		Password:  "hashed",
	}
	require.NoError(t, db.Create(user).Error)

	role := &dbs.Role{Name: "entrenador"}
	require.NoError(t, db.Create(role).Error)
	tier := &dbs.Tier{Name: "base", RoleID: role.ID, RoleName: role.Name, Hierarchy: 1, PaymentRequired: false}
	require.NoError(t, db.Create(tier).Error)

	sub := &dbs.UserRoleTierSubscription{
		UserID:     user.ID,
		RoleID:     role.ID,
		TierID:     tier.ID,
		Status:     string(constants.SubscriptionStatusFirstPaymentPending),
		InitAmount: 1500,
		StartDate:  time.Now(),
	}
	subDao := daos.NewTierSubscriptionDao(db)
	require.NoError(t, subDao.Create(nil, sub))

	insDao := daos.NewInstallmentDao(db)
	ins := &dbs.Installment{
		SubscriptionID:    &sub.ID,
		UserID:            user.ID,
		InstallmentNumber: 1,
		Status:            string(constants.InstallmentStatusPending),
		Amount:            1500,
	}
	require.NoError(t, insDao.Create(nil, ins))

	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, db, nil, nil, nil, nil, insDao, nil)

	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{
		Type: "payment",
		Data: struct {
			ID string `json:"id"`
		}{ID: "70001"},
	}
	paymentRecord := &dbs.Payment{ID: 701, PaymentID: "70001", Status: "pending", InstallmentID: &ins.ID}
	client.On("GetPayment", ctx, "test-access-token", 70001).Return(&mpsdk.Response{
		ID:                70001,
		Status:            "approved",
		StatusDetail:      "accredited",
		TransactionAmount: 1000,
	}, nil)
	dao.On("FindByPaymentID", ctx, "70001").Return(paymentRecord, nil)
	// Sin UpdateStatus: el pago local no debe quedar approved si la cuota no se aplica.
	dao.AssertNotCalled(t, "UpdateStatus", mock.Anything, mock.Anything, mock.Anything, mock.Anything)

	err := svc.HandleWebhook(ctx, notification)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrPaymentAmountMismatch), "esperaba ErrPaymentAmountMismatch, tuve: %v", err)

	check, err := insDao.FindByID(nil, ins.ID)
	require.NoError(t, err)
	require.NotNil(t, check)
	assert.Equal(t, string(constants.InstallmentStatusPending), check.Status)
	assert.Nil(t, check.InternalPaymentID)
}

// El precio cambió entre que se inició el pago y que MP lo confirmó: la cuota ya
// vale 2000, pero se cobró lo que se había validado al crear el pago. Se aplica.
func TestHandleWebhook_PriceChangedWhilePaying_AppliesInstallment(t *testing.T) {
	db := testutils.SetupTestDB(t)

	user := &dbs.User{Name: "Test", Surname: "User", Email: "webhook-reprice@test.com", DNI: "30000077",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(user).Error)
	role := &dbs.Role{Name: "entrenador"}
	require.NoError(t, db.Create(role).Error)
	tier := &dbs.Tier{Name: "premium", RoleID: role.ID, RoleName: role.Name, Hierarchy: 3, PaymentRequired: true, TierAmount: 2000}
	require.NoError(t, db.Create(tier).Error)
	sub := &dbs.UserRoleTierSubscription{UserID: user.ID, RoleID: role.ID, TierID: tier.ID,
		Status: string(constants.SubscriptionStatusActive), InitAmount: 2000, PaidInstallments: 1, StartDate: time.Now()}
	require.NoError(t, db.Create(sub).Error)
	ins := &dbs.Installment{SubscriptionID: &sub.ID, UserID: user.ID, InstallmentNumber: 2,
		Status: string(constants.InstallmentStatusPending), Amount: 2000}
	require.NoError(t, db.Create(ins).Error)

	insDao := daos.NewInstallmentDao(db)
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, db, nil, nil, nil, nil, insDao, nil)
	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{Type: "payment"}
	notification.Data.ID = "70077"
	client.On("GetPayment", ctx, "test-access-token", 70077).Return(&mpsdk.Response{
		ID: 70077, Status: "approved", StatusDetail: "accredited", TransactionAmount: 1500}, nil)
	dao.On("FindByPaymentID", ctx, "70077").Return(
		&dbs.Payment{ID: 777, PaymentID: "70077", Status: "in_process", InstallmentID: &ins.ID, Amount: 1500}, nil)
	dao.On("UpdateStatus", ctx, int64(777), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, int64(777), mock.AnythingOfType("string")).Return(nil)

	require.NoError(t, svc.HandleWebhook(ctx, notification))
	paid, err := insDao.FindByID(nil, ins.ID)
	require.NoError(t, err)
	assert.Equal(t, string(constants.InstallmentStatusPaid), paid.Status)
	next, err := insDao.FindNext(nil, sub.ID)
	require.NoError(t, err)
	require.NotNil(t, next)
	assert.Equal(t, 2000.0, next.Amount, "la cuota siguiente sale con el precio vigente")
}

// TestHandleWebhook_ApprovedInstallment_RequiresPostgres cubre el flujo D6/D7 contra
// Postgres real (se skipea si no hay TEST_DB_HOST, ver docs/TESTING.md): un pago
// aprobado de la cuota #1 marca la cuota, activa la suscripción, actualiza el tier
// del rol (base -> pagado) y genera la cuota #2 con su due/blocked date. La segunda
// notificación del webhook (duplicado) no repite el flujo (idempotencia por
// MarkPaidConditional).
func TestHandleWebhook_ApprovedInstallment_RequiresPostgres(t *testing.T) {
	db := testutils.SetupTestDB(t)

	user := &dbs.User{
		Name:      "Test",
		Surname:   "User",
		Email:     "webhook-ins@test.com",
		DNI:       "30000001",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		Password:  "hashed",
	}
	require.NoError(t, db.Create(user).Error)

	role := &dbs.Role{Name: "entrenador"}
	require.NoError(t, db.Create(role).Error)

	base := &dbs.Tier{Name: "base", RoleID: role.ID, RoleName: role.Name, Hierarchy: 1, PaymentRequired: false}
	require.NoError(t, db.Create(base).Error)
	premium := &dbs.Tier{Name: "premium", RoleID: role.ID, RoleName: role.Name, Hierarchy: 2, PaymentRequired: true, TierAmount: 1500}
	require.NoError(t, db.Create(premium).Error)

	urDao := daos.NewUserRoleDao(db)
	require.NoError(t, urDao.Create(nil, &dbs.UserRole{UserID: user.ID, RoleID: role.ID, TierID: base.ID,
		AssignmentDate: time.Now(), Status: "active"}))

	sub := &dbs.UserRoleTierSubscription{
		UserID:     user.ID,
		RoleID:     role.ID,
		TierID:     premium.ID,
		Status:     string(constants.SubscriptionStatusFirstPaymentPending),
		InitAmount: premium.TierAmount,
		StartDate:  time.Now(),
	}
	subDao := daos.NewTierSubscriptionDao(db)
	require.NoError(t, subDao.Create(nil, sub))

	insDao := daos.NewInstallmentDao(db)
	ins := &dbs.Installment{
		SubscriptionID:    &sub.ID,
		UserID:            user.ID,
		InstallmentNumber: 1,
		Status:            string(constants.InstallmentStatusPending),
		Amount:            premium.TierAmount,
	}
	require.NoError(t, insDao.Create(nil, ins))

	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	// installDao lo necesita HandleWebhook (línea 439) para discriminar cuota de
	// tier vs equipo; en el CI corre contra Postgres real (mismo db del setup).
	svc := NewPaymentService(dao, client, db, nil, nil, nil, nil, daos.NewInstallmentDao(db), nil)

	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{
		Type: "payment",
		Data: struct {
			ID string `json:"id"`
		}{ID: "50001"},
	}

	paymentRecord := &dbs.Payment{
		ID:            501,
		PaymentID:     "50001",
		Status:        "pending",
		InstallmentID: &ins.ID,
	}
	client.On("GetPayment", ctx, "test-access-token", 50001).Return(&mpsdk.Response{
		ID:                50001,
		Status:            "approved",
		StatusDetail:      "accredited",
		TransactionAmount: premium.TierAmount,
	}, nil)
	dao.On("FindByPaymentID", ctx, "50001").Return(paymentRecord, nil)
	dao.On("UpdateStatus", ctx, int64(501), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, int64(501), mock.AnythingOfType("string")).Return(nil)

	err := svc.HandleWebhook(ctx, notification)
	assert.NoError(t, err)

	paid, err := insDao.FindByID(nil, ins.ID)
	require.NoError(t, err)
	require.NotNil(t, paid)
	assert.Equal(t, string(constants.InstallmentStatusPaid), paid.Status)
	assert.NotNil(t, paid.InternalPaymentID)
	assert.Equal(t, int64(501), *paid.InternalPaymentID)
	assert.NotNil(t, paid.ExternalPaymentID)
	assert.Equal(t, "50001", *paid.ExternalPaymentID)

	subActive, err := subDao.FindByID(nil, sub.ID)
	require.NoError(t, err)
	require.NotNil(t, subActive)
	assert.Equal(t, string(constants.SubscriptionStatusActive), subActive.Status)
	assert.Equal(t, 1, subActive.PaidInstallments)

	ur, err := urDao.FindByUserAndRole(nil, user.ID, role.ID)
	require.NoError(t, err)
	require.NotNil(t, ur)
	assert.Equal(t, premium.ID, ur.TierID)

	next, err := insDao.FindNext(nil, sub.ID)
	require.NoError(t, err)
	require.NotNil(t, next)
	assert.Equal(t, 2, next.InstallmentNumber)
	assert.Equal(t, string(constants.InstallmentStatusPending), next.Status)
	assert.Equal(t, premium.TierAmount, next.Amount)
	require.NotNil(t, next.DueDate)
	require.NotNil(t, next.BlockedDate)
	expectedDue := subActive.StartDate.AddDate(0, 1, 0)
	assert.True(t, next.DueDate.Equal(expectedDue))
	assert.True(t, next.BlockedDate.Equal(expectedDue.AddDate(0, 0, 7)))

	client.On("GetPayment", ctx, "test-access-token", 50001).Return(&mpsdk.Response{
		ID:                50001,
		Status:            "approved",
		StatusDetail:      "accredited",
		TransactionAmount: premium.TierAmount,
	}, nil)
	dao.On("FindByPaymentID", ctx, "50001").Return(paymentRecord, nil)
	dao.On("UpdateStatus", ctx, int64(501), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, int64(501), mock.AnythingOfType("string")).Return(nil)

	err = svc.HandleWebhook(ctx, notification)
	assert.NoError(t, err)

	next2, err := insDao.FindNext(nil, sub.ID)
	require.NoError(t, err)
	require.NotNil(t, next2)
	assert.Equal(t, 2, next2.InstallmentNumber)

	subAgain, err := subDao.FindByID(nil, sub.ID)
	require.NoError(t, err)
	require.NotNil(t, subAgain)
	assert.Equal(t, 1, subAgain.PaidInstallments)
}

func TestHandleWebhook_ApprovedInstallment_EndsPreviousActiveSub(t *testing.T) {
	db := testutils.SetupTestDB(t)

	user := &dbs.User{
		Name:      "Test",
		Surname:   "User",
		Email:     "webhook-ins-end-old@test.com",
		DNI:       "30000002",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		Password:  "hashed",
	}
	require.NoError(t, db.Create(user).Error)

	role := &dbs.Role{Name: "entrenador"}
	require.NoError(t, db.Create(role).Error)

	base := &dbs.Tier{Name: "base", RoleID: role.ID, RoleName: role.Name, Hierarchy: 1, PaymentRequired: false}
	require.NoError(t, db.Create(base).Error)
	premium := &dbs.Tier{Name: "premium", RoleID: role.ID, RoleName: role.Name, Hierarchy: 2, PaymentRequired: true, TierAmount: 1500}
	require.NoError(t, db.Create(premium).Error)
	medium := &dbs.Tier{Name: "medium", RoleID: role.ID, RoleName: role.Name, Hierarchy: 3, PaymentRequired: true, TierAmount: 900}
	require.NoError(t, db.Create(medium).Error)

	urDao := daos.NewUserRoleDao(db)
	require.NoError(t, urDao.Create(nil, &dbs.UserRole{UserID: user.ID, RoleID: role.ID, TierID: premium.ID,
		AssignmentDate: time.Now(), Status: "active"}))

	subDao := daos.NewTierSubscriptionDao(db)
	// Sub del tier anterior, ya pagada (active): premium.
	oldSub := &dbs.UserRoleTierSubscription{
		UserID:           user.ID,
		RoleID:           role.ID,
		TierID:           premium.ID,
		Status:           string(constants.SubscriptionStatusActive),
		InitAmount:       premium.TierAmount,
		StartDate:        time.Now(),
		PaidInstallments: 2,
	}
	require.NoError(t, subDao.Create(nil, oldSub))

	// Cambio de tier en vuelo: la pending del tier destino convive con la vieja
	// active (los índices parciales nuevos lo permiten).
	newSub := &dbs.UserRoleTierSubscription{
		UserID:     user.ID,
		RoleID:     role.ID,
		TierID:     medium.ID,
		Status:     string(constants.SubscriptionStatusFirstPaymentPending),
		InitAmount: medium.TierAmount,
		StartDate:  time.Now(),
	}
	require.NoError(t, subDao.Create(nil, newSub))

	insDao := daos.NewInstallmentDao(db)
	ins := &dbs.Installment{
		SubscriptionID:    &newSub.ID,
		UserID:            user.ID,
		InstallmentNumber: 1,
		Status:            string(constants.InstallmentStatusPending),
		Amount:            medium.TierAmount,
	}
	require.NoError(t, insDao.Create(nil, ins))

	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, db, nil, nil, nil, nil, insDao, nil)

	ctx := config.GetTestContext()
	notification := payment.WebhookNotification{
		Type: "payment",
		Data: struct {
			ID string `json:"id"`
		}{ID: "50002"},
	}

	paymentRecord := &dbs.Payment{
		ID:            502,
		PaymentID:     "50002",
		Status:        "pending",
		InstallmentID: &ins.ID,
	}
	client.On("GetPayment", ctx, "test-access-token", 50002).Return(&mpsdk.Response{
		ID:                50002,
		Status:            "approved",
		StatusDetail:      "accredited",
		TransactionAmount: medium.TierAmount,
	}, nil)
	dao.On("FindByPaymentID", ctx, "50002").Return(paymentRecord, nil)
	dao.On("UpdateStatus", ctx, int64(502), "approved", "accredited").Return(nil)
	dao.On("UpdateRawResponse", ctx, int64(502), mock.AnythingOfType("string")).Return(nil)

	err := svc.HandleWebhook(ctx, notification)
	assert.NoError(t, err)

	// La vieja (premium) pasó a ended en la misma transacción.
	oldCheck, err := subDao.FindByID(nil, oldSub.ID)
	require.NoError(t, err)
	require.NotNil(t, oldCheck)
	assert.Equal(t, string(constants.SubscriptionStatusEnded), oldCheck.Status)

	// La nueva (medium) quedó active y el tier del usuario se sincronizó.
	newCheck, err := subDao.FindByID(nil, newSub.ID)
	require.NoError(t, err)
	require.NotNil(t, newCheck)
	assert.Equal(t, string(constants.SubscriptionStatusActive), newCheck.Status)
	assert.Equal(t, 1, newCheck.PaidInstallments)

	ur, err := urDao.FindByUserAndRole(nil, user.ID, role.ID)
	require.NoError(t, err)
	require.NotNil(t, ur)
	assert.Equal(t, medium.ID, ur.TierID)

	// No puede haber más de una sub activa para el mismo user+role.
	var activeSubs int64
	require.NoError(t, db.Model(&dbs.UserRoleTierSubscription{}).
		Where("user_id = ? AND role_id = ? AND status = ?", user.ID, role.ID, string(constants.SubscriptionStatusActive)).
		Count(&activeSubs).Error)
	assert.Equal(t, int64(1), activeSubs)
}

func TestCreatePreference_TeamSubscription_SellerPublicKey(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			teamID := int64(20)
			return &dbs.Installment{ID: id, TeamID: &teamID, Amount: 1500}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: id, OwnerID: 3}, nil
		},
	}
	connDao := &mockSellerConnectionDao{
		findByUserAndClFn: func(ctx *gin.Context, userID int64, _ string) (*dbs.SellerConnection, error) {
			return &dbs.SellerConnection{
				UserID:      userID,
				AccessToken: "enc(seller-access)",
				PublicKey:   "TEST-seller-public-key",
				Status:      string(constants.SellerConnectionStatusAuthorized),
			}, nil
		},
	}
	settingDao := &mockPlatformSettingDao{}
	enc := &mockEncryptor{}

	svc := NewPaymentService(dao, client, nil, connDao, teamDao, nil, settingDao, installDao, enc)

	ctx := config.GetTestContext()
	insID := int64(5)
	req := payment.CreatePreferenceRequest{
		Concept:       string(constants.PaymentConceptTeamSubscription),
		Description:   "Cuota equipo",
		InstallmentID: &insID,
		Items: []payment.PreferenceItem{
			{Title: "Mensualidad", Quantity: 1, UnitPrice: 1500},
		},
	}

	dao.On("Create", ctx, mock.AnythingOfType("*dbs.Payment")).Return(nil)
	dao.On("UpdateExternalRef", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)
	client.On("CreatePreference", ctx, "seller-access", mock.AnythingOfType("[]mercadopagoclient.PreferenceItem"), mock.AnythingOfType("string"), "https://test.com/webhook", "75.00", "ARS").Return("pref-team", nil)

	resp, err := svc.CreatePreference(ctx, req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "pref-team", resp.PreferenceID)
	assert.Equal(t, "TEST-seller-public-key", resp.PublicKey)
	dao.AssertExpectations(t)
	client.AssertExpectations(t)
}

// teamSplitDeps arma los mocks de un cobro de equipo con split, con el
// porcentaje de comisión que se pida (change cobros-pendientes-y-vencimientos).
func teamSplitDeps(feePercent float64) (*mockInstallmentDao, *mockTeamDao, *mockSellerConnectionDao, *mockPlatformSettingDao) {
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			teamID := int64(20)
			return &dbs.Installment{ID: id, TeamID: &teamID, UserID: 1, Amount: 1500}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: id, OwnerID: 3}, nil
		},
	}
	connDao := &mockSellerConnectionDao{
		findByUserAndClFn: func(ctx *gin.Context, userID int64, _ string) (*dbs.SellerConnection, error) {
			return &dbs.SellerConnection{UserID: userID, AccessToken: "enc(seller-access)", PublicKey: "TEST-seller-public-key",
				Status: string(constants.SellerConnectionStatusAuthorized)}, nil
		},
	}
	settingDao := &mockPlatformSettingDao{
		getFn: func(ctx *gin.Context, key string, defaultValue float64) (float64, *dbs.PlatformSetting, error) {
			return feePercent, &dbs.PlatformSetting{Key: key}, nil
		},
	}
	return installDao, teamDao, connDao, settingDao
}

// Una comisión que redondea a 0 se guarda como 0, no como NULL: NULL queda
// solo para los pagos sin split (design D1).
func TestCreatePreference_TeamSubscription_ZeroFeeIsStored(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao, teamDao, connDao, settingDao := teamSplitDeps(0.00001)
	svc := NewPaymentService(dao, client, nil, connDao, teamDao, nil, settingDao, installDao, &mockEncryptor{})

	ctx := config.GetTestContext()
	insID := int64(5)
	req := payment.CreatePreferenceRequest{
		Concept: string(constants.PaymentConceptTeamSubscription), Description: "Cuota equipo", InstallmentID: &insID,
		Items: []payment.PreferenceItem{{Title: "Mensualidad", Quantity: 1, UnitPrice: 1500}},
	}
	dao.On("Create", ctx, mock.MatchedBy(func(p *dbs.Payment) bool {
		return p.MarketplaceFee != nil && *p.MarketplaceFee == 0
	})).Return(nil)
	dao.On("UpdateExternalRef", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)
	dao.On("UpdateRawResponse", ctx, mock.AnythingOfType("int64"), mock.AnythingOfType("string")).Return(nil)
	client.On("CreatePreference", ctx, "seller-access", mock.AnythingOfType("[]mercadopagoclient.PreferenceItem"), mock.AnythingOfType("string"), "https://test.com/webhook", "0.00", "ARS").Return("pref-team", nil)

	_, err := svc.CreatePreference(ctx, req)

	require.NoError(t, err)
	dao.AssertExpectations(t)
}

// Sin installment_id, un pago de equipo se rechazaba tarde: salía sin split,
// sin comisión y con el token de Paceron. Ahora es 400 antes de tocar MP (D1).
func TestProcessPayment_TeamSubscription_WithoutInstallmentIsRejected(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao, teamDao, connDao, settingDao := teamSplitDeps(5)
	svc := NewPaymentService(dao, client, nil, connDao, teamDao, nil, settingDao, installDao, &mockEncryptor{})

	ctx := config.GetTestContext()
	_, err := svc.ProcessPayment(ctx, payment.ProcessPaymentRequest{
		Concept: string(constants.PaymentConceptTeamSubscription), Token: "tok", TransactionAmount: 1500,
		PaymentMethodID: "visa", Installments: 1, PayerEmail: "corredor@example.com",
	})

	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrPaymentInvalid), "esperaba ErrPaymentInvalid, tuve: %v", err)
	dao.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	client.AssertNotCalled(t, "CreatePayment", mock.Anything, mock.Anything, mock.Anything)
}

// Matriz de sentinels del flujo CreatePreference (design D4, Gap 16) sobre
// resolveTeamSplitConfig: el mensaje original se preserva y cada falla
// matchea su sentinel con errors.Is. resolveTeamSplitConfig corre ANTES de
// paymentDao.Create, así que en ninguna de estas fallas se crea la fila payment.
func TestCreatePreference_TeamSubscription_ErrorMatrix(t *testing.T) {
	fullInstallment := func() *dbs.Installment {
		teamID := int64(20)
		return &dbs.Installment{ID: 5, TeamID: &teamID, Amount: 1500}
	}

	tests := []struct {
		name          string
		installmentID *int64
		installDao    *mockInstallmentDao
		teamDao       *mockTeamDao
		connDao       *mockSellerConnectionDao
		wantErr       error
		wantMessage   string
	}{
		{
			name:        "installment_id requerido",
			installDao:  &mockInstallmentDao{},
			teamDao:     &mockTeamDao{},
			connDao:     &mockSellerConnectionDao{},
			wantErr:     ErrPaymentInvalid,
			wantMessage: "installment_id requerido para team_subscription",
		},
		{
			name:          "cuota no encontrada",
			installmentID: int64Ptr(5),
			installDao:    &mockInstallmentDao{},
			teamDao:       &mockTeamDao{},
			connDao:       &mockSellerConnectionDao{},
			wantErr:       ErrPaymentInstallmentNotFound,
			wantMessage:   "cuota no encontrada",
		},
		{
			name:          "cuota de tier (sin team)",
			installmentID: int64Ptr(5),
			installDao: &mockInstallmentDao{
				findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
					return &dbs.Installment{ID: id, Amount: 1500}, nil
				},
			},
			teamDao:     &mockTeamDao{},
			connDao:     &mockSellerConnectionDao{},
			wantErr:     ErrPaymentInvalid,
			wantMessage: "la cuota no pertenece a un equipo",
		},
		{
			name:          "equipo no encontrado",
			installmentID: int64Ptr(5),
			installDao: &mockInstallmentDao{
				findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
					return fullInstallment(), nil
				},
			},
			teamDao:     &mockTeamDao{},
			connDao:     &mockSellerConnectionDao{},
			wantErr:     ErrPaymentTeamNotFound,
			wantMessage: "equipo no encontrado",
		},
		{
			name:          "dueño sin conexión MP",
			installmentID: int64Ptr(5),
			installDao: &mockInstallmentDao{
				findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
					return fullInstallment(), nil
				},
			},
			teamDao: &mockTeamDao{
				findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
					return &dbs.Team{ID: id, OwnerID: 3}, nil
				},
			},
			connDao:     &mockSellerConnectionDao{},
			wantErr:     ErrPaymentSellerNotConnected,
			wantMessage: "el entrenador debe conectar su cuenta de Mercado Pago",
		},
		{
			name:          "dueño conectado sin public_key",
			installmentID: int64Ptr(5),
			installDao: &mockInstallmentDao{
				findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
					return fullInstallment(), nil
				},
			},
			teamDao: &mockTeamDao{
				findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
					return &dbs.Team{ID: id, OwnerID: 3}, nil
				},
			},
			connDao: &mockSellerConnectionDao{
				findByUserAndClFn: func(ctx *gin.Context, userID int64, _ string) (*dbs.SellerConnection, error) {
					return &dbs.SellerConnection{
						UserID:      userID,
						AccessToken: "enc(seller-access)",
						Status:      string(constants.SellerConnectionStatusAuthorized),
					}, nil
				},
			},
			wantErr:     ErrPaymentSellerNotConnected,
			wantMessage: "el entrenador debe reconectar su cuenta de Mercado Pago",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dao := new(mockPaymentDao)
			client := new(mockMercadoPagoClient)
			enc := &mockEncryptor{}
			settingDao := &mockPlatformSettingDao{}
			svc := NewPaymentService(dao, client, nil, tt.connDao, tt.teamDao, nil, settingDao, tt.installDao, enc)

			ctx := config.GetTestContext()
			req := payment.CreatePreferenceRequest{
				Concept:       string(constants.PaymentConceptTeamSubscription),
				Description:   "Cuota equipo",
				InstallmentID: tt.installmentID,
				Items: []payment.PreferenceItem{
					{Title: "Mensualidad", Quantity: 1, UnitPrice: 1500},
				},
			}

			resp, err := svc.CreatePreference(ctx, req)

			require.Error(t, err)
			assert.Nil(t, resp)
			assert.True(t, errors.Is(err, tt.wantErr), "esperaba errors.Is(err, %v), tuve: %v", tt.wantErr, err)
			assert.Equal(t, tt.wantMessage, err.Error())
			dao.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
		})
	}
}

// Las fallas de DAO en resolveTeamSplitConfig NO son tipificadas: quedan como
// 500 residual en el controller (sin sentinel).
func TestCreatePreference_TeamSubscription_DaoErrorNotTyped(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	enc := &mockEncryptor{}
	settingDao := &mockPlatformSettingDao{}
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return nil, fmt.Errorf("db down")
		},
	}
	svc := NewPaymentService(dao, client, nil, &mockSellerConnectionDao{}, &mockTeamDao{}, nil, settingDao, installDao, enc)

	ctx := config.GetTestContext()
	insID := int64(5)
	req := payment.CreatePreferenceRequest{
		Concept:       string(constants.PaymentConceptTeamSubscription),
		Description:   "Cuota equipo",
		InstallmentID: &insID,
		Items: []payment.PreferenceItem{
			{Title: "Mensualidad", Quantity: 1, UnitPrice: 1500},
		},
	}

	_, err := svc.CreatePreference(ctx, req)

	require.Error(t, err)
	assert.Equal(t, "error consultando cuota", err.Error())
	assert.False(t, errors.Is(err, ErrPaymentInstallmentNotFound))
	assert.False(t, errors.Is(err, ErrPaymentInvalid))
	dao.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreatePreference_InstallmentAmountMismatch_ReturnsAmountError(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return &dbs.Installment{ID: id, UserID: 100, Amount: 1500}, nil
		},
	}
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	ctx.Set(utils.AuthUserIDKey, int64(100))
	insID := int64(5)

	resp, err := svc.CreatePreference(ctx, payment.CreatePreferenceRequest{
		Concept:       "order",
		Description:   "Cuota con monto adulterado",
		InstallmentID: &insID,
		Items: []payment.PreferenceItem{
			{Title: "Mensualidad", Quantity: 1, UnitPrice: 1000},
		},
	})

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.True(t, errors.Is(err, ErrPaymentAmountMismatch), "esperaba ErrPaymentAmountMismatch, tuve: %v", err)
	dao.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	client.AssertNotCalled(t, "CreatePreference", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestGenerateTestCardToken_Success_IntegratorPublicKey(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	req := payment.TestCardTokenRequest{
		CardNumber:           "5031755734530604",
		ExpirationMonth:      "11",
		ExpirationYear:       "2030",
		SecurityCode:         "123",
		CardholderName:       "APRO Test User",
		IdentificationType:   "DNI",
		IdentificationNumber: "12345678",
	}

	client.On("GenerateCardToken", ctx, "test-public-key",
		"5031755734530604", "11", "2030", "123", "APRO Test User", "DNI", "12345678", "MLA").
		Return("tok_success", nil)

	resp, err := svc.GenerateTestCardToken(ctx, req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "tok_success", resp.Token)
	client.AssertExpectations(t)
}

func TestGenerateTestCardToken_MercadoPagoError(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, nil, nil)

	ctx := config.GetTestContext()
	req := payment.TestCardTokenRequest{
		CardNumber:           "5031755734530604",
		ExpirationMonth:      "11",
		ExpirationYear:       "2030",
		SecurityCode:         "123",
		CardholderName:       "APRO Test User",
		IdentificationType:   "DNI",
		IdentificationNumber: "99999999",
	}

	client.On("GenerateCardToken", ctx, "test-public-key",
		"5031755734530604", "11", "2030", "123", "APRO Test User", "DNI", "99999999", "MLA").
		Return("", fmt.Errorf("mp error"))

	resp, err := svc.GenerateTestCardToken(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "mp error")
	client.AssertExpectations(t)
}

func TestGenerateTestCardToken_TeamSubscription_UsesSellerPublicKey(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			teamID := int64(20)
			return &dbs.Installment{
				ID:     id,
				TeamID: &teamID,
				Amount: 1500,
			}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: id, OwnerID: 3}, nil
		},
	}
	connDao := &mockSellerConnectionDao{
		findByUserAndClFn: func(ctx *gin.Context, userID int64, _ string) (*dbs.SellerConnection, error) {
			return &dbs.SellerConnection{
				UserID:      userID,
				AccessToken: "enc(seller-access)",
				PublicKey:   "TEST-seller-public-key",
				Status:      string(constants.SellerConnectionStatusAuthorized),
			}, nil
		},
	}
	settingDao := &mockPlatformSettingDao{}
	enc := &mockEncryptor{}

	svc := NewPaymentService(dao, client, nil, connDao, teamDao, nil, settingDao, installDao, enc)

	ctx := config.GetTestContext()
	installmentID := int64(5)
	req := payment.TestCardTokenRequest{
		CardNumber:           "5031755734530604",
		ExpirationMonth:      "11",
		ExpirationYear:       "2030",
		SecurityCode:         "123",
		CardholderName:       "APRO Test User",
		IdentificationType:   "DNI",
		IdentificationNumber: "12345678",
		Concept:              string(constants.PaymentConceptTeamSubscription),
		InstallmentID:        &installmentID,
	}

	client.On("GenerateCardToken", ctx, "TEST-seller-public-key",
		"5031755734530604", "11", "2030", "123", "APRO Test User", "DNI", "12345678", "MLA").
		Return("tok_seller", nil)

	resp, err := svc.GenerateTestCardToken(ctx, req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "tok_seller", resp.Token)
	client.AssertExpectations(t)
}

func TestGenerateTestCardToken_TeamSubscription_NonTeamInstallmentErrors(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Installment, error) {
			return &dbs.Installment{ID: id, Amount: 1500}, nil
		},
	}

	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	installmentID := int64(5)
	req := payment.TestCardTokenRequest{
		CardNumber:           "5031755734530604",
		ExpirationMonth:      "11",
		ExpirationYear:       "2030",
		SecurityCode:         "123",
		CardholderName:       "APRO Test User",
		IdentificationType:   "DNI",
		IdentificationNumber: "12345678",
		Concept:              string(constants.PaymentConceptTeamSubscription),
		InstallmentID:        &installmentID,
	}

	resp, err := svc.GenerateTestCardToken(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "no pertenece a un equipo")
}

func TestGenerateTestCardToken_TeamSubscription_InstallmentNotFound(t *testing.T) {
	dao := new(mockPaymentDao)
	client := new(mockMercadoPagoClient)
	installDao := &mockInstallmentDao{}

	svc := NewPaymentService(dao, client, nil, nil, nil, nil, nil, installDao, nil)

	ctx := config.GetTestContext()
	installmentID := int64(999)
	req := payment.TestCardTokenRequest{
		CardNumber:           "5031755734530604",
		ExpirationMonth:      "11",
		ExpirationYear:       "2030",
		SecurityCode:         "123",
		CardholderName:       "APRO Test User",
		IdentificationType:   "DNI",
		IdentificationNumber: "12345678",
		Concept:              string(constants.PaymentConceptTeamSubscription),
		InstallmentID:        &installmentID,
	}

	resp, err := svc.GenerateTestCardToken(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "cuota no encontrada")
}

// TestValidateWebhookSignature_SecretConfigured_PassesThrough: con secret seteado
// el servicio delega tal cual en el validador del SDK (passthrough puro).
func TestValidateWebhookSignature_SecretConfigured_PassesThrough(t *testing.T) {
	client := new(mockMercadoPagoClient)
	client.On("ValidateWebhookSignature", "ts=123,v1=abc", "req-id", "12345", "test-secret").Return(nil)

	// TestMain deja config.MyMP.WebhookSecret = "test-secret".
	svc := NewPaymentService(new(mockPaymentDao), client, nil, nil, nil, nil, nil, nil, nil)

	assert.NoError(t, svc.ValidateWebhookSignature("ts=123,v1=abc", "req-id", "12345"))
	client.AssertExpectations(t)
}

func TestValidateWebhookSignature_SecretConfigured_InvalidSignaturePropagates(t *testing.T) {
	client := new(mockMercadoPagoClient)
	sentinel := errors.New("webhook: invalid signature: SignatureMismatch")
	client.On("ValidateWebhookSignature", "ts=123,v1=deadbeef", "req-id", "12345", "test-secret").Return(sentinel)

	svc := NewPaymentService(new(mockPaymentDao), client, nil, nil, nil, nil, nil, nil, nil)

	assert.ErrorIs(t, svc.ValidateWebhookSignature("ts=123,v1=deadbeef", "req-id", "12345"), sentinel)
}

func TestValidateWebhookSignature_SecretConfigured_MissingSignaturePropagates(t *testing.T) {
	client := new(mockMercadoPagoClient)
	sentinel := errors.New("webhook: invalid signature: MissingSignatureHeader")
	client.On("ValidateWebhookSignature", "", "", "12345", "test-secret").Return(sentinel)

	svc := NewPaymentService(new(mockPaymentDao), client, nil, nil, nil, nil, nil, nil, nil)

	assert.ErrorIs(t, svc.ValidateWebhookSignature("", "", "12345"), sentinel)
}

func TestValidateWebhookSignature_SecretMissing_SkipsValidation(t *testing.T) {
	client := new(mockMercadoPagoClient)
	svc := &paymentService{mpClient: client, webhookSecret: ""}

	assert.NoError(t, svc.ValidateWebhookSignature("ts=123,v1=abc", "req-id", "12345"))
	client.AssertNotCalled(t, "ValidateWebhookSignature", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

// TestValidateWebhookSignature_RealHMAC_SignatureVerification: end-to-end contra
// el validador real del SDK — certifica que el wiring controller→service→SDK es
// el mecanismo ts,v1 correcto (manifest id/request-id/ts firmado con HMAC-SHA256).
func TestValidateWebhookSignature_RealHMAC_SignatureVerification(t *testing.T) {
	secret := "secret-e2e-task7"
	dataID := "12345"
	xReqID := "req-id-abc"
	ts := "1770000000000"

	buildSig := func(dataID, reqID, ts, secret string) string {
		manifest := fmt.Sprintf("id:%s;request-id:%s;ts:%s;", dataID, reqID, ts)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(manifest))
		return fmt.Sprintf("ts=%s,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
	}

	t.Run("valida", func(t *testing.T) {
		svc := &paymentService{mpClient: mercadopagoclient.New(), webhookSecret: secret}
		sig := buildSig(dataID, xReqID, ts, secret)
		assert.NoError(t, svc.ValidateWebhookSignature(sig, xReqID, dataID))
	})

	t.Run("invalida (secret distinto)", func(t *testing.T) {
		svc := &paymentService{mpClient: mercadopagoclient.New(), webhookSecret: secret}
		sig := buildSig(dataID, xReqID, ts, "otro-secret")
		assert.Error(t, svc.ValidateWebhookSignature(sig, xReqID, dataID))
	})

	t.Run("faltante", func(t *testing.T) {
		svc := &paymentService{mpClient: mercadopagoclient.New(), webhookSecret: secret}
		assert.Error(t, svc.ValidateWebhookSignature("", xReqID, dataID))
	})

	t.Run("id incorrecto en manifest (mp user id vs payment id)", func(t *testing.T) {
		svc := &paymentService{mpClient: mercadopagoclient.New(), webhookSecret: secret}
		sig := buildSig("999", xReqID, ts, secret)
		assert.Error(t, svc.ValidateWebhookSignature(sig, xReqID, dataID))
	})
}
