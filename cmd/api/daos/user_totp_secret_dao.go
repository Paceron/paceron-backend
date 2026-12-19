package daos

import (
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

type UserTotpSecretDaoInterface interface {
	FindByUserID(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error)
	// Upsert crea la fila si no existe, o reemplaza el secreto existente por
	// uno nuevo -- siempre vuelve a quedar pendiente (Active=false,
	// ActivatedAt=nil), sin importar si el reemplazado ya estaba activo.
	Upsert(ctx *gin.Context, secret *dbs.UserTotpSecret) error
	Activate(ctx *gin.Context, userID int64) error
}

type userTotpSecretDao struct {
	DB *gorm.DB
}

func NewUserTotpSecretDao(database *gorm.DB) UserTotpSecretDaoInterface {
	return &userTotpSecretDao{DB: database}
}

func (d *userTotpSecretDao) FindByUserID(ctx *gin.Context, userID int64) (*dbs.UserTotpSecret, error) {
	var secret dbs.UserTotpSecret
	err := d.DB.Where("user_id = ?", userID).First(&secret).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding user totp secret: %w", err)
	}
	return &secret, nil
}

func (d *userTotpSecretDao) Upsert(ctx *gin.Context, secret *dbs.UserTotpSecret) error {
	existing, err := d.FindByUserID(ctx, secret.UserID)
	if err != nil {
		return err
	}
	if existing == nil {
		if err := d.DB.Create(secret).Error; err != nil {
			return fmt.Errorf("error creating user totp secret: %w", err)
		}
		return nil
	}

	existing.SecretEncrypted = secret.SecretEncrypted
	existing.Active = false
	existing.ActivatedAt = nil
	if err := d.DB.Save(existing).Error; err != nil {
		return fmt.Errorf("error updating user totp secret: %w", err)
	}
	secret.ID = existing.ID
	return nil
}

func (d *userTotpSecretDao) Activate(ctx *gin.Context, userID int64) error {
	now := time.Now()
	err := d.DB.Model(&dbs.UserTotpSecret{}).Where("user_id = ?", userID).
		Updates(map[string]interface{}{"active": true, "activated_at": now}).Error
	if err != nil {
		return fmt.Errorf("error activating user totp secret: %w", err)
	}
	return nil
}
