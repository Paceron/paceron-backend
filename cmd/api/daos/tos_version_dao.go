package daos

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// TosVersionDaoInterface cubre el versionado de ToS con reaceptación
// bloqueante (D6, modulo-administrador-sistema). Separado de cualquier DAO
// existente -- dominio 100% nuevo, sin interfaz previa que extender.
type TosVersionDaoInterface interface {
	Create(ctx *gin.Context, version *dbs.TosVersion) error
	// ListAll devuelve todas las versiones publicadas, más reciente primero.
	ListAll(ctx *gin.Context) ([]dbs.TosVersion, error)
	// GetLatest es la versión vigente -- la última publicada, o nil si todavía
	// no se publicó ninguna (ambiente nuevo, antes del primer Publish).
	GetLatest(ctx *gin.Context) (*dbs.TosVersion, error)
	GetByID(ctx *gin.Context, id int64) (*dbs.TosVersion, error)
	// CountAcceptancesByVersion agrupa la cantidad de aceptaciones por
	// versión en una sola query (evita N+1 al listar todas las versiones).
	CountAcceptancesByVersion(ctx *gin.Context, versionIDs []int64) (map[int64]int64, error)
	HasAccepted(ctx *gin.Context, userID, versionID int64) (bool, error)
	// RecordAcceptance es idempotente: aceptar dos veces la misma versión no
	// duplica la fila ni falla (ON CONFLICT DO NOTHING sobre el índice único
	// user_id+tos_version_id).
	RecordAcceptance(ctx *gin.Context, userID, versionID int64) error
	// CountAllUsers es el total de usuarios de la plataforma, para mostrar
	// "aceptaron N de TOTAL" en las estadísticas de cada versión.
	CountAllUsers(ctx *gin.Context) (int64, error)
}

type tosVersionDao struct {
	DB *gorm.DB
}

func NewTosVersionDao(database *gorm.DB) TosVersionDaoInterface {
	return &tosVersionDao{DB: database}
}

func (d *tosVersionDao) Create(ctx *gin.Context, version *dbs.TosVersion) error {
	if err := d.DB.Create(version).Error; err != nil {
		return fmt.Errorf("error creating tos version: %w", err)
	}
	return nil
}

func (d *tosVersionDao) ListAll(ctx *gin.Context) ([]dbs.TosVersion, error) {
	var versions []dbs.TosVersion
	// id DESC desempata published_at (dos publicaciones en la misma
	// transacción/mismo instante de reloj no deberían pasar en producción,
	// pero sí en tests dentro de una sola transacción de Postgres) -- id
	// autoincremental ya refleja el orden real de creación.
	if err := d.DB.Order("published_at DESC, id DESC").Find(&versions).Error; err != nil {
		return nil, fmt.Errorf("error listing tos versions: %w", err)
	}
	return versions, nil
}

func (d *tosVersionDao) GetLatest(ctx *gin.Context) (*dbs.TosVersion, error) {
	var version dbs.TosVersion
	err := d.DB.Order("published_at DESC, id DESC").First(&version).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error getting latest tos version: %w", err)
	}
	return &version, nil
}

func (d *tosVersionDao) GetByID(ctx *gin.Context, id int64) (*dbs.TosVersion, error) {
	var version dbs.TosVersion
	err := d.DB.First(&version, id).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error getting tos version by id: %w", err)
	}
	return &version, nil
}

func (d *tosVersionDao) CountAcceptancesByVersion(ctx *gin.Context, versionIDs []int64) (map[int64]int64, error) {
	counts := make(map[int64]int64, len(versionIDs))
	if len(versionIDs) == 0 {
		return counts, nil
	}
	var rows []struct {
		TosVersionID int64
		Count        int64
	}
	err := d.DB.Model(&dbs.UserTosAcceptance{}).
		Select("tos_version_id, COUNT(*) AS count").
		Where("tos_version_id IN ?", versionIDs).
		Group("tos_version_id").
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("error counting tos acceptances by version: %w", err)
	}
	for _, row := range rows {
		counts[row.TosVersionID] = row.Count
	}
	return counts, nil
}

func (d *tosVersionDao) HasAccepted(ctx *gin.Context, userID, versionID int64) (bool, error) {
	var count int64
	err := d.DB.Model(&dbs.UserTosAcceptance{}).
		Where("user_id = ? AND tos_version_id = ?", userID, versionID).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("error checking tos acceptance: %w", err)
	}
	return count > 0, nil
}

func (d *tosVersionDao) RecordAcceptance(ctx *gin.Context, userID, versionID int64) error {
	entry := dbs.UserTosAcceptance{UserID: userID, TosVersionID: versionID}
	err := d.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry).Error
	if err != nil {
		return fmt.Errorf("error recording tos acceptance: %w", err)
	}
	return nil
}

func (d *tosVersionDao) CountAllUsers(ctx *gin.Context) (int64, error) {
	var total int64
	if err := d.DB.Model(&dbs.User{}).Count(&total).Error; err != nil {
		return 0, fmt.Errorf("error counting all users: %w", err)
	}
	return total, nil
}
