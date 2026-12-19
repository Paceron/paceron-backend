package services

import (
	"errors"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
)

type mockUserTotpSecretDao struct {
	findByUserIDFn func(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error)
	upsertFn       func(ctx *gin.Context, secret *dbs.UserTotpSecret) error
	activateFn     func(ctx *gin.Context, userID int64) error
}

func (m *mockUserTotpSecretDao) FindByUserID(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockUserTotpSecretDao) Upsert(ctx *gin.Context, secret *dbs.UserTotpSecret) error {
	if m.upsertFn != nil {
		return m.upsertFn(ctx, secret)
	}
	return nil
}

func (m *mockUserTotpSecretDao) Activate(ctx *gin.Context, userID int64) error {
	if m.activateFn != nil {
		return m.activateFn(ctx, userID)
	}
	return nil
}

func TestUserTotpService_Enroll_Success(t *testing.T) {
	userDao := &mockUserDaoForQuery{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1, Email: "a@b.com"}, nil
		},
	}
	var saved *dbs.UserTotpSecret
	totpDao := &mockUserTotpSecretDao{
		upsertFn: func(ctx *gin.Context, secret *dbs.UserTotpSecret) error {
			saved = secret
			return nil
		},
	}

	svc := NewUserTotpService(totpDao, userDao, &mockEncryptor{})
	resp, err := svc.Enroll(nil, 1)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.NotEmpty(t, resp.Secret)
	assert.Contains(t, resp.OtpAuthURL, "otpauth://")
	require.NotNil(t, saved)
	assert.Equal(t, int64(1), saved.UserID)
	assert.Equal(t, "enc("+resp.Secret+")", saved.SecretEncrypted)
}

func TestUserTotpService_Enroll_UserNotFound(t *testing.T) {
	userDao := &mockUserDaoForQuery{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return nil, nil
		},
	}

	svc := NewUserTotpService(&mockUserTotpSecretDao{}, userDao, &mockEncryptor{})
	_, err := svc.Enroll(nil, 1)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "usuario no encontrado")
}

func TestUserTotpService_Verify_NoSecretConfigured(t *testing.T) {
	svc := NewUserTotpService(&mockUserTotpSecretDao{}, &mockUserDaoForQuery{}, &mockEncryptor{})
	_, err := svc.Verify(nil, 1, "123456")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "todavía no configuraste el segundo factor")
}

func TestUserTotpService_Verify_InvalidCodeDoesNotActivate(t *testing.T) {
	activateCalls := 0
	totpDao := &mockUserTotpSecretDao{
		findByUserIDFn: func(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error) {
			return &dbs.UserTotpSecret{UserID: 1, SecretEncrypted: "enc(JBSWY3DPEHPK3PXP)", Active: false}, nil
		},
		activateFn: func(ctx *gin.Context, userID int64) error {
			activateCalls++
			return nil
		},
	}

	svc := NewUserTotpService(totpDao, &mockUserDaoForQuery{}, &mockEncryptor{})
	_, err := svc.Verify(nil, 1, "000000")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "código inválido")
	assert.Equal(t, 0, activateCalls)
}

func TestUserTotpService_Verify_ValidCodeActivatesPendingSecret(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)

	activateCalls := 0
	totpDao := &mockUserTotpSecretDao{
		findByUserIDFn: func(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error) {
			return &dbs.UserTotpSecret{UserID: 1, SecretEncrypted: "enc(" + secret + ")", Active: false}, nil
		},
		activateFn: func(ctx *gin.Context, userID int64) error {
			activateCalls++
			return nil
		},
	}

	svc := NewUserTotpService(totpDao, &mockUserDaoForQuery{}, &mockEncryptor{})
	resp, err := svc.Verify(nil, 1, code)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Active)
	assert.Equal(t, 1, activateCalls)
}

// Un secreto ya activo no vuelve a pasar por Activate -- Verify solo gatea.
func TestUserTotpService_Verify_ValidCodeOnAlreadyActiveSecretDoesNotReactivate(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)

	activateCalls := 0
	totpDao := &mockUserTotpSecretDao{
		findByUserIDFn: func(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error) {
			return &dbs.UserTotpSecret{UserID: 1, SecretEncrypted: "enc(" + secret + ")", Active: true}, nil
		},
		activateFn: func(ctx *gin.Context, userID int64) error {
			activateCalls++
			return nil
		},
	}

	svc := NewUserTotpService(totpDao, &mockUserDaoForQuery{}, &mockEncryptor{})
	resp, err := svc.Verify(nil, 1, code)

	require.NoError(t, err)
	assert.True(t, resp.Active)
	assert.Equal(t, 0, activateCalls)
}

func TestUserTotpService_Verify_DecryptError(t *testing.T) {
	totpDao := &mockUserTotpSecretDao{
		findByUserIDFn: func(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error) {
			return &dbs.UserTotpSecret{UserID: 1, SecretEncrypted: "garbage"}, nil
		},
	}
	enc := &mockEncryptor{
		decryptFn: func(ciphertext string) (string, error) {
			return "", errors.New("decrypt failed")
		},
	}

	svc := NewUserTotpService(totpDao, &mockUserDaoForQuery{}, enc)
	_, err := svc.Verify(nil, 1, "123456")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error al verificar el código")
}

func TestUserTotpService_Status_NoSecret(t *testing.T) {
	svc := NewUserTotpService(&mockUserTotpSecretDao{}, &mockUserDaoForQuery{}, &mockEncryptor{})
	resp, err := svc.Status(nil, 1)

	require.NoError(t, err)
	assert.False(t, resp.Active)
}

func TestUserTotpService_Status_PendingSecretIsNotActive(t *testing.T) {
	totpDao := &mockUserTotpSecretDao{
		findByUserIDFn: func(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error) {
			return &dbs.UserTotpSecret{UserID: 1, Active: false}, nil
		},
	}

	svc := NewUserTotpService(totpDao, &mockUserDaoForQuery{}, &mockEncryptor{})
	resp, err := svc.Status(nil, 1)

	require.NoError(t, err)
	assert.False(t, resp.Active)
}

func TestUserTotpService_Status_ActiveSecret(t *testing.T) {
	totpDao := &mockUserTotpSecretDao{
		findByUserIDFn: func(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error) {
			return &dbs.UserTotpSecret{UserID: 1, Active: true}, nil
		},
	}

	svc := NewUserTotpService(totpDao, &mockUserDaoForQuery{}, &mockEncryptor{})
	resp, err := svc.Status(nil, 1)

	require.NoError(t, err)
	assert.True(t, resp.Active)
}
