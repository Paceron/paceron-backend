package services

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/platformsettings"
)

type mockPlatformSettingDao struct {
	getFn func(ctx *gin.Context, key string, defaultValue float64) (float64, *dbs.PlatformSetting, error)
	setFn func(ctx *gin.Context, key string, value float64, updatedBy int64) (*dbs.PlatformSetting, error)
}

func (m *mockPlatformSettingDao) Get(ctx *gin.Context, key string, defaultValue float64) (float64, *dbs.PlatformSetting, error) {
	if m.getFn != nil {
		return m.getFn(ctx, key, defaultValue)
	}
	return defaultValue, &dbs.PlatformSetting{Key: key}, nil
}

func (m *mockPlatformSettingDao) Set(ctx *gin.Context, key string, value float64, updatedBy int64) (*dbs.PlatformSetting, error) {
	if m.setFn != nil {
		return m.setFn(ctx, key, value, updatedBy)
	}
	return nil, nil
}

func TestGetMarketplaceFee_Success(t *testing.T) {
	ctx := &gin.Context{}
	updatedAt := time.Now().AddDate(0, 0, -1)

	settingDao := &mockPlatformSettingDao{
		getFn: func(ctx *gin.Context, key string, defaultValue float64) (float64, *dbs.PlatformSetting, error) {
			assert.Equal(t, "marketplace_fee_percent", key)
			assert.Equal(t, 5.0, defaultValue)
			return 8.5, &dbs.PlatformSetting{Key: key, UpdatedAt: updatedAt}, nil
		},
	}
	svc := NewPlatformSettingService(settingDao, &mockUserDaoForUserRole{}, &mockRoleDao{}, &mockUserRoleDao{})

	resp, err := svc.GetMarketplaceFee(ctx)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 8.5, resp.MarketplaceFeePercent)
	assert.Equal(t, updatedAt, *resp.UpdatedAt)
}

func TestGetMarketplaceFee_DaoError(t *testing.T) {
	ctx := &gin.Context{}
	settingDao := &mockPlatformSettingDao{
		getFn: func(ctx *gin.Context, key string, defaultValue float64) (float64, *dbs.PlatformSetting, error) {
			return 0, nil, assert.AnError
		},
	}
	svc := NewPlatformSettingService(settingDao, &mockUserDaoForUserRole{}, &mockRoleDao{}, &mockUserRoleDao{})

	resp, err := svc.GetMarketplaceFee(ctx)
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.EqualError(t, err, "error consultando comisión")
}

// adminAuthzMocks arma un (roleDao, userRoleDao) donde el usuario dado es
// admin activo — reusado por los tests que necesitan llegar más allá del
// chequeo de IsPlatformAdmin dentro de UpdateMarketplaceFee.
func adminAuthzMocks(callerID int64) (*mockRoleDao, *mockUserRoleDao) {
	adminRole := &dbs.Role{ID: 99, Name: "admin"}
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) {
			if name == "admin" {
				return adminRole, nil
			}
			return nil, nil
		},
	}
	userRoleDao := &mockUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
			if userID == callerID && roleID == adminRole.ID {
				return &dbs.UserRole{ID: 1, UserID: userID, RoleID: roleID, Status: "active"}, nil
			}
			return nil, nil
		},
	}
	return roleDao, userRoleDao
}

func TestUpdateMarketplaceFee_Success(t *testing.T) {
	ctx := &gin.Context{}
	updatedAt := time.Now().AddDate(0, 0, -1)

	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: userID}, nil
		},
	}
	updatedBy := int64(7)
	roleDao, userRoleDao := adminAuthzMocks(updatedBy)
	settingDao := &mockPlatformSettingDao{
		setFn: func(ctx *gin.Context, key string, value float64, by int64) (*dbs.PlatformSetting, error) {
			assert.Equal(t, "marketplace_fee_percent", key)
			assert.Equal(t, 10.0, value)
			assert.Equal(t, updatedBy, by)
			return &dbs.PlatformSetting{Key: key, UpdatedBy: &updatedBy, UpdatedAt: updatedAt}, nil
		},
	}
	svc := NewPlatformSettingService(settingDao, userDao, roleDao, userRoleDao)

	resp, err := svc.UpdateMarketplaceFee(ctx, updatedBy, &platformsettings.UpdateMarketplaceFeeRequest{MarketplaceFeePercent: 10.0})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 10.0, resp.MarketplaceFeePercent)
	assert.Equal(t, updatedAt, *resp.UpdatedAt)
}

func TestUpdateMarketplaceFee_OutOfRange(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewPlatformSettingService(&mockPlatformSettingDao{}, &mockUserDaoForUserRole{}, &mockRoleDao{}, &mockUserRoleDao{})

	for _, invalid := range []float64{-1, 101, 100.1} {
		resp, err := svc.UpdateMarketplaceFee(ctx, 1, &platformsettings.UpdateMarketplaceFeeRequest{MarketplaceFeePercent: invalid})
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.EqualError(t, err, "comisión debe estar entre 0 y 100")
	}
}

func TestUpdateMarketplaceFee_UserDaoError(t *testing.T) {
	ctx := &gin.Context{}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return nil, assert.AnError
		},
	}
	svc := NewPlatformSettingService(&mockPlatformSettingDao{}, userDao, &mockRoleDao{}, &mockUserRoleDao{})

	resp, err := svc.UpdateMarketplaceFee(ctx, 1, &platformsettings.UpdateMarketplaceFeeRequest{MarketplaceFeePercent: 10.0})
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.EqualError(t, err, "error consultando usuario")
}

func TestUpdateMarketplaceFee_UserNotFound(t *testing.T) {
	ctx := &gin.Context{}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return nil, nil
		},
	}
	svc := NewPlatformSettingService(&mockPlatformSettingDao{}, userDao, &mockRoleDao{}, &mockUserRoleDao{})

	resp, err := svc.UpdateMarketplaceFee(ctx, 1, &platformsettings.UpdateMarketplaceFeeRequest{MarketplaceFeePercent: 10.0})
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.EqualError(t, err, "usuario no encontrado")
}

// TestUpdateMarketplaceFee_NotAdmin es la regresión directa del TODO que este
// change cierra: antes, cualquier usuario autenticado podía llegar hasta acá.
func TestUpdateMarketplaceFee_NotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: userID}, nil
		},
	}
	// roleDao/userRoleDao por default (sin findByNameFn/findByUserAndRoleFn):
	// IsPlatformAdmin resuelve "no es admin" sin encontrar el rol siquiera.
	svc := NewPlatformSettingService(&mockPlatformSettingDao{}, userDao, &mockRoleDao{}, &mockUserRoleDao{})

	resp, err := svc.UpdateMarketplaceFee(ctx, 1, &platformsettings.UpdateMarketplaceFeeRequest{MarketplaceFeePercent: 10.0})
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.EqualError(t, err, "no tenés permisos para actualizar la configuración")
}

func TestUpdateMarketplaceFee_AdminCheckError(t *testing.T) {
	ctx := &gin.Context{}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: userID}, nil
		},
	}
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) {
			return nil, assert.AnError
		},
	}
	svc := NewPlatformSettingService(&mockPlatformSettingDao{}, userDao, roleDao, &mockUserRoleDao{})

	resp, err := svc.UpdateMarketplaceFee(ctx, 1, &platformsettings.UpdateMarketplaceFeeRequest{MarketplaceFeePercent: 10.0})
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.EqualError(t, err, "error actualizando comisión")
}

func TestUpdateMarketplaceFee_SetDaoError(t *testing.T) {
	ctx := &gin.Context{}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: userID}, nil
		},
	}
	roleDao, userRoleDao := adminAuthzMocks(1)
	settingDao := &mockPlatformSettingDao{
		setFn: func(ctx *gin.Context, key string, value float64, by int64) (*dbs.PlatformSetting, error) {
			return nil, assert.AnError
		},
	}
	svc := NewPlatformSettingService(settingDao, userDao, roleDao, userRoleDao)

	resp, err := svc.UpdateMarketplaceFee(ctx, 1, &platformsettings.UpdateMarketplaceFeeRequest{MarketplaceFeePercent: 10.0})
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.EqualError(t, err, "error actualizando comisión")
}
