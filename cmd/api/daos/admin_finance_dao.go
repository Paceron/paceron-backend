package daos

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AdminFinanceDaoInterface es DELIBERADAMENTE un DAO separado de
// PaymentHistoryDaoInterface (en vez de sumarle estos 2 métodos ahí) --
// mismo motivo que PresenceDaoInterface/RequireAdminRole en el resto del
// módulo: PaymentHistoryDaoInterface tiene un mock con ~27 tests escritos
// contra su forma actual, y sumarle métodos ahí obliga a tocar ese mock sin
// necesidad real. Las consultas de acá SÍ comparten la construcción SQL base
// con paymentHistoryDao (receivedPaymentsBaseQuery/feeMembershipsQuery, ver
// payment_history_dao.go) -- son funciones libres justamente para que los
// dos DAOs las reusen sin duplicar el texto de la query.
type AdminFinanceDaoInterface interface {
	// ListReceivedAllAllSellers es el equivalente de ListReceivedAll sin el
	// scope de un vendedor -- Finanzas globales (D8, modulo-administrador-sistema).
	ListReceivedAllAllSellers(ctx *gin.Context) ([]ReceivedPaymentRow, error)
	// ListAllFeeMemberships es el equivalente de ListTrainerFeeMemberships sin
	// el scope de un dueño -- mismas membresías con cuota, de TODOS los
	// equipos vivos.
	ListAllFeeMemberships(ctx *gin.Context) ([]FeeMembershipRow, error)
}

type adminFinanceDao struct {
	DB *gorm.DB
}

func NewAdminFinanceDao(database *gorm.DB) AdminFinanceDaoInterface {
	return &adminFinanceDao{DB: database}
}

func (d *adminFinanceDao) ListReceivedAllAllSellers(ctx *gin.Context) ([]ReceivedPaymentRow, error) {
	var rows []ReceivedPaymentRow
	if err := receivedPaymentsBaseQuery(d.DB).
		Order("p.created_at DESC, p.id DESC").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("error listing all received payments (all sellers): %w", err)
	}
	return rows, nil
}

func (d *adminFinanceDao) ListAllFeeMemberships(ctx *gin.Context) ([]FeeMembershipRow, error) {
	var rows []FeeMembershipRow
	if err := feeMembershipsQuery(d.DB).
		Order("tu.team_id, tu.user_id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("error listing all fee memberships: %w", err)
	}
	return rows, nil
}
