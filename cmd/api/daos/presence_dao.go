package daos

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// PresenceDaoInterface es DELIBERADAMENTE un DAO separado de
// UserDaoInterface (en vez de sumarle un método ahí) -- UserDaoInterface
// tiene decenas de mocks en todo el repo implementando la interfaz
// completa, y este método lo llama TouchLastSeenMiddleware en CADA request
// autenticado, un ciclo de vida distinto al resto de las operaciones de
// usuario. Mismo criterio que RequireAdminRole (middleware nuevo en vez de
// tocar services existentes).
type PresenceDaoInterface interface {
	TouchLastSeen(ctx *gin.Context, userID int64, at time.Time) error
}

type presenceDao struct {
	DB *gorm.DB
}

func NewPresenceDao(database *gorm.DB) PresenceDaoInterface {
	return &presenceDao{DB: database}
}

func (d *presenceDao) TouchLastSeen(ctx *gin.Context, userID int64, at time.Time) error {
	err := contextDB(ctx, d.DB).Model(&dbs.User{}).Where("id = ?", userID).Update("last_seen_at", at).Error
	if err != nil {
		return fmt.Errorf("error touching last_seen_at: %w", err)
	}
	return nil
}
