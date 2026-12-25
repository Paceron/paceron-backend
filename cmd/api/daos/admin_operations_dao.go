package daos

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// OnlineUserRow es la proyección de un usuario "conectado ahora" (D4,
// Supervisión operativa) -- last_seen_at dentro de la ventana que resuelve
// el caller (AdminOperationsService).
type OnlineUserRow struct {
	ID         int64
	Name       string
	Surname    string
	Email      string
	LastSeenAt time.Time
}

type AdminOperationsDaoInterface interface {
	CountOnlineSince(ctx *gin.Context, since time.Time) (int64, error)
	// ListOnlineSince devuelve una página de usuarios online + el total que
	// matchean el filtro (sin paginar), igual criterio que AdminUserDao.List.
	ListOnlineSince(ctx *gin.Context, since time.Time, limit, offset int) ([]OnlineUserRow, int64, error)
	CountSignupsSince(ctx *gin.Context, since time.Time) (int64, error)
}

type adminOperationsDao struct {
	DB *gorm.DB
}

func NewAdminOperationsDao(database *gorm.DB) AdminOperationsDaoInterface {
	return &adminOperationsDao{DB: database}
}

func (d *adminOperationsDao) onlineQuery(since time.Time) *gorm.DB {
	return d.DB.Model(&dbs.User{}).Where("last_seen_at >= ?", since)
}

func (d *adminOperationsDao) CountOnlineSince(ctx *gin.Context, since time.Time) (int64, error) {
	var count int64
	if err := d.onlineQuery(since).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("error counting online users: %w", err)
	}
	return count, nil
}

func (d *adminOperationsDao) ListOnlineSince(ctx *gin.Context, since time.Time, limit, offset int) ([]OnlineUserRow, int64, error) {
	total, err := d.CountOnlineSince(ctx, since)
	if err != nil {
		return nil, 0, err
	}

	var rows []OnlineUserRow
	err = d.onlineQuery(since).
		Select("id, name, surname, email, last_seen_at").
		Order("last_seen_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("error listing online users: %w", err)
	}
	return rows, total, nil
}

func (d *adminOperationsDao) CountSignupsSince(ctx *gin.Context, since time.Time) (int64, error) {
	var count int64
	err := d.DB.Model(&dbs.User{}).Where("created_at >= ?", since).Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("error counting signups: %w", err)
	}
	return count, nil
}
