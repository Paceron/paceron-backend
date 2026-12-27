package daos

import (
	"fmt"

	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
)

// Lo que todavía no se pagó cuesta el precio vigente; lo pagado no cambia. No
// hay cobro recurrente: cada pago habilita un mes, y se paga al precio de ese
// momento. Como el monto a cobrar sale de init_amount (ciclo) y de la cuota
// pending que ya existe como fila, los dos se actualizan en la misma transacción
// que el precio.
//
// Con precio 0 no se toca nada: quien se sumó cuando el equipo cobraba sigue
// debiendo esa membresía (ver GetTeamSubscription).

// repriceTeamMemberships lleva el precio del equipo a las cuotas sin pagar de
// sus corredores. Quien entró gratis (init_amount = 0) sigue sin cuotas.
func repriceTeamMemberships(tx *gorm.DB, teamID int64, fee float64) error {
	if fee <= 0 {
		return nil
	}
	if err := tx.Model(&dbs.TeamUser{}).
		Where("team_id = ? AND deleted_at IS NULL AND init_amount > 0 AND init_amount <> ?", teamID, fee).
		Update("init_amount", fee).Error; err != nil {
		return fmt.Errorf("error repricing team memberships: %w", err)
	}
	if err := tx.Model(&dbs.Installment{}).
		Where("team_id = ? AND status = ? AND amount <> ?", teamID, string(constants.InstallmentStatusPending), fee).
		Update("amount", fee).Error; err != nil {
		return fmt.Errorf("error repricing team installments: %w", err)
	}
	return nil
}

// repriceTierSubscriptions hace lo mismo con las suscripciones en curso de un
// tier. Las terminadas o canceladas quedan como estaban.
func repriceTierSubscriptions(tx *gorm.DB, tierID int64, amount float64) error {
	if amount <= 0 {
		return nil
	}
	live := []string{
		string(constants.SubscriptionStatusActive),
		string(constants.SubscriptionStatusFirstPaymentPending),
	}
	if err := tx.Model(&dbs.UserRoleTierSubscription{}).
		Where("tier_id = ? AND status IN ? AND init_amount > 0 AND init_amount <> ?", tierID, live, amount).
		Update("init_amount", amount).Error; err != nil {
		return fmt.Errorf("error repricing tier subscriptions: %w", err)
	}
	subscriptions := tx.Model(&dbs.UserRoleTierSubscription{}).Select("id").
		Where("tier_id = ? AND status IN ? AND init_amount > 0", tierID, live)
	if err := tx.Model(&dbs.Installment{}).
		Where("subscription_id IN (?) AND status = ? AND amount <> ?", subscriptions, string(constants.InstallmentStatusPending), amount).
		Update("amount", amount).Error; err != nil {
		return fmt.Errorf("error repricing tier installments: %w", err)
	}
	return nil
}
