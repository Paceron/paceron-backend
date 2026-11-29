package daos

import (
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// TeamMembershipDAOInterface expone los chequeos de pertenencia/ownership de
// equipos que comparten varios módulos (attendances, workout_feedback). Encapsulan
// la membresía real del sistema: owner = teams.owner_id (sin soft-delete),
// pertenencia = team_users activo (deleted_at IS NULL).
type TeamMembershipDAOInterface interface {
	// TeamExists indica si existe un team activo (sin soft-delete) con ese id.
	TeamExists(ctx *gin.Context, teamID int64) (bool, error)
	// IsTeamOwner indica si userID es el owner del team (teams.owner_id).
	IsTeamOwner(ctx *gin.Context, teamID, userID int64) (bool, error)
	// ExistsUserInTeamOwnedBy indica si targetUserID pertenece a al menos un team
	// cuyo owner sea ownerUserID.
	ExistsUserInTeamOwnedBy(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error)
	// GetTeamUserRole devuelve el rol (entrenador/corredor) de userID en teamID si
	// la membresía está activa (deleted_at IS NULL). Devuelve "" si no pertenece.
	GetTeamUserRole(ctx *gin.Context, teamID, userID int64) (string, error)
	// EffectiveTeamRole resuelve, en una sola lectura, si el team existe y el rol
	// efectivo de userID: "entrenador" si es owner o miembro entrenador,
	// "corredor" si es miembro corredor, "" si no pertenece. La membresía se
	// evalúa solo por deleted_at (igual que GetTeamUserRole). teamExists=false si
	// el team no existe o está soft-deleteado.
	EffectiveTeamRole(ctx *gin.Context, teamID, userID int64) (role string, teamExists bool, err error)
}

type teamMembershipDao struct {
	DB *gorm.DB
}

// NewTeamMembershipDao crea una nueva instancia de TeamMembershipDao.
func NewTeamMembershipDao(database *gorm.DB) TeamMembershipDAOInterface {
	return &teamMembershipDao{
		DB: database,
	}
}

// TeamExists indica si existe un team activo (sin soft-delete) con ese id.
func (d *teamMembershipDao) TeamExists(ctx *gin.Context, teamID int64) (bool, error) {
	var count int64
	err := contextDB(ctx, d.DB).Model(&dbs.Team{}).
		Where("id = ? AND deleted_at IS NULL", teamID).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("error checking team exists: %w", err)
	}
	return count > 0, nil
}

// IsTeamOwner indica si userID es el owner del team (teams.owner_id).
func (d *teamMembershipDao) IsTeamOwner(ctx *gin.Context, teamID, userID int64) (bool, error) {
	var count int64
	err := contextDB(ctx, d.DB).Model(&dbs.Team{}).
		Where("id = ? AND owner_id = ? AND deleted_at IS NULL", teamID, userID).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("error checking team owner: %w", err)
	}
	return count > 0, nil
}

// ExistsUserInTeamOwnedBy indica si targetUserID pertenece (team_users activo) a
// al menos un team cuyo owner sea ownerUserID. Es la relación que autoriza el
// escenario "entrenador/owner sobre un atleta específico": un owner puede operar
// sobre un atleta solo si ese atleta está en un equipo que él administra.
func (d *teamMembershipDao) ExistsUserInTeamOwnedBy(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) {
	var count int64
	err := contextDB(ctx, d.DB).Model(&dbs.TeamUser{}).
		Joins("JOIN teams ON teams.id = team_users.team_id AND teams.deleted_at IS NULL AND teams.owner_id = ?", ownerUserID).
		Where("team_users.user_id = ? AND team_users.deleted_at IS NULL", targetUserID).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("error checking user in team owned by: %w", err)
	}
	return count > 0, nil
}

// GetTeamUserRole devuelve el rol activo (entrenador/corredor) de userID en teamID.
// Devuelve "" si el usuario no tiene una membresía activa en ese equipo. Aplica el
// mismo criterio de membresía que el resto del módulo: team_users activo
// (deleted_at IS NULL).
func (d *teamMembershipDao) GetTeamUserRole(ctx *gin.Context, teamID, userID int64) (string, error) {
	var member dbs.TeamUser
	err := contextDB(ctx, d.DB).Model(&dbs.TeamUser{}).
		Where("team_id = ? AND user_id = ? AND deleted_at IS NULL", teamID, userID).
		First(&member).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("error getting team user role: %w", err)
	}
	return member.RoleInTeam, nil
}

// effectiveTeamRoleSQL resuelve existencia del team y rol efectivo en la misma
// fila. El FROM sintético garantiza una fila aun sin team, y el LEFT JOIN solo
// trae el team si está vivo: el rol se calcula igual desde team_users, porque la
// secuencia vieja (IsTeamOwner + GetTeamUserRole) devolvía la membresía aunque el
// team estuviera soft-deleteado. El owner vivo gana sobre cualquier fila de
// team_users (puede no tenerla o tenerla con otro rol). ORDER BY tu.id replica el
// First por PK de GetTeamUserRole cuando hay más de una membresía.
const effectiveTeamRoleSQL = `
SELECT q.id,
       CASE WHEN t.id IS NOT NULL AND t.owner_id = ? THEN 'entrenador'
            ELSE COALESCE((SELECT tu.role_in_team
                           FROM team_users tu
                           WHERE tu.team_id = q.id AND tu.user_id = ?
                             AND tu.deleted_at IS NULL
                           ORDER BY tu.id
                           LIMIT 1), '') END AS role,
       (t.id IS NOT NULL) AS team_exists
FROM (SELECT ?::bigint AS id) q
LEFT JOIN teams t ON t.id = q.id AND t.deleted_at IS NULL`

// EffectiveTeamRole devuelve el rol efectivo de userID en teamID junto con si el
// team existe, en una sola query. Reemplaza la secuencia TeamExists + IsTeamOwner
// + GetTeamUserRole de los chequeos de autorización de asistencia. La membresía
// replica el criterio de GetTeamUserRole: deleted_at IS NULL, sin mirar status,
// para no cambiar quién queda autorizado. teamExists solo mira el team vivo; el
// rol puede seguir saliendo de team_users cuando el team está borrado.
func (d *teamMembershipDao) EffectiveTeamRole(ctx *gin.Context, teamID, userID int64) (string, bool, error) {
	var row struct {
		ID         int64  `gorm:"column:id"`
		Role       string `gorm:"column:role"`
		TeamExists bool   `gorm:"column:team_exists"`
	}
	res := contextDB(ctx, d.DB).Raw(effectiveTeamRoleSQL, userID, userID, teamID).Scan(&row)
	if res.Error != nil {
		return "", false, fmt.Errorf("error resolving effective team role: %w", res.Error)
	}
	return row.Role, row.TeamExists, nil
}
