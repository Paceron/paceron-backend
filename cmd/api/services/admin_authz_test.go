package services

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
)

type mockAdminAuditLogDao struct {
	createFn func(ctx *gin.Context, entry *dbs.AdminAuditLog) error
	listFn   func(ctx *gin.Context, actorID int64, action, entityType string, offset int) ([]dbs.AdminAuditLog, error)
	created  []dbs.AdminAuditLog
}

func (m *mockAdminAuditLogDao) Create(ctx *gin.Context, entry *dbs.AdminAuditLog) error {
	m.created = append(m.created, *entry)
	if m.createFn != nil {
		return m.createFn(ctx, entry)
	}
	return nil
}

func (m *mockAdminAuditLogDao) List(ctx *gin.Context, actorID int64, action, entityType string, offset int) ([]dbs.AdminAuditLog, error) {
	if m.listFn != nil {
		return m.listFn(ctx, actorID, action, entityType, offset)
	}
	return nil, nil
}

var _ daos.AdminAuditLogDaoInterface = (*mockAdminAuditLogDao)(nil)

func TestIsPlatformAdmin_AdminRoleDoesNotExistYet(t *testing.T) {
	ctx := &gin.Context{}
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return nil, nil },
	}
	isAdmin, err := IsPlatformAdmin(ctx, roleDao, &mockUserRoleDao{}, 1)
	require.NoError(t, err)
	assert.False(t, isAdmin)
}

func TestIsPlatformAdmin_UserHasNoAssignment(t *testing.T) {
	ctx := &gin.Context{}
	adminRole := &dbs.Role{ID: 5, Name: "admin"}
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return adminRole, nil },
	}
	userRoleDao := &mockUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) { return nil, nil },
	}
	isAdmin, err := IsPlatformAdmin(ctx, roleDao, userRoleDao, 1)
	require.NoError(t, err)
	assert.False(t, isAdmin)
}

func TestIsPlatformAdmin_InactiveAssignmentDoesNotCount(t *testing.T) {
	ctx := &gin.Context{}
	adminRole := &dbs.Role{ID: 5, Name: "admin"}
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return adminRole, nil },
	}
	userRoleDao := &mockUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
			return &dbs.UserRole{ID: 1, UserID: userID, RoleID: roleID, Status: "inactive"}, nil
		},
	}
	isAdmin, err := IsPlatformAdmin(ctx, roleDao, userRoleDao, 1)
	require.NoError(t, err)
	assert.False(t, isAdmin)
}

func TestIsPlatformAdmin_ActiveAssignment(t *testing.T) {
	ctx := &gin.Context{}
	adminRole := &dbs.Role{ID: 5, Name: "admin"}
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return adminRole, nil },
	}
	userRoleDao := &mockUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
			return &dbs.UserRole{ID: 1, UserID: userID, RoleID: roleID, Status: "active"}, nil
		},
	}
	isAdmin, err := IsPlatformAdmin(ctx, roleDao, userRoleDao, 1)
	require.NoError(t, err)
	assert.True(t, isAdmin)
}

func TestIsPlatformAdmin_RoleDaoError(t *testing.T) {
	ctx := &gin.Context{}
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return nil, assert.AnError },
	}
	isAdmin, err := IsPlatformAdmin(ctx, roleDao, &mockUserRoleDao{}, 1)
	assert.Error(t, err)
	assert.False(t, isAdmin)
}

func TestWriteAdminAuditLog_WritesActorActionAndEntity(t *testing.T) {
	ctx := &gin.Context{}
	auditDao := &mockAdminAuditLogDao{}

	WriteAdminAuditLog(ctx, auditDao, 7, "role.admin_granted", "user", 42, nil, map[string]any{"role": "admin"})

	require.Len(t, auditDao.created, 1)
	entry := auditDao.created[0]
	assert.Equal(t, int64(7), entry.ActorID)
	assert.Equal(t, "role.admin_granted", entry.Action)
	assert.Equal(t, "user", entry.EntityType)
	assert.Equal(t, int64(42), entry.EntityID)
	assert.Nil(t, entry.Before)
	require.NotNil(t, entry.After)
	assert.Contains(t, *entry.After, "admin")
}

// TestWriteAdminAuditLog_DaoErrorDoesNotPanic confirma el criterio best-effort:
// un fallo de escritura del audit log no debe propagarse ni romper el caller.
func TestWriteAdminAuditLog_DaoErrorDoesNotPanic(t *testing.T) {
	ctx := &gin.Context{}
	auditDao := &mockAdminAuditLogDao{
		createFn: func(ctx *gin.Context, entry *dbs.AdminAuditLog) error { return assert.AnError },
	}

	assert.NotPanics(t, func() {
		WriteAdminAuditLog(ctx, auditDao, 7, "role.admin_granted", "user", 42, nil, nil)
	})
}
