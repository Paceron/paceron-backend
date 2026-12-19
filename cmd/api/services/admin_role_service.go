package services

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/adminrole"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// AdminRoleServiceInterface gestiona el otorgamiento/revocación del rol admin.
// A diferencia de UserRoleServiceInterface (self-only), acá el actor SIEMPRE
// actúa sobre OTRO usuario — ver D1 del change de OpenSpec
// modulo-administrador-sistema: un admin nunca puede otorgarse/revocarse el
// rol a sí mismo.
type AdminRoleServiceInterface interface {
	GrantAdminRole(ctx *gin.Context, actorID int64, req *adminrole.GrantRequest) error
	RevokeAdminRole(ctx *gin.Context, actorID int64, targetUserID int64) error
}

type adminRoleService struct {
	roleDao          daos.RoleDaoInterface
	userRoleDao      daos.UserRoleDaoInterface
	tierDao          daos.TierDaoInterface
	userDao          daos.UserDaoInterface
	adminAuditLogDao daos.AdminAuditLogDaoInterface
}

func NewAdminRoleService(
	roleDao daos.RoleDaoInterface,
	userRoleDao daos.UserRoleDaoInterface,
	tierDao daos.TierDaoInterface,
	userDao daos.UserDaoInterface,
	adminAuditLogDao daos.AdminAuditLogDaoInterface,
) AdminRoleServiceInterface {
	return &adminRoleService{
		roleDao:          roleDao,
		userRoleDao:      userRoleDao,
		tierDao:          tierDao,
		userDao:          userDao,
		adminAuditLogDao: adminAuditLogDao,
	}
}

func (s *adminRoleService) GrantAdminRole(ctx *gin.Context, actorID int64, req *adminrole.GrantRequest) error {
	isAdmin, err := IsPlatformAdmin(ctx, s.roleDao, s.userRoleDao, actorID)
	if err != nil {
		customlogger.Error(ctx, "error checking admin role for grant", err, customlogger.TagMethod("GrantAdminRole"))
		return fmt.Errorf("error al otorgar el rol admin")
	}
	if !isAdmin {
		return fmt.Errorf("no sos administrador de la plataforma")
	}

	if actorID == req.TargetUserID {
		return fmt.Errorf("no podés otorgarte el rol admin a vos mismo")
	}

	targetUser, err := s.userDao.FindByID(ctx, req.TargetUserID)
	if err != nil {
		customlogger.Error(ctx, "error finding target user for admin grant", err,
			customlogger.Tag("target_user_id", fmt.Sprintf("%d", req.TargetUserID)),
			customlogger.TagMethod("GrantAdminRole"))
		return fmt.Errorf("error al otorgar el rol admin")
	}
	if targetUser == nil {
		return fmt.Errorf("usuario no encontrado")
	}

	adminRoleDB, err := s.roleDao.FindByName(ctx, adminRoleName)
	if err != nil {
		customlogger.Error(ctx, "error resolving admin role for grant", err, customlogger.TagMethod("GrantAdminRole"))
		return fmt.Errorf("error al otorgar el rol admin")
	}
	if adminRoleDB == nil {
		return fmt.Errorf("el rol admin todavía no existe en este ambiente")
	}

	existing, err := s.userRoleDao.FindByUserAndRole(ctx, req.TargetUserID, adminRoleDB.ID)
	if err != nil {
		customlogger.Error(ctx, "error checking existing admin assignment", err, customlogger.TagMethod("GrantAdminRole"))
		return fmt.Errorf("error al otorgar el rol admin")
	}
	if existing != nil && existing.Status == "active" {
		return fmt.Errorf("el usuario ya tiene el rol admin")
	}

	baseTier, err := s.tierDao.FindLowestByRole(ctx, adminRoleDB.ID)
	if err != nil {
		customlogger.Error(ctx, "error finding base tier for admin role", err, customlogger.TagMethod("GrantAdminRole"))
		return fmt.Errorf("error al otorgar el rol admin")
	}
	if baseTier == nil {
		return fmt.Errorf("el tier base del rol admin no existe en este ambiente")
	}

	ur := &dbs.UserRole{
		UserID:         req.TargetUserID,
		RoleID:         adminRoleDB.ID,
		TierID:         baseTier.ID,
		AssignmentDate: time.Now(),
		Status:         "active",
	}
	if err := s.userRoleDao.Create(ctx, ur); err != nil {
		customlogger.Error(ctx, "error creating admin role assignment", err,
			customlogger.Tag("target_user_id", fmt.Sprintf("%d", req.TargetUserID)),
			customlogger.TagMethod("GrantAdminRole"))
		return fmt.Errorf("error al otorgar el rol admin")
	}

	WriteAdminAuditLog(ctx, s.adminAuditLogDao, actorID, "role.admin_granted", "user", req.TargetUserID, nil, map[string]any{"role": adminRoleName})
	return nil
}

func (s *adminRoleService) RevokeAdminRole(ctx *gin.Context, actorID int64, targetUserID int64) error {
	isAdmin, err := IsPlatformAdmin(ctx, s.roleDao, s.userRoleDao, actorID)
	if err != nil {
		customlogger.Error(ctx, "error checking admin role for revoke", err, customlogger.TagMethod("RevokeAdminRole"))
		return fmt.Errorf("error al revocar el rol admin")
	}
	if !isAdmin {
		return fmt.Errorf("no sos administrador de la plataforma")
	}

	if actorID == targetUserID {
		return fmt.Errorf("no podés revocarte el rol admin a vos mismo")
	}

	adminRoleDB, err := s.roleDao.FindByName(ctx, adminRoleName)
	if err != nil {
		customlogger.Error(ctx, "error resolving admin role for revoke", err, customlogger.TagMethod("RevokeAdminRole"))
		return fmt.Errorf("error al revocar el rol admin")
	}
	if adminRoleDB == nil {
		return fmt.Errorf("el rol admin todavía no existe en este ambiente")
	}

	existing, err := s.userRoleDao.FindByUserAndRole(ctx, targetUserID, adminRoleDB.ID)
	if err != nil {
		customlogger.Error(ctx, "error checking existing admin assignment for revoke", err, customlogger.TagMethod("RevokeAdminRole"))
		return fmt.Errorf("error al revocar el rol admin")
	}
	if existing == nil || existing.Status != "active" {
		return fmt.Errorf("el usuario no tiene el rol admin")
	}

	if err := s.userRoleDao.SoftDelete(ctx, existing.ID); err != nil {
		customlogger.Error(ctx, "error revoking admin role", err,
			customlogger.Tag("target_user_id", fmt.Sprintf("%d", targetUserID)),
			customlogger.TagMethod("RevokeAdminRole"))
		return fmt.Errorf("error al revocar el rol admin")
	}

	WriteAdminAuditLog(ctx, s.adminAuditLogDao, actorID, "role.admin_revoked", "user", targetUserID, map[string]any{"role": adminRoleName}, nil)
	return nil
}
