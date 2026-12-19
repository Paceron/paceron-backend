package services

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/adminrole"
	"simple-arq-golang/cmd/api/domains/dbs"
)

const adminGrantTestActorID = int64(1)
const adminGrantTestTargetID = int64(2)

func newGrantedAdminRole() *dbs.Role {
	return &dbs.Role{ID: 5, Name: "admin"}
}

func TestGrantAdminRole_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	// roleDao/userRoleDao sin configurar: IsPlatformAdmin resuelve false.
	svc := NewAdminRoleService(&mockRoleDao{}, &mockUserRoleDao{}, &mockTierDao{}, &mockUserDaoForUserRole{}, &mockAdminAuditLogDao{})

	err := svc.GrantAdminRole(ctx, adminGrantTestActorID, &adminrole.GrantRequest{TargetUserID: adminGrantTestTargetID})
	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestGrantAdminRole_CannotGrantToSelf(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminGrantTestActorID)
	svc := NewAdminRoleService(roleDao, userRoleDao, &mockTierDao{}, &mockUserDaoForUserRole{}, &mockAdminAuditLogDao{})

	err := svc.GrantAdminRole(ctx, adminGrantTestActorID, &adminrole.GrantRequest{TargetUserID: adminGrantTestActorID})
	assert.EqualError(t, err, "no podés otorgarte el rol admin a vos mismo")
}

func TestGrantAdminRole_TargetUserNotFound(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminGrantTestActorID)
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) { return nil, nil },
	}
	svc := NewAdminRoleService(roleDao, userRoleDao, &mockTierDao{}, userDao, &mockAdminAuditLogDao{})

	err := svc.GrantAdminRole(ctx, adminGrantTestActorID, &adminrole.GrantRequest{TargetUserID: adminGrantTestTargetID})
	assert.EqualError(t, err, "usuario no encontrado")
}

func TestGrantAdminRole_AlreadyAdmin(t *testing.T) {
	ctx := &gin.Context{}
	adminRole := newGrantedAdminRole()
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return adminRole, nil },
	}
	userRoleDao := &mockUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
			if userID == adminGrantTestActorID {
				return &dbs.UserRole{ID: 1, UserID: userID, RoleID: roleID, Status: "active"}, nil
			}
			// El target ya es admin también.
			return &dbs.UserRole{ID: 2, UserID: userID, RoleID: roleID, Status: "active"}, nil
		},
	}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) { return &dbs.User{ID: userID}, nil },
	}
	svc := NewAdminRoleService(roleDao, userRoleDao, &mockTierDao{}, userDao, &mockAdminAuditLogDao{})

	err := svc.GrantAdminRole(ctx, adminGrantTestActorID, &adminrole.GrantRequest{TargetUserID: adminGrantTestTargetID})
	assert.EqualError(t, err, "el usuario ya tiene el rol admin")
}

func TestGrantAdminRole_Success(t *testing.T) {
	ctx := &gin.Context{}
	adminRole := newGrantedAdminRole()
	baseTier := &dbs.Tier{ID: 10, RoleID: adminRole.ID, Name: "base", PaymentRequired: false}

	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return adminRole, nil },
	}
	var createdUserRole *dbs.UserRole
	userRoleDao := &mockUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
			if userID == adminGrantTestActorID {
				return &dbs.UserRole{ID: 1, UserID: userID, RoleID: roleID, Status: "active"}, nil
			}
			return nil, nil // el target todavía no es admin
		},
		createFn: func(ctx *gin.Context, ur *dbs.UserRole) error {
			createdUserRole = ur
			return nil
		},
	}
	tierDao := &mockTierDao{
		findLowestByRoleFn: func(ctx *gin.Context, roleID int64) (*dbs.Tier, error) { return baseTier, nil },
	}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) { return &dbs.User{ID: userID}, nil },
	}
	auditDao := &mockAdminAuditLogDao{}
	svc := NewAdminRoleService(roleDao, userRoleDao, tierDao, userDao, auditDao)

	err := svc.GrantAdminRole(ctx, adminGrantTestActorID, &adminrole.GrantRequest{TargetUserID: adminGrantTestTargetID})
	require.NoError(t, err)

	require.NotNil(t, createdUserRole)
	assert.Equal(t, adminGrantTestTargetID, createdUserRole.UserID)
	assert.Equal(t, adminRole.ID, createdUserRole.RoleID)
	assert.Equal(t, baseTier.ID, createdUserRole.TierID)
	assert.Equal(t, "active", createdUserRole.Status)

	require.Len(t, auditDao.created, 1)
	assert.Equal(t, adminGrantTestActorID, auditDao.created[0].ActorID)
	assert.Equal(t, "role.admin_granted", auditDao.created[0].Action)
	assert.Equal(t, adminGrantTestTargetID, auditDao.created[0].EntityID)
}

func TestRevokeAdminRole_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewAdminRoleService(&mockRoleDao{}, &mockUserRoleDao{}, &mockTierDao{}, &mockUserDaoForUserRole{}, &mockAdminAuditLogDao{})

	err := svc.RevokeAdminRole(ctx, adminGrantTestActorID, adminGrantTestTargetID)
	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestRevokeAdminRole_CannotRevokeSelf(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminGrantTestActorID)
	svc := NewAdminRoleService(roleDao, userRoleDao, &mockTierDao{}, &mockUserDaoForUserRole{}, &mockAdminAuditLogDao{})

	err := svc.RevokeAdminRole(ctx, adminGrantTestActorID, adminGrantTestActorID)
	assert.EqualError(t, err, "no podés revocarte el rol admin a vos mismo")
}

func TestRevokeAdminRole_TargetNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	adminRole := newGrantedAdminRole()
	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return adminRole, nil },
	}
	userRoleDao := &mockUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
			if userID == adminGrantTestActorID {
				return &dbs.UserRole{ID: 1, UserID: userID, RoleID: roleID, Status: "active"}, nil
			}
			return nil, nil
		},
	}
	svc := NewAdminRoleService(roleDao, userRoleDao, &mockTierDao{}, &mockUserDaoForUserRole{}, &mockAdminAuditLogDao{})

	err := svc.RevokeAdminRole(ctx, adminGrantTestActorID, adminGrantTestTargetID)
	assert.EqualError(t, err, "el usuario no tiene el rol admin")
}

func TestRevokeAdminRole_Success(t *testing.T) {
	ctx := &gin.Context{}
	adminRole := newGrantedAdminRole()
	targetAssignment := &dbs.UserRole{ID: 99, UserID: adminGrantTestTargetID, RoleID: adminRole.ID, Status: "active"}

	roleDao := &mockRoleDao{
		findByNameFn: func(ctx *gin.Context, name string) (*dbs.Role, error) { return adminRole, nil },
	}
	var softDeletedID int64
	userRoleDao := &mockUserRoleDao{
		findByUserAndRoleFn: func(ctx *gin.Context, userID, roleID int64) (*dbs.UserRole, error) {
			if userID == adminGrantTestActorID {
				return &dbs.UserRole{ID: 1, UserID: userID, RoleID: roleID, Status: "active"}, nil
			}
			return targetAssignment, nil
		},
		softDeleteFn: func(ctx *gin.Context, id int64) error {
			softDeletedID = id
			return nil
		},
	}
	auditDao := &mockAdminAuditLogDao{}
	svc := NewAdminRoleService(roleDao, userRoleDao, &mockTierDao{}, &mockUserDaoForUserRole{}, auditDao)

	err := svc.RevokeAdminRole(ctx, adminGrantTestActorID, adminGrantTestTargetID)
	require.NoError(t, err)
	assert.Equal(t, targetAssignment.ID, softDeletedID)

	require.Len(t, auditDao.created, 1)
	assert.Equal(t, "role.admin_revoked", auditDao.created[0].Action)
	assert.Equal(t, adminGrantTestTargetID, auditDao.created[0].EntityID)
}
