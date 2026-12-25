package services

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/tos"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// TosServiceInterface cubre el versionado de ToS con reaceptación bloqueante
// (D6, modulo-administrador-sistema). Las mutaciones/consultas de PUBLICAR y
// listar/ver estadísticas son admin-only (IsPlatformAdmin, mismo criterio que
// AdminFinanceServiceInterface/AdminUserServiceInterface: el check vive en el
// service, no en un middleware de ruta). GetCurrent/Accept son para CUALQUIER
// usuario autenticado -- no llevan ese check.
type TosServiceInterface interface {
	PublishVersion(ctx *gin.Context, actorID int64, req tos.PublishVersionRequest) (*tos.VersionWithStats, error)
	ListVersions(ctx *gin.Context, actorID int64) (*tos.ListVersionsResponse, error)
	GetAcceptanceStats(ctx *gin.Context, actorID int64, versionID int64) (*tos.AcceptanceStatsResponse, error)
	GetCurrent(ctx *gin.Context, userID int64) (*tos.CurrentResponse, error)
	Accept(ctx *gin.Context, userID int64, versionID int64) error
}

type tosService struct {
	roleDao          daos.RoleDaoInterface
	userRoleDao      daos.UserRoleDaoInterface
	dao              daos.TosVersionDaoInterface
	adminAuditLogDao daos.AdminAuditLogDaoInterface
}

func NewTosService(
	roleDao daos.RoleDaoInterface,
	userRoleDao daos.UserRoleDaoInterface,
	dao daos.TosVersionDaoInterface,
	adminAuditLogDao daos.AdminAuditLogDaoInterface,
) TosServiceInterface {
	return &tosService{roleDao: roleDao, userRoleDao: userRoleDao, dao: dao, adminAuditLogDao: adminAuditLogDao}
}

func (s *tosService) requireAdmin(ctx *gin.Context, actorID int64, method string) error {
	isAdmin, err := IsPlatformAdmin(ctx, s.roleDao, s.userRoleDao, actorID)
	if err != nil {
		customlogger.Error(ctx, "error checking admin role for tos versioning", err, customlogger.TagMethod(method))
		return fmt.Errorf("error al verificar permisos")
	}
	if !isAdmin {
		return fmt.Errorf("no sos administrador de la plataforma")
	}
	return nil
}

func (s *tosService) PublishVersion(ctx *gin.Context, actorID int64, req tos.PublishVersionRequest) (*tos.VersionWithStats, error) {
	if err := s.requireAdmin(ctx, actorID, "PublishVersion"); err != nil {
		return nil, err
	}
	if req.VersionLabel == "" || req.Content == "" {
		return nil, fmt.Errorf("version_label y content son obligatorios")
	}

	version := &dbs.TosVersion{VersionLabel: req.VersionLabel, Content: req.Content, PublishedBy: actorID}
	if err := s.dao.Create(ctx, version); err != nil {
		customlogger.Error(ctx, "error creating tos version", err, customlogger.TagMethod("PublishVersion"))
		return nil, fmt.Errorf("error al publicar la versión")
	}

	totalUsers, err := s.dao.CountAllUsers(ctx)
	if err != nil {
		customlogger.Error(ctx, "error counting users after publishing tos version", err, customlogger.TagMethod("PublishVersion"))
		totalUsers = 0
	}

	WriteAdminAuditLog(ctx, s.adminAuditLogDao, actorID, "tos.version_published", "tos_version", version.ID,
		nil, map[string]any{"version_label": version.VersionLabel})

	return &tos.VersionWithStats{
		Version:       toVersionResponse(version),
		AcceptedCount: 0,
		TotalUsers:    totalUsers,
	}, nil
}

func (s *tosService) ListVersions(ctx *gin.Context, actorID int64) (*tos.ListVersionsResponse, error) {
	if err := s.requireAdmin(ctx, actorID, "ListVersions"); err != nil {
		return nil, err
	}

	versions, err := s.dao.ListAll(ctx)
	if err != nil {
		customlogger.Error(ctx, "error listing tos versions", err, customlogger.TagMethod("ListVersions"))
		return nil, fmt.Errorf("error al listar las versiones")
	}

	ids := make([]int64, 0, len(versions))
	for _, v := range versions {
		ids = append(ids, v.ID)
	}
	counts, err := s.dao.CountAcceptancesByVersion(ctx, ids)
	if err != nil {
		customlogger.Error(ctx, "error counting tos acceptances", err, customlogger.TagMethod("ListVersions"))
		return nil, fmt.Errorf("error al listar las versiones")
	}
	totalUsers, err := s.dao.CountAllUsers(ctx)
	if err != nil {
		customlogger.Error(ctx, "error counting all users", err, customlogger.TagMethod("ListVersions"))
		return nil, fmt.Errorf("error al listar las versiones")
	}

	out := make([]tos.VersionWithStats, 0, len(versions))
	for _, v := range versions {
		out = append(out, tos.VersionWithStats{
			Version:       toVersionResponse(&v),
			AcceptedCount: counts[v.ID],
			TotalUsers:    totalUsers,
		})
	}
	return &tos.ListVersionsResponse{Versions: out}, nil
}

func (s *tosService) GetAcceptanceStats(ctx *gin.Context, actorID int64, versionID int64) (*tos.AcceptanceStatsResponse, error) {
	if err := s.requireAdmin(ctx, actorID, "GetAcceptanceStats"); err != nil {
		return nil, err
	}

	version, err := s.dao.GetByID(ctx, versionID)
	if err != nil {
		customlogger.Error(ctx, "error getting tos version", err, customlogger.TagMethod("GetAcceptanceStats"))
		return nil, fmt.Errorf("error al obtener las estadísticas")
	}
	if version == nil {
		return nil, fmt.Errorf("versión no encontrada")
	}

	counts, err := s.dao.CountAcceptancesByVersion(ctx, []int64{versionID})
	if err != nil {
		customlogger.Error(ctx, "error counting tos acceptances", err, customlogger.TagMethod("GetAcceptanceStats"))
		return nil, fmt.Errorf("error al obtener las estadísticas")
	}
	totalUsers, err := s.dao.CountAllUsers(ctx)
	if err != nil {
		customlogger.Error(ctx, "error counting all users", err, customlogger.TagMethod("GetAcceptanceStats"))
		return nil, fmt.Errorf("error al obtener las estadísticas")
	}

	return &tos.AcceptanceStatsResponse{
		VersionID:     versionID,
		AcceptedCount: counts[versionID],
		TotalUsers:    totalUsers,
	}, nil
}

// GetCurrent es para CUALQUIER usuario autenticado -- sin check de admin.
// Version nil + Accepted true cuando todavía no se publicó ninguna versión en
// este ambiente: no hay nada que bloquear antes del primer Publish.
func (s *tosService) GetCurrent(ctx *gin.Context, userID int64) (*tos.CurrentResponse, error) {
	latest, err := s.dao.GetLatest(ctx)
	if err != nil {
		customlogger.Error(ctx, "error getting latest tos version", err, customlogger.TagMethod("GetCurrent"))
		return nil, fmt.Errorf("error al obtener la versión vigente")
	}
	if latest == nil {
		return &tos.CurrentResponse{Version: nil, Accepted: true}, nil
	}

	accepted, err := s.dao.HasAccepted(ctx, userID, latest.ID)
	if err != nil {
		customlogger.Error(ctx, "error checking tos acceptance", err, customlogger.TagMethod("GetCurrent"))
		return nil, fmt.Errorf("error al obtener la versión vigente")
	}

	resp := toVersionResponse(latest)
	return &tos.CurrentResponse{Version: &resp, Accepted: accepted}, nil
}

// Accept es para CUALQUIER usuario autenticado -- sin check de admin. No es
// una acción administrativa (ver spec: "excepto la aceptación de ToS por un
// usuario común"), así que no deja audit log.
func (s *tosService) Accept(ctx *gin.Context, userID int64, versionID int64) error {
	version, err := s.dao.GetByID(ctx, versionID)
	if err != nil {
		customlogger.Error(ctx, "error getting tos version to accept", err, customlogger.TagMethod("Accept"))
		return fmt.Errorf("error al aceptar la versión")
	}
	if version == nil {
		return fmt.Errorf("versión no encontrada")
	}

	if err := s.dao.RecordAcceptance(ctx, userID, versionID); err != nil {
		customlogger.Error(ctx, "error recording tos acceptance", err, customlogger.TagMethod("Accept"))
		return fmt.Errorf("error al aceptar la versión")
	}
	return nil
}

func toVersionResponse(v *dbs.TosVersion) tos.Version {
	return tos.Version{
		ID:           v.ID,
		VersionLabel: v.VersionLabel,
		Content:      v.Content,
		PublishedBy:  v.PublishedBy,
		PublishedAt:  formatUTC(v.PublishedAt),
	}
}
