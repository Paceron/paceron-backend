package daos

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
)

// TeamUserDaoInterface define las operaciones de acceso a datos para la asociación usuario-equipo.
type TeamUserDaoInterface interface {
	Create(ctx *gin.Context, teamUser *dbs.TeamUser) error
	FindByTeamAndUser(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error)
	FindByTeamID(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error)
	// FindActiveByTeamID devuelve solo las membresías activas (deleted_at IS
	// NULL y status = 'active'). La vista previa pública la usa para no exponer
	// filas inactivas; el roster member-only conserva FindByTeamID.
	FindActiveByTeamID(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error)
	FindByUserID(ctx *gin.Context, userID int64) ([]dbs.TeamUser, error)
	CountActiveByTeam(ctx *gin.Context, teamID int64) (int64, error)
	// CountActiveByTeams cuenta los miembros activos de varios equipos en
	// una sola consulta (GROUP BY team_id) — evita el N+1 al armar la
	// vista de calendario por lotes.
	CountActiveByTeams(ctx *gin.Context, teamIDs []int64) ([]dbs.TeamMemberCount, error)
	CountActiveByTeamExcludingUser(ctx *gin.Context, teamID, excludeUserID int64) (int64, error)
	HasOwnerByTeam(ctx *gin.Context, teamID int64) (bool, error)
	SoftDeleteByTeamID(ctx *gin.Context, teamID int64) error
	SoftDelete(ctx *gin.Context, id int64) error
	IncrementPaidInstallments(ctx *gin.Context, teamUserID int64) error
	ActivateSubscription(ctx *gin.Context, teamUserID int64) error
	SetSubscriptionStatus(ctx *gin.Context, teamUserID int64, status string) error
}

type teamUserDao struct {
	DB *gorm.DB
}

// NewTeamUserDao crea una nueva instancia de TeamUserDao.
func NewTeamUserDao(database *gorm.DB) TeamUserDaoInterface {
	return &teamUserDao{
		DB: database,
	}
}

// Create inserta una nueva asociación usuario-equipo en la base de datos.
func (d *teamUserDao) Create(ctx *gin.Context, teamUser *dbs.TeamUser) error {
	return d.DB.Create(teamUser).Error
}

// FindByTeamAndUser busca una asociación por equipo y usuario, excluyendo las eliminadas lógicamente.
func (d *teamUserDao) FindByTeamAndUser(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
	var teamUser dbs.TeamUser
	err := d.DB.Where("team_id = ? AND user_id = ? AND deleted_at IS NULL", teamID, userID).First(&teamUser).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding team user: %w", err)
	}
	return &teamUser, nil
}

// FindByTeamID devuelve todas las asociaciones activas de un equipo.
func (d *teamUserDao) FindByTeamID(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
	var teamUsers []dbs.TeamUser
	err := d.DB.Where("team_id = ? AND deleted_at IS NULL", teamID).Find(&teamUsers).Error
	if err != nil {
		return nil, fmt.Errorf("error finding team users: %w", err)
	}
	return teamUsers, nil
}

// FindActiveByTeamID devuelve las asociaciones de un equipo con deleted_at NULL
// y status 'active'. Es la variante para la vista previa pública: las filas
// inactivas no se exponen. No filtra por subscription_status, así que una
// membresía con la primera cuota pendiente (subscription_status =
// first_payment_pending) sigue contando, igual que en el roster member-only.
func (d *teamUserDao) FindActiveByTeamID(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
	var teamUsers []dbs.TeamUser
	err := d.DB.Where("team_id = ? AND deleted_at IS NULL AND status = ?", teamID, "active").Find(&teamUsers).Error
	if err != nil {
		return nil, fmt.Errorf("error finding active team users: %w", err)
	}
	return teamUsers, nil
}

// FindByUserID devuelve todas las asociaciones activas de un usuario.
func (d *teamUserDao) FindByUserID(ctx *gin.Context, userID int64) ([]dbs.TeamUser, error) {
	var teamUsers []dbs.TeamUser
	err := d.DB.Where("user_id = ? AND deleted_at IS NULL", userID).Find(&teamUsers).Error
	if err != nil {
		return nil, fmt.Errorf("error finding user teams: %w", err)
	}
	return teamUsers, nil
}

// CountActiveByTeam cuenta los miembros activos de un equipo.
func (d *teamUserDao) CountActiveByTeam(ctx *gin.Context, teamID int64) (int64, error) {
	var count int64
	err := d.DB.Model(&dbs.TeamUser{}).Where("team_id = ? AND deleted_at IS NULL", teamID).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("error counting team members: %w", err)
	}
	return count, nil
}

// CountActiveByTeams cuenta los miembros activos (deleted_at IS NULL) de
// varios equipos en una sola consulta, agrupado por team_id. Los equipos
// sin miembros activos no aparecen en el resultado.
func (d *teamUserDao) CountActiveByTeams(ctx *gin.Context, teamIDs []int64) ([]dbs.TeamMemberCount, error) {
	counts := []dbs.TeamMemberCount{}
	if len(teamIDs) == 0 {
		return counts, nil
	}
	err := d.DB.Model(&dbs.TeamUser{}).
		Select("team_id, COUNT(*) AS count").
		Where("deleted_at IS NULL AND team_id IN ?", teamIDs).
		Group("team_id").
		Order("team_id").
		Find(&counts).Error
	if err != nil {
		return nil, fmt.Errorf("error counting team members by teams: %w", err)
	}
	return counts, nil
}

// CountActiveByTeamExcludingUser cuenta los miembros activos de un equipo, excluyendo
// a un usuario puntual. Se usa para validar si quedan miembros además del propio
// entrenador que está eliminando el equipo.
func (d *teamUserDao) CountActiveByTeamExcludingUser(ctx *gin.Context, teamID, excludeUserID int64) (int64, error) {
	var count int64
	err := d.DB.Model(&dbs.TeamUser{}).
		Where("team_id = ? AND user_id != ? AND deleted_at IS NULL", teamID, excludeUserID).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("error counting team members: %w", err)
	}
	return count, nil
}

// HasOwnerByTeam verifica si un equipo ya tiene un owner asignado.
func (d *teamUserDao) HasOwnerByTeam(ctx *gin.Context, teamID int64) (bool, error) {
	var count int64
	err := d.DB.Model(&dbs.TeamUser{}).Where("team_id = ? AND role_in_team = 'entrenador' AND deleted_at IS NULL", teamID).Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("error checking team owner: %w", err)
	}
	return count > 0, nil
}

// SoftDelete marca una asociación usuario-equipo como eliminada lógicamente.
func (d *teamUserDao) SoftDelete(ctx *gin.Context, id int64) error {
	return d.DB.Model(&dbs.TeamUser{}).Where("id = ?", id).Update("deleted_at", gorm.Expr("NOW()")).Error
}

// SoftDeleteByTeamID marca como eliminadas lógicamente todas las asociaciones
// usuario-equipo activas de un equipo (usado en cascada al eliminar el equipo).
func (d *teamUserDao) SoftDeleteByTeamID(ctx *gin.Context, teamID int64) error {
	return d.DB.Model(&dbs.TeamUser{}).
		Where("team_id = ? AND deleted_at IS NULL", teamID).
		Update("deleted_at", gorm.Expr("NOW()")).Error
}

// IncrementPaidInstallments incrementa el contador denormalizado de cuotas
// pagadas de una membresía de equipo (D10).
func (d *teamUserDao) IncrementPaidInstallments(ctx *gin.Context, teamUserID int64) error {
	return d.DB.Model(&dbs.TeamUser{}).
		Where("id = ? AND deleted_at IS NULL", teamUserID).
		UpdateColumn("paid_installments", gorm.Expr("paid_installments + 1")).Error
}

// ActivateSubscription pasa una membresía de equipo a active (cuota #1 pagada).
func (d *teamUserDao) ActivateSubscription(ctx *gin.Context, teamUserID int64) error {
	return d.DB.Model(&dbs.TeamUser{}).
		Where("id = ?", teamUserID).
		Update("subscription_status", string(constants.SubscriptionStatusActive)).Error
}

// SetSubscriptionStatus setea el estado de suscripción de una membresía de equipo.
func (d *teamUserDao) SetSubscriptionStatus(ctx *gin.Context, teamUserID int64, status string) error {
	return d.DB.Model(&dbs.TeamUser{}).
		Where("id = ?", teamUserID).
		Update("subscription_status", status).Error
}
