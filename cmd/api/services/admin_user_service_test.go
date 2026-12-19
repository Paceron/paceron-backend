package services

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
)

const adminUserTestActorID = int64(1)
const adminUserTestTargetID = int64(2)

type mockAdminUserDao struct {
	listFn func(ctx *gin.Context, filter daos.AdminUserFilter, limit, offset int) ([]daos.AdminUserRow, int64, error)
}

func (m *mockAdminUserDao) List(ctx *gin.Context, filter daos.AdminUserFilter, limit, offset int) ([]daos.AdminUserRow, int64, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter, limit, offset)
	}
	return nil, 0, nil
}

var _ daos.AdminUserDaoInterface = (*mockAdminUserDao)(nil)

func TestAdminUserService_ListUsers_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewAdminUserService(&mockRoleDao{}, &mockUserRoleDao{}, &mockUserDaoForUserRole{}, &mockAdminUserDao{}, &mockAdminAuditLogDao{})

	_, err := svc.ListUsers(ctx, adminUserTestActorID, daos.AdminUserFilter{}, 1)
	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestAdminUserService_ListUsers_InvalidPage(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminUserTestActorID)
	svc := NewAdminUserService(roleDao, userRoleDao, &mockUserDaoForUserRole{}, &mockAdminUserDao{}, &mockAdminAuditLogDao{})

	_, err := svc.ListUsers(ctx, adminUserTestActorID, daos.AdminUserFilter{}, 0)
	assert.EqualError(t, err, "page debe ser mayor o igual a 1")
}

func TestAdminUserService_ListUsers_Success(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminUserTestActorID)
	createdAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	var capturedFilter daos.AdminUserFilter
	var capturedLimit, capturedOffset int
	adminUserDao := &mockAdminUserDao{
		listFn: func(ctx *gin.Context, filter daos.AdminUserFilter, limit, offset int) ([]daos.AdminUserRow, int64, error) {
			capturedFilter = filter
			capturedLimit = limit
			capturedOffset = offset
			return []daos.AdminUserRow{
				{ID: 10, Name: "Pepe", Surname: "Lota", Email: "pepe@x.com", Status: "active", CreatedAt: createdAt, Roles: []string{"corredor", "admin"}},
			}, 1, nil
		},
	}
	svc := NewAdminUserService(roleDao, userRoleDao, &mockUserDaoForUserRole{}, adminUserDao, &mockAdminAuditLogDao{})

	filter := daos.AdminUserFilter{Status: "active", RoleName: "admin", Query: "pepe"}
	resp, err := svc.ListUsers(ctx, adminUserTestActorID, filter, 2)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, filter, capturedFilter)
	assert.Equal(t, adminUserListPageSize, capturedLimit)
	assert.Equal(t, adminUserListPageSize, capturedOffset) // page 2 -> offset = (2-1)*pageSize
	assert.Equal(t, int64(1), resp.Total)
	assert.Equal(t, 2, resp.Page)
	assert.Equal(t, adminUserListPageSize, resp.PageSize)
	require.Len(t, resp.Users, 1)
	assert.Equal(t, int64(10), resp.Users[0].UserID)
	assert.Equal(t, []string{"corredor", "admin"}, resp.Users[0].Roles)
}

func TestAdminUserService_ChangeStatus_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewAdminUserService(&mockRoleDao{}, &mockUserRoleDao{}, &mockUserDaoForUserRole{}, &mockAdminUserDao{}, &mockAdminAuditLogDao{})

	_, err := svc.ChangeStatus(ctx, adminUserTestActorID, adminUserTestTargetID, "blocked")
	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestAdminUserService_ChangeStatus_TargetNotFound(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminUserTestActorID)
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) { return nil, nil },
	}
	svc := NewAdminUserService(roleDao, userRoleDao, userDao, &mockAdminUserDao{}, &mockAdminAuditLogDao{})

	_, err := svc.ChangeStatus(ctx, adminUserTestActorID, adminUserTestTargetID, "blocked")
	assert.EqualError(t, err, "usuario no encontrado")
}

func TestAdminUserService_ChangeStatus_InvalidStatus(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminUserTestActorID)
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: adminUserTestTargetID, Status: "active"}, nil
		},
	}
	svc := NewAdminUserService(roleDao, userRoleDao, userDao, &mockAdminUserDao{}, &mockAdminAuditLogDao{})

	_, err := svc.ChangeStatus(ctx, adminUserTestActorID, adminUserTestTargetID, "not_a_real_status")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "estado inválido")
}

func TestAdminUserService_ChangeStatus_Success(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminUserTestActorID)
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: adminUserTestTargetID, Name: "Pepe", Email: "pepe@x.com", Status: "active"}, nil
		},
	}
	auditDao := &mockAdminAuditLogDao{}
	svc := NewAdminUserService(roleDao, userRoleDao, userDao, &mockAdminUserDao{}, auditDao)

	resp, err := svc.ChangeStatus(ctx, adminUserTestActorID, adminUserTestTargetID, "blocked")

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "blocked", resp.Status)
	assert.Equal(t, adminUserTestTargetID, resp.UserID)

	require.Len(t, auditDao.created, 1)
	entry := auditDao.created[0]
	assert.Equal(t, adminUserTestActorID, entry.ActorID)
	assert.Equal(t, "user.status_changed", entry.Action)
	assert.Equal(t, "user", entry.EntityType)
	assert.Equal(t, adminUserTestTargetID, entry.EntityID)
	require.NotNil(t, entry.Before)
	require.NotNil(t, entry.After)
	assert.Contains(t, *entry.Before, "active")
	assert.Contains(t, *entry.After, "blocked")
}
