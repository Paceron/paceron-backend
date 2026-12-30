package daos

import (
	"fmt"
	"time"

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
// Con precio 0 no se toca lo que ya venció: quien se sumó cuando el equipo
// cobraba lo sigue debiendo y lo puede pagar. Lo que cambia es que desde ese día
// no se suman cuotas nuevas (ver dbs.FreePeriod).

// repriceTeamMemberships lleva el precio del equipo a las cuotas sin pagar de
// sus corredores. Quien entró gratis (init_amount = 0) sigue sin cuotas.
func repriceTeamMemberships(tx *gorm.DB, teamID int64, fee float64) error {
	if err := syncFreePeriods(tx, teamID, fee <= 0, time.Now().UTC()); err != nil {
		return err
	}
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

// syncFreePeriods abre o cierra el tramo sin cuota de cada corredor que venía
// pagando. Al abrirlo cancela la cuota ya creada que todavía no vence: no llegó
// a ser deuda. Es idempotente, se llama en cada edición del equipo.
func syncFreePeriods(tx *gorm.DB, teamID int64, free bool, now time.Time) error {
	var members []dbs.TeamUser
	if err := tx.Where("team_id = ? AND deleted_at IS NULL AND init_amount > 0", teamID).Find(&members).Error; err != nil {
		return fmt.Errorf("error listing memberships for free periods: %w", err)
	}
	for i := range members {
		m := &members[i]
		last := len(m.FreePeriods) - 1
		open := last >= 0 && m.FreePeriods[last].To == nil
		if open == free {
			continue
		}
		if free {
			m.FreePeriods = append(m.FreePeriods, dbs.FreePeriod{From: now})
		} else {
			m.FreePeriods[last].To = &now
		}
		if err := tx.Model(m).Select("FreePeriods").Updates(m).Error; err != nil {
			return fmt.Errorf("error saving free periods: %w", err)
		}
		if !free {
			continue
		}
		if err := tx.Model(&dbs.Installment{}).
			Where("team_id = ? AND user_id = ? AND status = ? AND due_date > ?", teamID, m.UserID, string(constants.InstallmentStatusPending), now).
			Update("status", string(constants.InstallmentStatusCanceled)).Error; err != nil {
			return fmt.Errorf("error canceling installments not yet due: %w", err)
		}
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
