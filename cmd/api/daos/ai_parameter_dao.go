package daos

import (
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// AiParameterDaoInterface accede a la paramétrica del servidor de IA.
type AiParameterDaoInterface interface {
	FindByName(ctx *gin.Context, name string) (*dbs.AiParameter, error)
	// RegisterFailure suma un fallo de conexión y desactiva el registro si llega
	// al tope (numeric_val_two, 10 si es NULL). Devuelve si quedó desactivado.
	RegisterFailure(ctx *gin.Context, id int64) (bool, error)
	ResetFailures(ctx *gin.Context, id int64) error
}

// DefaultAiMaxFailures es el tope de fallos consecutivos cuando numeric_val_two es NULL.
const DefaultAiMaxFailures = 10

type aiParameterDao struct {
	DB *gorm.DB
}

func NewAiParameterDao(database *gorm.DB) AiParameterDaoInterface {
	return &aiParameterDao{DB: database}
}

func (d *aiParameterDao) FindByName(ctx *gin.Context, name string) (*dbs.AiParameter, error) {
	var p dbs.AiParameter
	err := d.DB.Where("name = ?", name).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error finding ai parameter: %w", err)
	}
	return &p, nil
}

// RegisterFailure hace el incremento y la desactivación en un solo UPDATE, así dos
// pedidos que fallan a la vez no pisan la cuenta del otro.
func (d *aiParameterDao) RegisterFailure(ctx *gin.Context, id int64) (bool, error) {
	var p dbs.AiParameter
	err := d.DB.Raw(`
		UPDATE ai_parameters
		SET numeric_val_one = COALESCE(numeric_val_one, 0) + 1,
		    active = active AND COALESCE(numeric_val_one, 0) + 1 < COALESCE(numeric_val_two, ?)
		WHERE id = ?
		RETURNING id, active, numeric_val_one`, DefaultAiMaxFailures, id).Scan(&p).Error
	if err != nil {
		return false, fmt.Errorf("error registering ai failure: %w", err)
	}
	return !p.Active, nil
}

func (d *aiParameterDao) ResetFailures(ctx *gin.Context, id int64) error {
	err := d.DB.Model(&dbs.AiParameter{}).
		Where("id = ? AND COALESCE(numeric_val_one, 0) <> 0", id).
		Update("numeric_val_one", 0).Error
	if err != nil {
		return fmt.Errorf("error resetting ai failures: %w", err)
	}
	return nil
}
