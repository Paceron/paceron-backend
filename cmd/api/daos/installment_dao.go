package daos

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
)

// InstallmentDaoInterface define las operaciones de acceso a datos para las
// cuotas de suscripciones (tabla compartida tier/equipo, arco exclusivo).
type InstallmentDaoInterface interface {
	Create(ctx *gin.Context, installment *dbs.Installment) error
	FindByID(ctx *gin.Context, id int64) (*dbs.Installment, error)
	MarkPaidConditional(ctx *gin.Context, id int64, internalPaymentID *int64, externalPaymentID *string) (bool, error)
	FindPendingBySubscription(ctx *gin.Context, subscriptionID int64) ([]dbs.Installment, error)
	FindNext(ctx *gin.Context, subscriptionID int64) (*dbs.Installment, error)
	CancelPendingBySubscription(ctx *gin.Context, subscriptionID int64) error
	FindPendingByUserTeam(ctx *gin.Context, teamID, userID int64) ([]dbs.Installment, error)
	FindNextByUserTeam(ctx *gin.Context, teamID, userID int64) (*dbs.Installment, error)
	FindPendingByTeam(ctx *gin.Context, teamID int64) ([]dbs.Installment, error)
	EnsurePendingForTeam(ctx *gin.Context, installment *dbs.Installment) (*dbs.Installment, error)
}

type installmentDao struct {
	DB *gorm.DB
}

func NewInstallmentDao(database *gorm.DB) InstallmentDaoInterface {
	return &installmentDao{
		DB: database,
	}
}

func (d *installmentDao) Create(ctx *gin.Context, installment *dbs.Installment) error {
	return d.DB.Create(installment).Error
}

func (d *installmentDao) FindByID(ctx *gin.Context, id int64) (*dbs.Installment, error) {
	var installment dbs.Installment
	err := d.DB.First(&installment, id).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding installment by id: %w", err)
	}
	return &installment, nil
}

// MarkPaidConditional marca la cuota como `paid` solo si sigue en `pending`.
// Devuelve true si el update afectó una fila; false si la cuota ya estaba pagada
// (doble notificación del webhook → operación sin efectos). De paso setea los
// payment ids (interno y externo) que llegan del pago confirmado.
func (d *installmentDao) MarkPaidConditional(ctx *gin.Context, id int64, internalPaymentID *int64, externalPaymentID *string) (bool, error) {
	result := d.DB.Model(&dbs.Installment{}).
		Where("id = ? AND status = ?", id, string(constants.InstallmentStatusPending)).
		Updates(map[string]interface{}{
			"status":              string(constants.InstallmentStatusPaid),
			"internal_payment_id": internalPaymentID,
			"external_payment_id": externalPaymentID,
		})
	if result.Error != nil {
		return false, fmt.Errorf("error marking installment paid: %w", result.Error)
	}
	return result.RowsAffected > 0, nil
}

// FindPendingBySubscription devuelve todas las cuotas pendientes de una
// suscripción — se usa para calcular deuda (cualquiera con blocked_date vencido).
func (d *installmentDao) FindPendingBySubscription(ctx *gin.Context, subscriptionID int64) ([]dbs.Installment, error) {
	var installments []dbs.Installment
	err := d.DB.
		Where("subscription_id = ? AND status = ?", subscriptionID, string(constants.InstallmentStatusPending)).
		Order("installment_number ASC").
		Find(&installments).Error
	if err != nil {
		return nil, fmt.Errorf("error finding pending installments by subscription: %w", err)
	}
	return installments, nil
}

// FindNext devuelve la próxima cuota a pagar de una suscripción (la pendiente de
// menor número). El índice del arco + la unicidad de la pendiente viva la hacen
// determinística en el flujo normal (una sola cuota pendiente por suscripción).
func (d *installmentDao) FindNext(ctx *gin.Context, subscriptionID int64) (*dbs.Installment, error) {
	var installment dbs.Installment
	err := d.DB.
		Where("subscription_id = ? AND status = ?", subscriptionID, string(constants.InstallmentStatusPending)).
		Order("installment_number ASC").
		First(&installment).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding next installment: %w", err)
	}
	return &installment, nil
}

// CancelPendingBySubscription marca como canceled todas las cuotas pendientes
// de una suscripción — se usa al cancelar una sub con primer pago pendiente
// (la cuota #1 deja de ofrecerse como próxima cuota a pagar).
func (d *installmentDao) CancelPendingBySubscription(ctx *gin.Context, subscriptionID int64) error {
	return d.DB.Model(&dbs.Installment{}).
		Where("subscription_id = ? AND status = ?", subscriptionID, string(constants.InstallmentStatusPending)).
		Update("status", string(constants.InstallmentStatusCanceled)).Error
}

// FindPendingByUserTeam devuelve las cuotas pendientes de la membresía de un
// usuario a un equipo (change suscripcion-teams-split).
func (d *installmentDao) FindPendingByUserTeam(ctx *gin.Context, teamID, userID int64) ([]dbs.Installment, error) {
	var installments []dbs.Installment
	err := d.DB.
		Where("team_id = ? AND user_id = ? AND status = ?", teamID, userID, string(constants.InstallmentStatusPending)).
		Order("installment_number ASC").
		Find(&installments).Error
	if err != nil {
		return nil, fmt.Errorf("error finding pending installments by user team: %w", err)
	}
	return installments, nil
}

// FindNextByUserTeam devuelve la próxima cuota a pagar de la membresía de un
// usuario a un equipo (la pendiente de menor número). Cuotas de equipo (change
// suscripcion-teams-split).
func (d *installmentDao) FindNextByUserTeam(ctx *gin.Context, teamID, userID int64) (*dbs.Installment, error) {
	var installment dbs.Installment
	err := d.DB.
		Where("team_id = ? AND user_id = ? AND status = ?", teamID, userID, string(constants.InstallmentStatusPending)).
		Order("installment_number ASC").
		First(&installment).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("error finding next installment by user team: %w", err)
	}
	return &installment, nil
}

// FindPendingByTeam devuelve todas las cuotas pendientes de un equipo en una
// sola consulta, ordenadas para agrupar por usuario sin N+1.
func (d *installmentDao) FindPendingByTeam(ctx *gin.Context, teamID int64) ([]dbs.Installment, error) {
	var installments []dbs.Installment
	err := d.DB.
		Where("team_id = ? AND status = ?", teamID, string(constants.InstallmentStatusPending)).
		Order("user_id ASC, installment_number ASC").
		Find(&installments).Error
	if err != nil {
		return nil, fmt.Errorf("error finding pending installments by team: %w", err)
	}
	return installments, nil
}

// EnsurePendingForTeam devuelve la cuota pendiente del corredor en el equipo, y
// si no hay ninguna crea la recibida. El lock evita que dos lecturas simultáneas
// creen dos.
func (d *installmentDao) EnsurePendingForTeam(ctx *gin.Context, installment *dbs.Installment) (*dbs.Installment, error) {
	if installment == nil || installment.TeamID == nil {
		return nil, fmt.Errorf("installment without team")
	}
	var result *dbs.Installment
	err := d.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?::int, ?::int)", *installment.TeamID, installment.UserID).Error; err != nil {
			return err
		}
		var existing []dbs.Installment
		if err := tx.Where("team_id = ? AND user_id = ? AND status = ?", *installment.TeamID, installment.UserID, string(constants.InstallmentStatusPending)).
			Order("installment_number ASC").Limit(1).Find(&existing).Error; err != nil {
			return err
		}
		if len(existing) > 0 {
			result = &existing[0]
			return nil
		}
		if err := tx.Create(installment).Error; err != nil {
			return err
		}
		result = installment
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("error ensuring pending installment: %w", err)
	}
	return result, nil
}
