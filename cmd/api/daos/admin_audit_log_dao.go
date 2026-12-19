package daos

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// adminAuditLogListLimit acota cada página de consulta del audit log — es un
// historial que puede crecer sin límite con el tiempo, nunca se trae entero.
const adminAuditLogListLimit = 50

type AdminAuditLogDaoInterface interface {
	Create(ctx *gin.Context, entry *dbs.AdminAuditLog) error
	// List devuelve las últimas entradas, más recientes primero, con filtros
	// opcionales (actorID/action/entityType, 0/"" = sin filtrar por ese campo)
	// y paginación por offset.
	List(ctx *gin.Context, actorID int64, action, entityType string, offset int) ([]dbs.AdminAuditLog, error)
}

type adminAuditLogDao struct {
	DB *gorm.DB
}

func NewAdminAuditLogDao(database *gorm.DB) AdminAuditLogDaoInterface {
	return &adminAuditLogDao{
		DB: database,
	}
}

func (d *adminAuditLogDao) Create(ctx *gin.Context, entry *dbs.AdminAuditLog) error {
	if err := d.DB.Create(entry).Error; err != nil {
		return fmt.Errorf("error creating admin audit log entry: %w", err)
	}
	return nil
}

func (d *adminAuditLogDao) List(ctx *gin.Context, actorID int64, action, entityType string, offset int) ([]dbs.AdminAuditLog, error) {
	query := d.DB.Model(&dbs.AdminAuditLog{})
	if actorID != 0 {
		query = query.Where("actor_user_id = ?", actorID)
	}
	if action != "" {
		query = query.Where("action = ?", action)
	}
	if entityType != "" {
		query = query.Where("entity_type = ?", entityType)
	}

	var entries []dbs.AdminAuditLog
	err := query.Order("created_at DESC").Offset(offset).Limit(adminAuditLogListLimit).Find(&entries).Error
	if err != nil {
		return nil, fmt.Errorf("error listing admin audit log: %w", err)
	}
	return entries, nil
}
