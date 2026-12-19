package daos

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// AdminUserFilter son los filtros opcionales del listado administrativo de
// usuarios (sección 5 de tasks.md, modulo-administrador-sistema) -- campo
// vacío/"" = sin filtrar por ese campo.
type AdminUserFilter struct {
	Status   string
	RoleName string
	Query    string
}

// AdminUserRow es la proyección de un usuario con sus roles ya resueltos
// (ver List) -- /users/search deliberadamente no expone estado de cuenta,
// roles ni fecha de alta; este listado sí, porque es para moderación.
type AdminUserRow struct {
	ID        int64
	Name      string
	Surname   string
	Email     string
	Status    string
	CreatedAt time.Time
	Roles     []string
}

type AdminUserDaoInterface interface {
	// List devuelve una página de usuarios que matchean el filtro, más el
	// total de filas que matchean (sin paginar), para que el caller arme
	// metadata de paginación.
	List(ctx *gin.Context, filter AdminUserFilter, limit, offset int) ([]AdminUserRow, int64, error)
}

type adminUserDao struct {
	DB *gorm.DB
}

func NewAdminUserDao(database *gorm.DB) AdminUserDaoInterface {
	return &adminUserDao{DB: database}
}

func (d *adminUserDao) baseQuery(filter AdminUserFilter) *gorm.DB {
	query := d.DB.Model(&dbs.User{})
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if strings.TrimSpace(filter.Query) != "" {
		pattern := "%" + strings.TrimSpace(filter.Query) + "%"
		query = query.Where("name ILIKE ? OR surname ILIKE ? OR email ILIKE ?", pattern, pattern, pattern)
	}
	if filter.RoleName != "" {
		query = query.Where(
			"EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = users.id AND ur.deleted_at IS NULL AND ur.status = ? AND r.name = ?)",
			"active", filter.RoleName,
		)
	}
	return query
}

func (d *adminUserDao) List(ctx *gin.Context, filter AdminUserFilter, limit, offset int) ([]AdminUserRow, int64, error) {
	var total int64
	if err := d.baseQuery(filter).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("error counting admin users: %w", err)
	}

	var users []dbs.User
	err := d.baseQuery(filter).
		Select("id, name, surname, email, status, created_at").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&users).Error
	if err != nil {
		return nil, 0, fmt.Errorf("error listing admin users: %w", err)
	}

	if len(users) == 0 {
		return []AdminUserRow{}, total, nil
	}

	userIDs := make([]int64, 0, len(users))
	for _, u := range users {
		userIDs = append(userIDs, u.ID)
	}

	rolesByUser, err := d.findRoleNamesByUserIDs(userIDs)
	if err != nil {
		return nil, 0, err
	}

	rows := make([]AdminUserRow, 0, len(users))
	for _, u := range users {
		rows = append(rows, AdminUserRow{
			ID:        u.ID,
			Name:      u.Name,
			Surname:   u.Surname,
			Email:     u.Email,
			Status:    u.Status,
			CreatedAt: u.CreatedAt,
			Roles:     rolesByUser[u.ID],
		})
	}
	return rows, total, nil
}

type userRoleNameRow struct {
	UserID int64
	Name   string
}

// findRoleNamesByUserIDs resuelve los roles activos de un lote de usuarios en
// una sola consulta (flat rows, agrupadas acá) -- mismo criterio que
// ListPermissionNamesByTiers en tier_permission_dao.go: sin un fan-out por
// usuario ni depender de array_agg de Postgres (el driver del proyecto es
// pgx vía gorm.io/driver/postgres, no lib/pq -- evita depender de un scanner
// de arrays no probado contra ese driver).
func (d *adminUserDao) findRoleNamesByUserIDs(userIDs []int64) (map[int64][]string, error) {
	var rows []userRoleNameRow
	err := d.DB.Table("user_roles ur").
		Select("ur.user_id as user_id, r.name as name").
		Joins("JOIN roles r ON r.id = ur.role_id").
		Where("ur.user_id IN ? AND ur.deleted_at IS NULL AND ur.status = ?", userIDs, "active").
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("error finding role names for admin users: %w", err)
	}

	result := make(map[int64][]string, len(userIDs))
	for _, row := range rows {
		result[row.UserID] = append(result[row.UserID], row.Name)
	}
	return result, nil
}
