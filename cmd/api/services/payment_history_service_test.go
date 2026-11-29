package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/payment"
	"simple-arq-golang/cmd/api/testutils"
)

type mockPaymentHistoryDao struct {
	listReceivedFn        func(ctx *gin.Context, sellerID int64, filters daos.ReceivedPaymentFilters, page, pageSize int) ([]daos.ReceivedPaymentRow, bool, error)
	listReceivedBetweenFn func(ctx *gin.Context, sellerID int64, from, to time.Time) ([]daos.ReceivedPaymentRow, error)
	listReceivedAllFn     func(ctx *gin.Context, sellerID int64) ([]daos.ReceivedPaymentRow, error)
	earliestReceivedAtFn  func(ctx *gin.Context, sellerID int64) (*time.Time, error)
	listHistoryFn         func(ctx *gin.Context, userID int64, filters daos.HistoryPaymentFilters, page, pageSize int) ([]daos.HistoryPaymentRow, bool, error)
	trainerMemberships    []daos.FeeMembershipRow
	userMemberships       []daos.FeeMembershipRow
	tierSubscriptions     []daos.TierSubscriptionRow
	obligationsErr        error
}

func (m *mockPaymentHistoryDao) ListTrainerFeeMemberships(*gin.Context, int64) ([]daos.FeeMembershipRow, error) {
	return m.trainerMemberships, m.obligationsErr
}

func (m *mockPaymentHistoryDao) ListUserFeeMemberships(*gin.Context, int64) ([]daos.FeeMembershipRow, error) {
	return m.userMemberships, m.obligationsErr
}

func (m *mockPaymentHistoryDao) ListUserTierSubscriptions(*gin.Context, int64) ([]daos.TierSubscriptionRow, error) {
	return m.tierSubscriptions, m.obligationsErr
}

func (m *mockPaymentHistoryDao) ListReceived(ctx *gin.Context, sellerID int64, filters daos.ReceivedPaymentFilters, page, pageSize int) ([]daos.ReceivedPaymentRow, bool, error) {
	if m.listReceivedFn != nil {
		return m.listReceivedFn(ctx, sellerID, filters, page, pageSize)
	}
	return nil, false, nil
}

func (m *mockPaymentHistoryDao) ListReceivedBetween(ctx *gin.Context, sellerID int64, from, to time.Time) ([]daos.ReceivedPaymentRow, error) {
	if m.listReceivedBetweenFn != nil {
		return m.listReceivedBetweenFn(ctx, sellerID, from, to)
	}
	return nil, nil
}

func (m *mockPaymentHistoryDao) ListReceivedAll(ctx *gin.Context, sellerID int64) ([]daos.ReceivedPaymentRow, error) {
	if m.listReceivedAllFn != nil {
		return m.listReceivedAllFn(ctx, sellerID)
	}
	return nil, nil
}

func (m *mockPaymentHistoryDao) EarliestReceivedAt(ctx *gin.Context, sellerID int64) (*time.Time, error) {
	if m.earliestReceivedAtFn != nil {
		return m.earliestReceivedAtFn(ctx, sellerID)
	}
	return nil, nil
}

func (m *mockPaymentHistoryDao) ListHistory(ctx *gin.Context, userID int64, filters daos.HistoryPaymentFilters, page, pageSize int) ([]daos.HistoryPaymentRow, bool, error) {
	if m.listHistoryFn != nil {
		return m.listHistoryFn(ctx, userID, filters, page, pageSize)
	}
	return nil, false, nil
}

func floatPtr(f float64) *float64 { return &f }

func TestNewPaymentHistoryService(t *testing.T) {
	assert.NotNil(t, NewPaymentHistoryService(&mockPaymentHistoryDao{}, nil))
}

// --- ListReceived ---

func TestPaymentHistoryService_ListReceived_InvalidPage(t *testing.T) {
	svc := NewPaymentHistoryService(&mockPaymentHistoryDao{}, nil)
	_, err := svc.ListReceived(nil, 7, payment.ReceivedFilter{}, 0)
	assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
}

func TestPaymentHistoryService_ListReceived_InvalidStatus(t *testing.T) {
	svc := NewPaymentHistoryService(&mockPaymentHistoryDao{}, nil)
	_, err := svc.ListReceived(nil, 7, payment.ReceivedFilter{StatusGroup: "other"}, 1)
	assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
}

func TestPaymentHistoryService_ListReceived_MapsRowsAndFilters(t *testing.T) {
	teamID := int64(12)
	payerID := int64(24)
	from := time.Date(2026, 9, 1, 3, 0, 0, 0, time.UTC)
	to := time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)
	created := time.Date(2026, 9, 14, 13, 22, 5, 0, time.FixedZone("ART", -3*3600))
	dao := &mockPaymentHistoryDao{listReceivedFn: func(ctx *gin.Context, sellerID int64, f daos.ReceivedPaymentFilters, page, pageSize int) ([]daos.ReceivedPaymentRow, bool, error) {
		assert.Equal(t, int64(7), sellerID)
		assert.Equal(t, &teamID, f.TeamID)
		assert.Equal(t, &payerID, f.PayerID)
		assert.Equal(t, &from, f.From)
		assert.Equal(t, &to, f.To)
		assert.ElementsMatch(t, []string{"rejected", "cancelled"}, f.Statuses)
		assert.Equal(t, 2, page)
		assert.Equal(t, 20, pageSize)
		return []daos.ReceivedPaymentRow{
			{ID: 812, MPPaymentID: "131", Status: "cancelled", GrossAmount: 15000.005, NetAmount: floatPtr(14101.456),
				CurrencyID: "ARS", CreatedAt: created, InstallmentID: 301, InstallmentNumber: 3,
				TeamID: 12, TeamName: strPtr("Runners"), PayerID: 45, PayerName: strPtr("Lucía"), PayerSurname: strPtr("Gómez"), PayerEmail: strPtr("l@g.com")},
			{ID: 813, Status: "approved", TeamID: 13, PayerID: 46},
		}, true, nil
	}}
	svc := NewPaymentHistoryService(dao, nil)

	resp, err := svc.ListReceived(nil, 7, payment.ReceivedFilter{
		TeamID:      &teamID,
		PayerID:     &payerID,
		StatusGroup: "rejected",
		From:        &from,
		To:          &to,
	}, 2)

	require.NoError(t, err)
	assert.True(t, resp.HasMore)
	require.Len(t, resp.Payments, 2)
	p := resp.Payments[0]
	assert.Equal(t, "rejected", p.StatusGroup)
	assert.Equal(t, 15000.01, p.GrossAmount)
	require.NotNil(t, p.NetAmount)
	assert.Equal(t, 14101.46, *p.NetAmount)
	assert.Equal(t, "2026-09-14T16:22:05Z", p.CreatedAt)
	assert.Equal(t, "Runners", p.Team.Name)
	assert.Equal(t, "Gómez", p.Payer.Surname)
	// Refs nulas (equipo o usuario borrado) quedan como strings vacíos.
	assert.Nil(t, resp.Payments[1].NetAmount)
	assert.Equal(t, "", resp.Payments[1].Team.Name)
	assert.Equal(t, "", resp.Payments[1].Payer.Email)
}

// La comisión viaja en cada cobro, como monto y como porcentaje del bruto
// (change cobros-pendientes-y-vencimientos, design D2).
func TestPaymentHistoryService_ListReceived_ExposesFee(t *testing.T) {
	dao := &mockPaymentHistoryDao{listReceivedFn: func(*gin.Context, int64, daos.ReceivedPaymentFilters, int, int) ([]daos.ReceivedPaymentRow, bool, error) {
		return []daos.ReceivedPaymentRow{
			{ID: 1, Status: "approved", GrossAmount: 20000, NetAmount: floatPtr(19000), FeeAmount: 1000},
			{ID: 2, Status: "approved", GrossAmount: 0, FeeAmount: 0},
		}, false, nil
	}}
	resp, err := NewPaymentHistoryService(dao, nil).ListReceived(nil, 7, payment.ReceivedFilter{}, 1)

	require.NoError(t, err)
	assert.Equal(t, 1000.0, resp.Payments[0].FeeAmount)
	assert.Equal(t, 5.0, resp.Payments[0].FeePercent)
	assert.Equal(t, 0.0, resp.Payments[1].FeePercent, "un bruto en 0 no divide por cero")
}

func TestPaymentHistoryService_ListReceived_EmptyIsNotNil(t *testing.T) {
	svc := NewPaymentHistoryService(&mockPaymentHistoryDao{}, nil)
	resp, err := svc.ListReceived(nil, 7, payment.ReceivedFilter{}, 1)
	require.NoError(t, err)
	assert.NotNil(t, resp.Payments)
	assert.Empty(t, resp.Payments)
}

func TestPaymentHistoryService_ListReceived_DaoError(t *testing.T) {
	svc := NewPaymentHistoryService(&mockPaymentHistoryDao{listReceivedFn: func(*gin.Context, int64, daos.ReceivedPaymentFilters, int, int) ([]daos.ReceivedPaymentRow, bool, error) {
		return nil, false, errors.New("db caída")
	}}, nil)
	_, err := svc.ListReceived(nil, 7, payment.ReceivedFilter{}, 1)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
}

// --- ListHistory ---

func TestPaymentHistoryService_ListHistory_InvalidParams(t *testing.T) {
	svc := NewPaymentHistoryService(&mockPaymentHistoryDao{}, nil)
	_, err := svc.ListHistory(nil, 7, "", "", "", 0)
	assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
	_, err = svc.ListHistory(nil, 7, "order", "", "", 1)
	assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
	_, err = svc.ListHistory(nil, 7, "", "other", "", 1)
	assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
	_, err = svc.ListHistory(nil, 7, "", "", "otro", 1)
	assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
}

func TestPaymentHistoryService_ListHistory_MapsBothTypes(t *testing.T) {
	due := time.Date(2026, 9, 5, 3, 0, 0, 0, time.UTC)
	dao := &mockPaymentHistoryDao{listHistoryFn: func(ctx *gin.Context, userID int64, f daos.HistoryPaymentFilters, page, pageSize int) ([]daos.HistoryPaymentRow, bool, error) {
		assert.Equal(t, int64(7), userID)
		assert.Equal(t, "trainer_payment", f.Type)
		assert.ElementsMatch(t, []string{"approved"}, f.Statuses)
		assert.Equal(t, "entrenador", f.Profile)
		assert.Equal(t, 20, pageSize)
		return []daos.HistoryPaymentRow{
			{ID: 790, Status: "approved", Amount: 9999, PaymentMethodID: "master", InstallmentNumber: 2, DueDate: &due,
				SubscriptionID: int64Ptr(55), TierID: int64Ptr(4), TierName: strPtr("Premium_entrenador"), TierRoleName: strPtr("entrenador")},
			{ID: 791, Status: "in_process", Amount: 15000, InstallmentNumber: 1,
				TeamID: int64Ptr(12), TeamName: strPtr("Runners"), TrainerID: int64Ptr(3), TrainerName: strPtr("Pepa"), TrainerSurname: strPtr("Lota")},
			{ID: 792, Status: "approved", Amount: 100, SubscriptionID: int64Ptr(56)},
			{ID: 793, Status: "approved", Amount: 100},
		}, true, nil
	}}

	resp, err := NewPaymentHistoryService(dao, nil).ListHistory(nil, 7, "trainer_payment", "approved", "entrenador", 1)

	require.NoError(t, err)
	assert.True(t, resp.HasMore)
	require.Len(t, resp.Payments, 4)

	tier := resp.Payments[0]
	assert.Equal(t, "subscription", tier.Type)
	assert.Equal(t, "master", tier.PaymentMethodID)
	require.NotNil(t, tier.Tier)
	assert.Equal(t, "Premium_entrenador", tier.Tier.Name)
	require.NotNil(t, tier.DueDate)
	assert.Equal(t, "2026-09-05T03:00:00Z", *tier.DueDate)
	assert.Nil(t, tier.Team)
	assert.Nil(t, tier.Trainer)

	team := resp.Payments[1]
	assert.Equal(t, "trainer_payment", team.Type)
	assert.Equal(t, "pending", team.StatusGroup)
	require.NotNil(t, team.Team)
	assert.Equal(t, "Runners", team.Team.Name)
	require.NotNil(t, team.Trainer)
	assert.Equal(t, "Lota", team.Trainer.Surname)
	assert.Nil(t, team.Tier)
	assert.Nil(t, team.DueDate)

	// Referencias borradas: tipo resuelto igual, refs en null.
	assert.Equal(t, "subscription", resp.Payments[2].Type)
	assert.Nil(t, resp.Payments[2].Tier)
	assert.Equal(t, "trainer_payment", resp.Payments[3].Type)
	assert.Nil(t, resp.Payments[3].Team)
	assert.Nil(t, resp.Payments[3].Trainer)
}

func TestPaymentHistoryService_ListHistory_EmptyIsNotNil(t *testing.T) {
	resp, err := NewPaymentHistoryService(&mockPaymentHistoryDao{}, nil).ListHistory(nil, 7, "", "", "", 1)
	require.NoError(t, err)
	assert.NotNil(t, resp.Payments)
	assert.Empty(t, resp.Payments)
}

func TestPaymentHistoryService_ListHistory_DaoError(t *testing.T) {
	svc := NewPaymentHistoryService(&mockPaymentHistoryDao{listHistoryFn: func(*gin.Context, int64, daos.HistoryPaymentFilters, int, int) ([]daos.HistoryPaymentRow, bool, error) {
		return nil, false, errors.New("db caída")
	}}, nil)
	_, err := svc.ListHistory(nil, 7, "", "", "", 1)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
}

// --- GetReceivedSummary ---

// summaryNow es un sábado 26/09/2026 a las 15:00 en Argentina.
var summaryNow = time.Date(2026, 9, 26, 18, 0, 0, 0, time.UTC)

func newSummaryService(dao *mockPaymentHistoryDao) *paymentHistoryService {
	return &paymentHistoryService{dao: dao, now: func() time.Time { return summaryNow }}
}

func receivedRow(id, inst, team int64, teamName, status string, gross float64, net *float64, at time.Time) daos.ReceivedPaymentRow {
	return daos.ReceivedPaymentRow{ID: id, InstallmentID: inst, TeamID: team, TeamName: strPtr(teamName),
		Status: status, GrossAmount: gross, NetAmount: net, CurrencyID: "ARS", CreatedAt: at}
}

func TestPaymentHistoryService_GetReceivedSummary_InvalidMonths(t *testing.T) {
	svc := newSummaryService(&mockPaymentHistoryDao{})
	for _, m := range []int{0, 1, 13} {
		_, err := svc.GetReceivedSummary(nil, 7, m, "")
		assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery, m)
	}
}

func TestPaymentHistoryService_GetReceivedSummary_EmptyWindow(t *testing.T) {
	svc := newSummaryService(&mockPaymentHistoryDao{})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	assert.Nil(t, resp.EarliestMonth)
	assert.Equal(t, "ARS", resp.CurrencyID)
	assert.Equal(t, 6, resp.Months)
	require.Len(t, resp.Monthly, 6)
	months := []string{}
	for _, m := range resp.Monthly {
		months = append(months, m.Month)
		assert.Equal(t, float64(0), m.GrossAmount)
		assert.Nil(t, m.NetAmount)
	}
	assert.Equal(t, []string{"2026-04", "2026-05", "2026-06", "2026-07", "2026-08", "2026-09"}, months)
	assert.NotNil(t, resp.ByTeam)
	assert.Empty(t, resp.ByTeam)
	assert.Equal(t, "2026-09-26T18:00:00Z", resp.GeneratedAt)
}

// La ventana [1/4/2026 00:00 ART, 1/10/2026 00:00 ART) se recorta en Go sobre
// la única lectura del historial; los bordes no suman a meses ni a equipos,
// pero sí cuentan para earliest y para el selector de corredores.
func TestPaymentHistoryService_GetReceivedSummary_WindowFilter(t *testing.T) {
	justBefore := time.Date(2026, 4, 1, 2, 59, 59, 0, time.UTC) // 31/03 23:59:59 ART
	justAtEnd := time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)   // 01/10 00:00 ART
	rows := []daos.ReceivedPaymentRow{
		receivedRow(1, 601, 50, "Antes", "approved", 1000, nil, justBefore),
		receivedRow(2, 602, 51, "Fin", "approved", 2000, nil, justAtEnd),
	}
	rows[0].PayerID = 70
	rows[1].PayerID = 71
	svc := newSummaryService(&mockPaymentHistoryDao{listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
		return rows, nil
	}})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	for _, m := range resp.Monthly {
		assert.Zero(t, m.GrossAmount, m.Month)
	}
	assert.Empty(t, resp.ByTeam)
	require.NotNil(t, resp.EarliestMonth)
	assert.Equal(t, "2026-03", *resp.EarliestMonth)
	assert.Len(t, resp.Payers, 2, "el selector de corredores mira todo el historial")
}

func TestPaymentHistoryService_GetReceivedSummary_Aggregates(t *testing.T) {
	sep10 := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)
	// 01/09 a las 02:00 UTC es el 31/08 a las 23:00 en Argentina.
	borde := time.Date(2026, 9, 1, 2, 0, 0, 0, time.UTC)
	rows := []daos.ReceivedPaymentRow{
		receivedRow(1, 101, 12, "Runners", "approved", 15000, floatPtr(14000), sep10),
		// Cuota 102: rechazo seguido de un aprobado -> no cuenta como rechazada.
		receivedRow(2, 102, 12, "Runners", "rejected", 15000, nil, sep10.Add(-time.Hour)),
		receivedRow(3, 102, 12, "Runners", "approved", 15000, nil, sep10.Add(time.Hour)),
		receivedRow(4, 103, 12, "Runners", "approved", 10000, nil, borde),
		// Cuota 104: el último intento está en proceso -> pendiente.
		receivedRow(5, 104, 12, "Runners", "rejected", 15000, nil, sep10),
		receivedRow(6, 104, 12, "Runners", "in_process", 15000, nil, sep10.Add(2*time.Hour)),
		// Cuota 105: dos rechazos -> una sola rechazada.
		receivedRow(7, 105, 18, "Trail", "rejected", 30000, nil, sep10),
		receivedRow(8, 105, 18, "Trail", "cancelled", 30000, nil, sep10.Add(time.Hour)),
		receivedRow(9, 106, 18, "Trail", "approved", 30000, floatPtr(28000.004), sep10),
		// Reembolsado: no suma ni cuenta.
		receivedRow(10, 107, 18, "Trail", "refunded", 30000, nil, sep10),
	}
	// Comisión del intento pendiente: el neto de lo pendiente la descuenta.
	rows[5].FeeAmount = 750
	svc := newSummaryService(&mockPaymentHistoryDao{listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
		return rows, nil
	}})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	sep := resp.Monthly[5]
	assert.Equal(t, "2026-09", sep.Month)
	assert.Equal(t, float64(60000), sep.GrossAmount)
	assert.Equal(t, 3, sep.ApprovedCount)
	assert.Equal(t, 2, sep.NetKnownCount)
	require.NotNil(t, sep.NetAmount)
	assert.Equal(t, 42000.0, *sep.NetAmount)

	aug := resp.Monthly[4]
	assert.Equal(t, "2026-08", aug.Month)
	assert.Equal(t, float64(10000), aug.GrossAmount)
	assert.Nil(t, aug.NetAmount)

	assert.Equal(t, 1, resp.PendingCount)
	assert.Equal(t, 1, resp.RejectedCount)
	// Montos del último intento de cada cuota: 104 (in_process) y 105 (cancelled).
	assert.Equal(t, float64(15000), resp.PendingAmount)
	assert.Equal(t, float64(30000), resp.RejectedAmount)
	assert.Equal(t, 14250.0, resp.PendingNetAmount)
	assert.Equal(t, float64(30000), resp.RejectedNetAmount)

	require.Len(t, resp.ByTeam, 2)
	runners, trail := resp.ByTeam[0], resp.ByTeam[1]
	assert.Equal(t, "Runners", runners.TeamName)
	assert.Equal(t, float64(40000), runners.GrossAmount)
	assert.Equal(t, 3, runners.ApprovedCount)
	assert.Equal(t, 1, runners.PendingCount)
	assert.Equal(t, 0, runners.RejectedCount)
	require.NotNil(t, runners.NetAmount)
	assert.Equal(t, 14000.0, *runners.NetAmount)
	assert.Equal(t, "Trail", trail.TeamName)
	assert.Equal(t, 1, trail.RejectedCount)
	require.NotNil(t, trail.NetAmount)
	assert.Equal(t, 28000.0, *trail.NetAmount)
}

func TestPaymentHistoryService_GetReceivedSummary_TeamOrderTiesAndOutOfWindow(t *testing.T) {
	at := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)
	rows := []daos.ReceivedPaymentRow{
		receivedRow(1, 201, 30, "Beta", "approved", 5000, nil, at),
		receivedRow(2, 202, 31, "Alfa", "approved", 5000, nil, at),
		receivedRow(3, 203, 29, "Alfa", "approved", 5000, nil, at),
		// Fuera de la ventana: no suma ni al equipo ni a ningún mes.
		receivedRow(4, 204, 40, "Viejo", "approved", 1000, nil, time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)),
	}
	svc := newSummaryService(&mockPaymentHistoryDao{listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
		return rows, nil
	}})

	resp, err := svc.GetReceivedSummary(nil, 7, 3, "")

	require.NoError(t, err)
	require.Len(t, resp.Monthly, 3)
	assert.Equal(t, "2026-07", resp.Monthly[0].Month)
	assert.Equal(t, float64(15000), resp.Monthly[2].GrossAmount)
	ids := []int64{}
	for _, tm := range resp.ByTeam {
		ids = append(ids, tm.TeamID)
	}
	assert.Equal(t, []int64{29, 31, 30}, ids)
}

func TestPaymentHistoryService_GetReceivedSummary_LatestAttemptTieBreaksByID(t *testing.T) {
	at := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)
	rows := []daos.ReceivedPaymentRow{
		receivedRow(51, 301, 12, "Runners", "pending", 100, nil, at),
		receivedRow(50, 301, 12, "Runners", "rejected", 100, nil, at),
	}
	svc := newSummaryService(&mockPaymentHistoryDao{listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
		return rows, nil
	}})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	assert.Equal(t, 1, resp.PendingCount)
	assert.Equal(t, 0, resp.RejectedCount)
}

func TestPaymentHistoryService_GetReceivedSummary_DaoError(t *testing.T) {
	svc := newSummaryService(&mockPaymentHistoryDao{listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
		return nil, errors.New("db caída")
	}})
	_, err := svc.GetReceivedSummary(nil, 7, 6, "")
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrInvalidPaymentHistoryQuery)
}

func TestPaymentHistoryService_GetReceivedSummary_Until(t *testing.T) {
	may := time.Date(2026, 5, 20, 15, 0, 0, 0, time.UTC)
	jun := time.Date(2026, 6, 20, 15, 0, 0, 0, time.UTC)
	svc := newSummaryService(&mockPaymentHistoryDao{listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
		return []daos.ReceivedPaymentRow{
			receivedRow(1, 401, 12, "Runners", "approved", 9000, nil, may),
			receivedRow(2, 402, 13, "Después", "approved", 9000, nil, jun),
		}, nil
	}})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "2026-05")

	require.NoError(t, err)
	require.Len(t, resp.Monthly, 6)
	assert.Equal(t, "2025-12", resp.Monthly[0].Month)
	assert.Equal(t, "2026-05", resp.Monthly[5].Month)
	assert.Equal(t, float64(9000), resp.Monthly[5].GrossAmount)
	require.Len(t, resp.ByTeam, 1, "el mes posterior a until queda fuera de la ventana")
	assert.Equal(t, int64(12), resp.ByTeam[0].TeamID)
}

func TestPaymentHistoryService_GetReceivedSummary_UntilCurrentMonthIsValid(t *testing.T) {
	svc := newSummaryService(&mockPaymentHistoryDao{})
	resp, err := svc.GetReceivedSummary(nil, 7, 6, "2026-09")
	require.NoError(t, err)
	assert.Equal(t, "2026-09", resp.Monthly[5].Month)
}

func TestPaymentHistoryService_GetReceivedSummary_InvalidUntil(t *testing.T) {
	svc := newSummaryService(&mockPaymentHistoryDao{})
	for _, u := range []string{"mayo", "2026-13", "2026-5", "2026-10", "2099-01"} {
		_, err := svc.GetReceivedSummary(nil, 7, 6, u)
		assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery, u)
	}
}

func TestPaymentHistoryService_GetReceivedSummary_EarliestMonth(t *testing.T) {
	// 01/02 a la 01:00 UTC es el 31/01 en Argentina. La fila está fuera de la
	// ventana del gráfico pero define earliest_month.
	first := time.Date(2026, 2, 1, 1, 0, 0, 0, time.UTC)
	sep := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)
	svc := newSummaryService(&mockPaymentHistoryDao{listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
		return []daos.ReceivedPaymentRow{
			receivedRow(1, 701, 12, "Runners", "approved", 100, nil, sep),
			receivedRow(2, 702, 12, "Runners", "approved", 100, nil, first),
		}, nil
	}})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	require.NotNil(t, resp.EarliestMonth)
	assert.Equal(t, "2026-01", *resp.EarliestMonth)
}

// El resumen hace una sola lectura del historial: la ventana, los KPI
// históricos y el earliest salen de ese mismo set.
func TestPaymentHistoryService_GetReceivedSummary_QueryCountUnaLectura(t *testing.T) {
	sep := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)
	rows := []daos.ReceivedPaymentRow{receivedRow(1, 801, 12, "Runners", "approved", 1000, floatPtr(950), sep)}
	var allCalls, betweenCalls, earliestCalls int
	svc := newSummaryService(&mockPaymentHistoryDao{
		listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
			allCalls++
			return rows, nil
		},
		listReceivedBetweenFn: func(*gin.Context, int64, time.Time, time.Time) ([]daos.ReceivedPaymentRow, error) {
			betweenCalls++
			return nil, nil
		},
		earliestReceivedAtFn: func(*gin.Context, int64) (*time.Time, error) {
			earliestCalls++
			return nil, nil
		},
	})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	assert.Equal(t, 1, allCalls)
	assert.Zero(t, betweenCalls)
	assert.Zero(t, earliestCalls)
	assert.Equal(t, float64(1000), resp.Monthly[5].GrossAmount)
	require.NotNil(t, resp.EarliestMonth)
	assert.Equal(t, "2026-09", *resp.EarliestMonth)
	require.Len(t, resp.ByTeam, 1)
	assert.Equal(t, 1, resp.ByTeam[0].ApprovedCount)
}

func TestPaymentHistoryService_GetReceivedSummary_PendingPeriods(t *testing.T) {
	svc := newSummaryService(&mockPaymentHistoryDao{trainerMemberships: []daos.FeeMembershipRow{{
		TeamID: 12, TeamName: strPtr("Runners"), UserID: 45, UserName: strPtr("Lucía"),
		UserSurname: strPtr("Gómez"), UserEmail: strPtr("l@g.com"),
		// Alta 10/08; cuotas 10/08, 10/09 y 10/10. La ventana termina en septiembre.
		AssignmentDate:   time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC),
		InitAmount:       1000,
		PaidInstallments: 0,
	}}})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	// "Todas" = vencidas + mes en curso: agosto y septiembre.
	assert.Equal(t, 2, resp.PendingPeriods.All.Count)
	assert.Equal(t, 2000.0, resp.PendingPeriods.All.Amount)
	assert.Equal(t, 1900.0, resp.PendingPeriods.All.NetAmount)
	assert.Equal(t, 1, resp.PendingPeriods.Current.Count)
	assert.Equal(t, 950.0, resp.PendingPeriods.Current.NetAmount)
	assert.Equal(t, 1, resp.PendingPeriods.Last.Count)
	assert.Equal(t, 950.0, resp.PendingPeriods.Last.NetAmount)
	assert.Equal(t, 2, resp.PendingPeriods.Quarter.Count)
	assert.Equal(t, 1900.0, resp.PendingPeriods.Quarter.NetAmount)
	// La cuota de octubre no está vencida ni es del mes en curso.
	assert.Equal(t, 1, resp.PendingPeriods.Current.Count)
}

func TestPaymentHistoryService_GetReceivedSummary_RejectedPeriods(t *testing.T) {
	sep := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)
	aug := time.Date(2026, 8, 10, 15, 0, 0, 0, time.UTC)
	feb := time.Date(2026, 2, 10, 15, 0, 0, 0, time.UTC)
	rows := []daos.ReceivedPaymentRow{
		receivedRow(1, 501, 12, "Runners", "rejected", 1000, nil, sep),
		receivedRow(2, 502, 12, "Runners", "rejected", 1000, nil, aug),
		receivedRow(3, 503, 12, "Runners", "rejected", 1000, nil, feb),
		// Rechazo seguido de aprobado: no cuenta como rechazada.
		receivedRow(4, 504, 12, "Runners", "rejected", 1000, nil, sep),
		receivedRow(5, 504, 12, "Runners", "approved", 1000, nil, sep.Add(time.Hour)),
	}
	rows[0].FeeAmount = 50
	svc := newSummaryService(&mockPaymentHistoryDao{
		listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) {
			return rows, nil
		},
	})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	assert.Equal(t, 3, resp.RejectedPeriods.All.Count)
	assert.Equal(t, 3000.0, resp.RejectedPeriods.All.Amount)
	assert.Equal(t, 2950.0, resp.RejectedPeriods.All.NetAmount, "el neto descuenta la comisión del intento")
	assert.Equal(t, 1, resp.RejectedPeriods.Current.Count)
	assert.Equal(t, 1, resp.RejectedPeriods.Last.Count)
	assert.Equal(t, 2, resp.RejectedPeriods.Quarter.Count)
	assert.Equal(t, 2, resp.RejectedPeriods.Quarter.Count, "febrero queda fuera del trimestre")
}

func TestPaymentHistoryService_GetReceivedSummary_Payers(t *testing.T) {
	rows := []daos.ReceivedPaymentRow{
		{ID: 1, InstallmentID: 1, PayerID: 25, PayerName: strPtr("Andres"), PayerSurname: strPtr("Paez"), PayerEmail: strPtr("a@p.com")},
		{ID: 2, InstallmentID: 2, PayerID: 24, PayerName: strPtr("SINTEX"), PayerSurname: strPtr("DEV"), PayerEmail: strPtr("s@d.com")},
		{ID: 3, InstallmentID: 3, PayerID: 24, PayerName: strPtr("SINTEX"), PayerSurname: strPtr("DEV"), PayerEmail: strPtr("s@d.com")},
	}
	svc := newSummaryService(&mockPaymentHistoryDao{
		listReceivedAllFn: func(*gin.Context, int64) ([]daos.ReceivedPaymentRow, error) { return rows, nil },
	})

	resp, err := svc.GetReceivedSummary(nil, 7, 6, "")

	require.NoError(t, err)
	require.Len(t, resp.Payers, 2)
	assert.Equal(t, int64(24), resp.Payers[0].ID)
	assert.Equal(t, "DEV", resp.Payers[0].Surname)
	assert.Equal(t, int64(25), resp.Payers[1].ID)
}

// paymentRecordingPool captura las sentencias SQL para verificar cuántas lecturas
// hace el resumen con el DAO real.
type paymentRecordingPool struct {
	underlying gorm.ConnPool
	queries    []string
}

func (p *paymentRecordingPool) record(query string) { p.queries = append(p.queries, query) }

func (p *paymentRecordingPool) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	p.record(query)
	return p.underlying.QueryContext(ctx, query, args...)
}

func (p *paymentRecordingPool) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	p.record(query)
	return p.underlying.ExecContext(ctx, query, args...)
}

func (p *paymentRecordingPool) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	p.record(query)
	return p.underlying.QueryRowContext(ctx, query, args...)
}

func (p *paymentRecordingPool) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return p.underlying.PrepareContext(ctx, query)
}

func paymentRecordingDB(db *gorm.DB) (*gorm.DB, *paymentRecordingPool) {
	pool := &paymentRecordingPool{underlying: db.Statement.ConnPool}
	sess := db.Session(&gorm.Session{Context: db.Statement.Context, NewDB: true})
	sess.Statement.ConnPool = pool
	return sess, pool
}

// Con el DAO real, GetReceivedSummary hace UNA sola lectura del historial de
// cobros: no queda ninguna consulta de ventana ni de MIN(created_at). La segunda
// sentencia es la lectura pre-existente de membresías para obligaciones.
func TestPaymentHistoryService_GetReceivedSummary_UnaSentenciaConDBReal(t *testing.T) {
	db := testutils.SetupTestDB(t)

	seller := &dbs.User{Name: "Vendedor", Surname: "QC", Email: "pay-qc-seller@test.com", DNI: "94000001",
		BirthDate: time.Date(1985, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(seller).Error)
	payer := &dbs.User{Name: "Pagador", Surname: "QC", Email: "pay-qc-payer@test.com", DNI: "94000002",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(payer).Error)
	team := &dbs.Team{Name: "Equipo QC", MaxMembers: 10, OwnerID: seller.ID}
	require.NoError(t, db.Create(team).Error)

	sep10 := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)
	feb10 := time.Date(2026, 2, 10, 15, 0, 0, 0, time.UTC)
	inWindow := &dbs.Installment{TeamID: &team.ID, UserID: payer.ID, InstallmentNumber: 1, Status: "paid", Amount: 1000}
	outOfWindow := &dbs.Installment{TeamID: &team.ID, UserID: payer.ID, InstallmentNumber: 2, Status: "pending", Amount: 500}
	require.NoError(t, db.Create(inWindow).Error)
	require.NoError(t, db.Create(outOfWindow).Error)
	require.NoError(t, db.Create(&dbs.Payment{
		PaymentID: "mp-qc-1", Concept: string(constants.PaymentConceptTeamSubscription),
		Amount: 1000, CurrencyID: "ARS", Status: "approved", PaymentMethodID: "visa",
		SellerUserID: &seller.ID, InstallmentID: &inWindow.ID, CreatedAt: sep10,
	}).Error)
	require.NoError(t, db.Create(&dbs.Payment{
		PaymentID: "mp-qc-2", Concept: string(constants.PaymentConceptTeamSubscription),
		Amount: 500, CurrencyID: "ARS", Status: "rejected", PaymentMethodID: "visa",
		SellerUserID: &seller.ID, InstallmentID: &outOfWindow.ID, CreatedAt: feb10,
	}).Error)

	recording, recorder := paymentRecordingDB(db)
	svc := &paymentHistoryService{dao: daos.NewPaymentHistoryDao(recording), now: func() time.Time { return summaryNow }}

	resp, err := svc.GetReceivedSummary(nil, seller.ID, 6, "")

	require.NoError(t, err)
	historyReads := 0
	for _, query := range recorder.queries {
		if strings.Contains(query, "FROM payments AS p") {
			historyReads++
		}
		assert.NotContains(t, query, "MIN(p.created_at)", "no queda la lectura de earliest")
		assert.NotContains(t, query, "p.created_at >=", "no queda la lectura de ventana")
	}
	assert.Equal(t, 1, historyReads, "una sola lectura del historial")
	assert.Len(t, recorder.queries, 2, "historial + membresías de obligaciones")

	// Paridad de totales/earliest con la lectura única.
	require.Len(t, resp.Monthly, 6)
	sep := resp.Monthly[5]
	assert.Equal(t, "2026-09", sep.Month)
	assert.Equal(t, float64(1000), sep.GrossAmount)
	assert.Equal(t, 1, sep.ApprovedCount)
	require.NotNil(t, sep.NetAmount)
	assert.Equal(t, 950.0, *sep.NetAmount)
	require.NotNil(t, resp.EarliestMonth)
	assert.Equal(t, "2026-02", *resp.EarliestMonth)
	require.Len(t, resp.ByTeam, 1)
	assert.Equal(t, int64(1000), int64(resp.ByTeam[0].GrossAmount))
	assert.Equal(t, 1, resp.ByTeam[0].ApprovedCount)
	assert.Zero(t, resp.RejectedCount, "la rechazada está fuera de la ventana")
	assert.Equal(t, 1, resp.RejectedPeriods.All.Count, "los períodos de rechazadas miran todo el historial")
}
