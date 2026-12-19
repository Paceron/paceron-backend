package services

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/adminuser"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/user"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// adminUserListPageSize es fijo (igual criterio que adminAuditLogListLimit
// en admin_audit_log_dao.go) -- sin page size configurable por query param
// todavía, no hace falta para la v1 del listado.
const adminUserListPageSize = 20

// AdminUserServiceInterface cubre la sección 5 de tasks.md
// (modulo-administrador-sistema): listado administrativo de usuarios y
// moderación de cuentas de terceros. A diferencia de UserServiceInterface
// (self-only), acá el actor SIEMPRE actúa sobre OTRO usuario o solo
// consulta -- mismo criterio que AdminRoleServiceInterface.
type AdminUserServiceInterface interface {
	ListUsers(ctx *gin.Context, actorID int64, filter daos.AdminUserFilter, page int) (*adminuser.ListResponse, error)
	// ChangeStatus reusa el tipo de respuesta del endpoint self-only
	// (user.UserUpdateResponse) -- mismo shape de "usuario después del
	// cambio", solo que acá lo dispara un admin sobre un tercero.
	ChangeStatus(ctx *gin.Context, actorID int64, targetUserID int64, status string) (*user.UserUpdateResponse, error)
}

type adminUserService struct {
	roleDao          daos.RoleDaoInterface
	userRoleDao      daos.UserRoleDaoInterface
	userDao          daos.UserDaoInterface
	adminUserDao     daos.AdminUserDaoInterface
	adminAuditLogDao daos.AdminAuditLogDaoInterface
}

func NewAdminUserService(
	roleDao daos.RoleDaoInterface,
	userRoleDao daos.UserRoleDaoInterface,
	userDao daos.UserDaoInterface,
	adminUserDao daos.AdminUserDaoInterface,
	adminAuditLogDao daos.AdminAuditLogDaoInterface,
) AdminUserServiceInterface {
	return &adminUserService{
		roleDao:          roleDao,
		userRoleDao:      userRoleDao,
		userDao:          userDao,
		adminUserDao:     adminUserDao,
		adminAuditLogDao: adminAuditLogDao,
	}
}

func (s *adminUserService) ListUsers(ctx *gin.Context, actorID int64, filter daos.AdminUserFilter, page int) (*adminuser.ListResponse, error) {
	isAdmin, err := IsPlatformAdmin(ctx, s.roleDao, s.userRoleDao, actorID)
	if err != nil {
		customlogger.Error(ctx, "error checking admin role for user list", err, customlogger.TagMethod("ListUsers"))
		return nil, fmt.Errorf("error al listar usuarios")
	}
	if !isAdmin {
		return nil, fmt.Errorf("no sos administrador de la plataforma")
	}
	if page < 1 {
		return nil, fmt.Errorf("page debe ser mayor o igual a 1")
	}

	offset := (page - 1) * adminUserListPageSize
	rows, total, err := s.adminUserDao.List(ctx, filter, adminUserListPageSize, offset)
	if err != nil {
		customlogger.Error(ctx, "error listing admin users", err, customlogger.TagMethod("ListUsers"))
		return nil, fmt.Errorf("error al listar usuarios")
	}

	users := make([]adminuser.UserRow, 0, len(rows))
	for _, row := range rows {
		users = append(users, adminuser.UserRow{
			UserID:    row.ID,
			Name:      row.Name,
			Surname:   row.Surname,
			Email:     row.Email,
			Status:    row.Status,
			Roles:     row.Roles,
			CreatedAt: row.CreatedAt,
		})
	}

	return &adminuser.ListResponse{Users: users, Total: total, Page: page, PageSize: adminUserListPageSize}, nil
}

func (s *adminUserService) ChangeStatus(ctx *gin.Context, actorID int64, targetUserID int64, status string) (*user.UserUpdateResponse, error) {
	isAdmin, err := IsPlatformAdmin(ctx, s.roleDao, s.userRoleDao, actorID)
	if err != nil {
		customlogger.Error(ctx, "error checking admin role for status change", err, customlogger.TagMethod("ChangeStatus"))
		return nil, fmt.Errorf("error al cambiar el estado")
	}
	if !isAdmin {
		return nil, fmt.Errorf("no sos administrador de la plataforma")
	}

	targetUser, err := s.userDao.FindByID(ctx, targetUserID)
	if err != nil {
		customlogger.Error(ctx, "error finding target user for admin status change", err,
			customlogger.Tag("target_user_id", fmt.Sprintf("%d", targetUserID)),
			customlogger.TagMethod("ChangeStatus"))
		return nil, fmt.Errorf("error al cambiar el estado")
	}
	if targetUser == nil {
		return nil, fmt.Errorf("usuario no encontrado")
	}

	if !constants.IsValidUserStatus(status) {
		return nil, fmt.Errorf("estado inválido: %s. Estados permitidos: %v", status, constants.GetValidUserStatuses())
	}

	previousStatus := targetUser.Status
	if err := s.userDao.UpdateStatus(ctx, targetUserID, status); err != nil {
		customlogger.Error(ctx, "error updating user status as admin", err,
			customlogger.Tag("target_user_id", fmt.Sprintf("%d", targetUserID)),
			customlogger.Tag("status", status),
			customlogger.TagMethod("ChangeStatus"))
		return nil, fmt.Errorf("error al cambiar el estado")
	}
	targetUser.Status = status

	WriteAdminAuditLog(ctx, s.adminAuditLogDao, actorID, "user.status_changed", "user", targetUserID,
		map[string]any{"status": previousStatus}, map[string]any{"status": status})

	return toUserUpdateResponse(targetUser), nil
}
