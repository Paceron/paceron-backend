package daos

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

type TierDaoInterface interface {
	Create(ctx *gin.Context, tier *dbs.Tier) error
	FindByID(ctx *gin.Context, id int64) (*dbs.Tier, error)
	FindByNameAndRole(ctx *gin.Context, name string, roleID int64) (*dbs.Tier, error)
	FindByName(ctx *gin.Context, name string) (*dbs.Tier, error)
	FindByIDs(ctx *gin.Context, ids []int64) ([]dbs.Tier, error)
	FindLowestByRole(ctx *gin.Context, roleID int64) (*dbs.Tier, error)
	FindLowestByRoles(ctx *gin.Context, roleIDs []int64) ([]dbs.Tier, error)
	GetAll(ctx *gin.Context) ([]dbs.Tier, error)
	Update(ctx *gin.Context, tier *dbs.Tier) error
	SoftDelete(ctx *gin.Context, id int64) error
}

type tierDao struct {
	DB *gorm.DB
}

func NewTierDao(database *gorm.DB) TierDaoInterface {
	return &tierDao{
		DB: database,
	}
}

func (d *tierDao) Create(ctx *gin.Context, tier *dbs.Tier) error {
	return d.DB.Create(tier).Error
}

func (d *tierDao) FindByID(ctx *gin.Context, id int64) (*dbs.Tier, error) {
	var tier dbs.Tier
	err := d.DB.Where("id = ? AND deleted_at IS NULL", id).First(&tier).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding tier by id: %w", err)
	}
	return &tier, nil
}

func (d *tierDao) FindByNameAndRole(ctx *gin.Context, name string, roleID int64) (*dbs.Tier, error) {
	var tier dbs.Tier
	err := d.DB.Where("name = ? AND role_id = ? AND deleted_at IS NULL", name, roleID).First(&tier).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding tier by name and role: %w", err)
	}
	return &tier, nil
}

func (d *tierDao) FindByName(ctx *gin.Context, name string) (*dbs.Tier, error) {
	var tier dbs.Tier
	err := d.DB.Where("name = ? AND deleted_at IS NULL", name).First(&tier).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding tier by name: %w", err)
	}
	return &tier, nil
}

// FindByIDs resuelve varios tiers activos en una sola consulta.
func (d *tierDao) FindByIDs(ctx *gin.Context, ids []int64) ([]dbs.Tier, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var tiers []dbs.Tier
	err := d.DB.Where("id IN ? AND deleted_at IS NULL", ids).Find(&tiers).Error
	if err != nil {
		return nil, fmt.Errorf("error finding tiers by ids: %w", err)
	}
	return tiers, nil
}

// FindLowestByRole devuelve el tier base gratuito de menor jerarquía de un rol —
// sirve como tier de acceso inicial cuando se asigna un rol con tier pago (D2).
// El filtro payment_required=false garantiza que el base nunca sea un tier pago;
// si el rol no tiene base gratuito devuelve nil y los flujos fallan cerrado.
func (d *tierDao) FindLowestByRole(ctx *gin.Context, roleID int64) (*dbs.Tier, error) {
	var tier dbs.Tier
	err := d.DB.
		Where("role_id = ? AND deleted_at IS NULL AND payment_required = FALSE", roleID).
		Order("hierarchy ASC, id ASC").
		First(&tier).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding lowest tier by role: %w", err)
	}
	return &tier, nil
}

// FindLowestByRoles es la variante batch de FindLowestByRole: devuelve el tier
// base gratuito de menor jerarquía de cada rol en una sola query (DISTINCT ON de
// Postgres). Los roles sin base gratuito quedan ausentes del resultado.
func (d *tierDao) FindLowestByRoles(ctx *gin.Context, roleIDs []int64) ([]dbs.Tier, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}
	var tiers []dbs.Tier
	err := d.DB.Raw(`
SELECT DISTINCT ON (role_id) *
FROM tiers
WHERE role_id IN ? AND deleted_at IS NULL AND payment_required = FALSE
ORDER BY role_id ASC, hierarchy ASC, id ASC`, roleIDs).Scan(&tiers).Error
	if err != nil {
		return nil, fmt.Errorf("error finding lowest tiers by roles: %w", err)
	}
	return tiers, nil
}

func (d *tierDao) GetAll(ctx *gin.Context) ([]dbs.Tier, error) {
	var tiers []dbs.Tier
	err := d.DB.Where("deleted_at IS NULL").Find(&tiers).Error
	if err != nil {
		return nil, fmt.Errorf("error getting all tiers: %w", err)
	}
	return tiers, nil
}

func (d *tierDao) Update(ctx *gin.Context, tier *dbs.Tier) error {
	return d.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(tier).Error; err != nil {
			return err
		}
		if !tier.PaymentRequired {
			return nil
		}
		return repriceTierSubscriptions(tx, tier.ID, tier.TierAmount)
	})
}

func (d *tierDao) SoftDelete(ctx *gin.Context, id int64) error {
	return d.DB.Model(&dbs.Tier{}).Where("id = ?", id).Update("deleted_at", gorm.Expr("NOW()")).Error
}
