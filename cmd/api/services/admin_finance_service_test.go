package services

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/adminfinance"
	"simple-arq-golang/cmd/api/domains/payment"
)

const adminFinanceTestActorID = int64(1)

type mockAdminFinanceDao struct {
	listReceivedAllAllSellersFn func(ctx *gin.Context) ([]daos.ReceivedPaymentRow, error)
	listAllFeeMembershipsFn     func(ctx *gin.Context) ([]daos.FeeMembershipRow, error)
}

func (m *mockAdminFinanceDao) ListReceivedAllAllSellers(ctx *gin.Context) ([]daos.ReceivedPaymentRow, error) {
	if m.listReceivedAllAllSellersFn != nil {
		return m.listReceivedAllAllSellersFn(ctx)
	}
	return nil, nil
}

func (m *mockAdminFinanceDao) ListAllFeeMemberships(ctx *gin.Context) ([]daos.FeeMembershipRow, error) {
	if m.listAllFeeMembershipsFn != nil {
		return m.listAllFeeMembershipsFn(ctx)
	}
	return nil, nil
}

var _ daos.AdminFinanceDaoInterface = (*mockAdminFinanceDao)(nil)

func newGlobalFinanceService(dao *mockAdminFinanceDao) *adminFinanceService {
	roleDao, userRoleDao := adminAuthzMocks(adminFinanceTestActorID)
	svc := NewAdminFinanceService(roleDao, userRoleDao, dao, &mockPlatformSettingDao{}).(*adminFinanceService)
	svc.now = func() time.Time { return summaryNow }
	return svc
}

func trainerTaggedRow(id, inst, team int64, teamName string, trainerID int64, trainerName, trainerSurname, status string, gross float64, net *float64, at time.Time) daos.ReceivedPaymentRow {
	row := receivedRow(id, inst, team, teamName, status, gross, net, at)
	row.TrainerID = &trainerID
	row.TrainerName = strPtr(trainerName)
	row.TrainerSurname = strPtr(trainerSurname)
	return row
}

func TestAdminFinanceService_GetGlobalSummary_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewAdminFinanceService(&mockRoleDao{}, &mockUserRoleDao{}, &mockAdminFinanceDao{}, &mockPlatformSettingDao{})

	_, err := svc.GetGlobalSummary(ctx, adminFinanceTestActorID, 6, "")
	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestAdminFinanceService_GetGlobalSummary_InvalidMonths(t *testing.T) {
	svc := newGlobalFinanceService(&mockAdminFinanceDao{})
	for _, m := range []int{0, 1, 13} {
		_, err := svc.GetGlobalSummary(nil, adminFinanceTestActorID, m, "")
		assert.ErrorIs(t, err, ErrInvalidPaymentHistoryQuery, m)
	}
}

func TestAdminFinanceService_GetGlobalSummary_ReceivedDaoError(t *testing.T) {
	svc := newGlobalFinanceService(&mockAdminFinanceDao{
		listReceivedAllAllSellersFn: func(ctx *gin.Context) ([]daos.ReceivedPaymentRow, error) {
			return nil, assertDaoErr
		},
	})
	_, err := svc.GetGlobalSummary(nil, adminFinanceTestActorID, 6, "")
	require.Error(t, err)
}

func TestAdminFinanceService_GetGlobalSummary_MembershipsDaoError(t *testing.T) {
	svc := newGlobalFinanceService(&mockAdminFinanceDao{
		listAllFeeMembershipsFn: func(ctx *gin.Context) ([]daos.FeeMembershipRow, error) {
			return nil, assertDaoErr
		},
	})
	_, err := svc.GetGlobalSummary(nil, adminFinanceTestActorID, 6, "")
	require.Error(t, err)
}

func TestAdminFinanceService_GetGlobalSummary_GroupsByTrainerWithNestedTeams(t *testing.T) {
	net1 := 950.0
	net2 := 1900.0
	rows := []daos.ReceivedPaymentRow{
		trainerTaggedRow(1, 1, 10, "Equipo A1", 100, "Ana", "Lista", "approved", 1000, &net1, summaryNow),
		trainerTaggedRow(2, 2, 11, "Equipo A2", 100, "Ana", "Lista", "approved", 1000, &net1, summaryNow),
		trainerTaggedRow(3, 3, 20, "Equipo B1", 200, "Beto", "Moreno", "approved", 2000, &net2, summaryNow),
	}
	svc := newGlobalFinanceService(&mockAdminFinanceDao{
		listReceivedAllAllSellersFn: func(ctx *gin.Context) ([]daos.ReceivedPaymentRow, error) { return rows, nil },
	})

	resp, err := svc.GetGlobalSummary(nil, adminFinanceTestActorID, 6, "")

	require.NoError(t, err)
	require.Len(t, resp.ByTrainer, 2)
	// Ana: 2000 bruto (2 equipos de 1000) > Beto: 2000 -- empate en bruto,
	// desempata por apellido ("Lista" < "Moreno").
	ana := resp.ByTrainer[0]
	assert.Equal(t, int64(100), ana.TrainerID)
	assert.Equal(t, "Ana", ana.TrainerName)
	assert.Equal(t, 2000.0, ana.GrossAmount)
	require.NotNil(t, ana.NetAmount)
	assert.Equal(t, 1900.0, *ana.NetAmount)
	require.Len(t, ana.Teams, 2)

	beto := resp.ByTrainer[1]
	assert.Equal(t, int64(200), beto.TrainerID)
	assert.Equal(t, 2000.0, beto.GrossAmount)
	require.Len(t, beto.Teams, 1)
	assert.Equal(t, int64(20), beto.Teams[0].TeamID)
}

var assertDaoErr = &adminFinanceTestError{"db down"}

type adminFinanceTestError struct{ msg string }

func (e *adminFinanceTestError) Error() string { return e.msg }

// --- groupTeamsByTrainer (pure) ---

func TestGroupTeamsByTrainer_OmitsTeamsWithoutResolvedTrainer(t *testing.T) {
	byTeam := []payment.TeamAmount{
		{TeamID: 1, TeamName: "Con entrenador", GrossAmount: 1000},
		{TeamID: 2, TeamName: "Huérfano", GrossAmount: 500},
	}
	teamTrainerID := map[int64]int64{1: 100}
	trainerName := map[int64][2]string{100: {"Ana", "Lista"}}

	out := groupTeamsByTrainer(byTeam, teamTrainerID, trainerName)

	require.Len(t, out, 1)
	assert.Equal(t, int64(100), out[0].TrainerID)
	require.Len(t, out[0].Teams, 1)
	assert.Equal(t, int64(1), out[0].Teams[0].TeamID)
}

func TestGroupTeamsByTrainer_NetNilWhenNoTeamHasKnownNet(t *testing.T) {
	byTeam := []payment.TeamAmount{{TeamID: 1, TeamName: "Equipo", GrossAmount: 1000, NetAmount: nil}}
	teamTrainerID := map[int64]int64{1: 100}
	trainerName := map[int64][2]string{100: {"Ana", "Lista"}}

	out := groupTeamsByTrainer(byTeam, teamTrainerID, trainerName)

	require.Len(t, out, 1)
	assert.Nil(t, out[0].NetAmount)
}

// TestAdminFinanceService_GetGlobalSummary_ConsistentWithPerTrainerSummary es
// el "test de consistencia" de tasks.md 7.4: el total global de un
// entrenador (dentro de ByTrainer) coincide con lo que
// PaymentHistoryService.GetReceivedSummary (el resumen de ESE entrenador en
// particular) calcula para el mismo set de filas -- esperable por
// construcción (los dos pasan por aggregateReceivedWindow), pero se verifica
// igual con datos reales de prueba en vez de asumirlo.
func TestAdminFinanceService_GetGlobalSummary_ConsistentWithPerTrainerSummary(t *testing.T) {
	net1 := 950.0
	trainerRows := []daos.ReceivedPaymentRow{
		receivedRow(1, 1, 10, "Equipo A1", "approved", 1000, &net1, summaryNow),
		receivedRow(2, 2, 11, "Equipo A2", "approved", 1000, &net1, summaryNow),
	}
	otherTrainerRows := []daos.ReceivedPaymentRow{
		receivedRow(3, 3, 20, "Equipo B1", "approved", 2000, nil, summaryNow),
	}
	taggedRows := make([]daos.ReceivedPaymentRow, 0, len(trainerRows)+len(otherTrainerRows))
	for _, r := range trainerRows {
		taggedRows = append(taggedRows, trainerTaggedRow(r.ID, r.InstallmentID, r.TeamID, *r.TeamName, 100, "Ana", "Lista", r.Status, r.GrossAmount, r.NetAmount, r.CreatedAt))
	}
	for _, r := range otherTrainerRows {
		taggedRows = append(taggedRows, trainerTaggedRow(r.ID, r.InstallmentID, r.TeamID, *r.TeamName, 200, "Beto", "Moreno", r.Status, r.GrossAmount, r.NetAmount, r.CreatedAt))
	}

	perTrainerSvc := newSummaryService(&mockPaymentHistoryDao{
		listReceivedAllFn: func(ctx *gin.Context, sellerID int64) ([]daos.ReceivedPaymentRow, error) { return trainerRows, nil },
	})
	perTrainerResp, err := perTrainerSvc.GetReceivedSummary(nil, 100, 6, "")
	require.NoError(t, err)

	globalSvc := newGlobalFinanceService(&mockAdminFinanceDao{
		listReceivedAllAllSellersFn: func(ctx *gin.Context) ([]daos.ReceivedPaymentRow, error) { return taggedRows, nil },
	})
	globalResp, err := globalSvc.GetGlobalSummary(nil, adminFinanceTestActorID, 6, "")
	require.NoError(t, err)

	var anaInGlobal *adminfinance.TrainerAmount
	for i := range globalResp.ByTrainer {
		if globalResp.ByTrainer[i].TrainerID == 100 {
			anaInGlobal = &globalResp.ByTrainer[i]
		}
	}
	require.NotNil(t, anaInGlobal, "el entrenador 100 tiene que aparecer en ByTrainer")

	// El total de Ana dentro de ByTrainer (que ve TODOS los entrenadores)
	// coincide exactamente con lo que su PROPIO GetReceivedSummary calcula
	// viendo solo sus filas -- la invariante que pide tasks.md 7.4.
	assert.Equal(t, perTrainerResp.CurrencyID, globalResp.CurrencyID)
	assert.Equal(t, len(perTrainerResp.ByTeam), len(anaInGlobal.Teams), "mismos equipos para ese entrenador")
	assert.Equal(t, sumTeamGross(perTrainerResp.ByTeam), anaInGlobal.GrossAmount, "el bruto de Ana en el global coincide con su propio resumen")
	require.NotNil(t, anaInGlobal.NetAmount)
	assert.Equal(t, sumTeamNet(perTrainerResp.ByTeam), *anaInGlobal.NetAmount, "el neto de Ana en el global coincide con su propio resumen")
}

func sumTeamGross(teams []payment.TeamAmount) float64 {
	var sum float64
	for _, t := range teams {
		sum += t.GrossAmount
	}
	return round2(sum)
}

func sumTeamNet(teams []payment.TeamAmount) float64 {
	var sum float64
	for _, t := range teams {
		if t.NetAmount != nil {
			sum += *t.NetAmount
		}
	}
	return round2(sum)
}
