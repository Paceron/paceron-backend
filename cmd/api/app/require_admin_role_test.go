package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/utils"
)

type stubRoleDao struct {
	findByNameFn func(ctx *gin.Context, name string) (*dbs.Role, error)
}

func (m *stubRoleDao) Create(ctx *gin.Context, r *dbs.Role) error             { return nil }
func (m *stubRoleDao) FindByID(ctx *gin.Context, id int64) (*dbs.Role, error) { return nil, nil }
func (m *stubRoleDao) FindByIDs(ctx *gin.Context, ids []int64) ([]dbs.Role, error) {
	return nil, nil
}
func (m *stubRoleDao) FindByName(ctx *gin.Context, name string) (*dbs.Role, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(ctx, name)
	}
	return nil, nil
}
func (m *stubRoleDao) Update(ctx *gin.Context, r *dbs.Role) error  { return nil }
func (m *stubRoleDao) SoftDelete(ctx *gin.Context, id int64) error { return nil }
func (m *stubRoleDao) GetAll(ctx *gin.Context) ([]dbs.Role, error) { return nil, nil }

var _ daos.RoleDaoInterface = (*stubRoleDao)(nil)

type stubUserRoleDao struct {
	findByUserAndRoleFn func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error)
}

func (m *stubUserRoleDao) Create(ctx *gin.Context, ur *dbs.UserRole) error { return nil }
func (m *stubUserRoleDao) FindByUserAndRole(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
	if m.findByUserAndRoleFn != nil {
		return m.findByUserAndRoleFn(ctx, userID, roleID)
	}
	return nil, nil
}
func (m *stubUserRoleDao) FindByUserID(ctx *gin.Context, userID int64) ([]dbs.UserRole, error) {
	return nil, nil
}
func (m *stubUserRoleDao) SoftDelete(ctx *gin.Context, id int64) error { return nil }
func (m *stubUserRoleDao) UpdateTier(ctx *gin.Context, userID, roleID, tierID int64) error {
	return nil
}

var _ daos.UserRoleDaoInterface = (*stubUserRoleDao)(nil)

func adminAuthzStubs(adminUserID int64) (daos.RoleDaoInterface, daos.UserRoleDaoInterface) {
	adminRole := &dbs.Role{ID: 99, Name: "admin"}
	roleDao := &stubRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) {
			if name == "admin" {
				return adminRole, nil
			}
			return nil, nil
		},
	}
	userRoleDao := &stubUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
			if userID == adminUserID && roleID == adminRole.ID {
				return &dbs.UserRole{ID: 1, UserID: userID, RoleID: roleID, Status: "active"}, nil
			}
			return nil, nil
		},
	}
	return roleDao, userRoleDao
}

func TestRequireAdminRole_NoAuthContext(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	roleDao, userRoleDao := adminAuthzStubs(1)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/tiers", nil)

	RequireAdminRole(roleDao, userRoleDao)(c)

	assert.Equal(t, http.StatusUnauthorized, response.Code)
	assert.True(t, c.IsAborted())
}

func TestRequireAdminRole_NotAdmin(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	roleDao, userRoleDao := adminAuthzStubs(1)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/tiers", nil)
	c.Set(utils.AuthUserIDKey, int64(2))

	RequireAdminRole(roleDao, userRoleDao)(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
	assert.True(t, c.IsAborted())
}

func TestRequireAdminRole_Admin_CallsNext(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	roleDao, userRoleDao := adminAuthzStubs(1)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/tiers", nil)
	c.Set(utils.AuthUserIDKey, int64(1))

	RequireAdminRole(roleDao, userRoleDao)(c)

	assert.False(t, c.IsAborted())
}

func TestRequireAdminRole_RoleNotSeededYet(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	roleDao := &stubRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return nil, nil },
	}
	userRoleDao := &stubUserRoleDao{}
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request, _ = http.NewRequest(http.MethodPost, "/tiers", nil)
	c.Set(utils.AuthUserIDKey, int64(1))

	RequireAdminRole(roleDao, userRoleDao)(c)

	assert.Equal(t, http.StatusForbidden, response.Code)
	assert.True(t, c.IsAborted())
}
