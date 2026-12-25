package services

import (
	"fmt"
	"sort"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/adminfinance"
	"simple-arq-golang/cmd/api/domains/payment"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// AdminFinanceServiceInterface cubre Finanzas globales (D8,
// modulo-administrador-sistema): el equivalente de
// PaymentHistoryService.GetReceivedSummary pero sin scope de un solo
// vendedor. Reusa toda la agregación pura ya extraída para ese otro service
// (aggregateReceivedWindow, addPendingObligations, rejectedPeriodsFromRows)
// -- el único cálculo nuevo es groupTeamsByTrainer (agrupar byTeam bajo su
// entrenador, con los equipos anidados debajo).
type AdminFinanceServiceInterface interface {
	GetGlobalSummary(ctx *gin.Context, actorID int64, months int, until string) (*adminfinance.GlobalReceivedSummaryResponse, error)
}

type adminFinanceService struct {
	roleDao     daos.RoleDaoInterface
	userRoleDao daos.UserRoleDaoInterface
	dao         daos.AdminFinanceDaoInterface
	settingDao  daos.PlatformSettingDaoInterface
	now         func() time.Time
}

func NewAdminFinanceService(
	roleDao daos.RoleDaoInterface,
	userRoleDao daos.UserRoleDaoInterface,
	dao daos.AdminFinanceDaoInterface,
	settingDao daos.PlatformSettingDaoInterface,
) AdminFinanceServiceInterface {
	return &adminFinanceService{roleDao: roleDao, userRoleDao: userRoleDao, dao: dao, settingDao: settingDao, now: time.Now}
}

func (s *adminFinanceService) currentFeePercent(ctx *gin.Context) float64 {
	if s.settingDao == nil {
		return daos.DefaultMarketplaceFeePercent
	}
	percent, setting, err := s.settingDao.Get(ctx, "marketplace_fee_percent", daos.DefaultMarketplaceFeePercent)
	if err != nil || setting == nil {
		return daos.DefaultMarketplaceFeePercent
	}
	return percent
}

// GetGlobalSummary es el resumen de cobros de TODA la plataforma -- misma
// ventana de meses y misma forma de respuesta que GetReceivedSummary
// (payment_history_service.go), con ByTeam reemplazado por ByTrainer (ambos
// niveles anidados, decisión del usuario 2026-12-19) y sin Payers (acá sería
// "todos los corredores de la plataforma", no un selector de filtro útil).
func (s *adminFinanceService) GetGlobalSummary(ctx *gin.Context, actorID int64, months int, until string) (*adminfinance.GlobalReceivedSummaryResponse, error) {
	isAdmin, err := IsPlatformAdmin(ctx, s.roleDao, s.userRoleDao, actorID)
	if err != nil {
		customlogger.Error(ctx, "error checking admin role for global finance summary", err, customlogger.TagMethod("GetGlobalSummary"))
		return nil, fmt.Errorf("error al obtener el resumen financiero")
	}
	if !isAdmin {
		return nil, fmt.Errorf("no sos administrador de la plataforma")
	}
	if months < paymentSummaryMinMonths || months > paymentSummaryMaxMonths {
		return nil, fmt.Errorf("%w: months debe estar entre %d y %d", ErrInvalidPaymentHistoryQuery, paymentSummaryMinMonths, paymentSummaryMaxMonths)
	}

	now := s.now().In(argentinaTZ)
	currentMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, argentinaTZ)
	end := currentMonth
	if until != "" {
		parsed, err := time.ParseInLocation("2006-01", until, argentinaTZ)
		if err != nil {
			return nil, fmt.Errorf("%w: until debe tener formato YYYY-MM", ErrInvalidPaymentHistoryQuery)
		}
		if parsed.After(currentMonth) {
			return nil, fmt.Errorf("%w: until no puede ser posterior al mes actual", ErrInvalidPaymentHistoryQuery)
		}
		end = parsed
	}
	start := end.AddDate(0, -(months - 1), 0)

	allRows, err := s.dao.ListReceivedAllAllSellers(ctx)
	if err != nil {
		customlogger.Error(ctx, "error listing all received payments for global summary", err, customlogger.TagMethod("GetGlobalSummary"))
		return nil, fmt.Errorf("error al obtener el resumen financiero")
	}
	windowEnd := end.AddDate(0, 1, 0)
	rows, earliestMonth := filterReceivedWindow(allRows, start, windowEnd)
	agg := aggregateReceivedWindow(rows, months, start)
	byTrainer := groupTeamsByTrainer(agg.byTeam, agg.teamTrainerID, agg.trainerName)

	memberships, err := s.dao.ListAllFeeMemberships(ctx)
	if err != nil {
		customlogger.Error(ctx, "error listing all fee memberships for global summary", err, customlogger.TagMethod("GetGlobalSummary"))
		return nil, fmt.Errorf("error al obtener el resumen financiero")
	}
	due, overdue, pendingPeriods, err := addPendingObligations(ctx, s.currentFeePercent(ctx), memberships, now, agg.monthly, agg.monthIndex, end)
	if err != nil {
		return nil, err
	}

	return &adminfinance.GlobalReceivedSummaryResponse{
		CurrencyID:        agg.currency,
		Months:            months,
		Monthly:           agg.monthly,
		ByTrainer:         byTrainer,
		PendingCount:      agg.pendingCount,
		RejectedCount:     agg.rejectedCount,
		PendingAmount:     round2(agg.pendingAmt),
		PendingNetAmount:  round2(agg.pendingNet),
		RejectedAmount:    round2(agg.rejectedAmt),
		RejectedNetAmount: round2(agg.rejectedNet),
		PendingPeriods:    pendingPeriods,
		RejectedPeriods:   rejectedPeriodsFromRows(allRows, now),
		EarliestMonth:     earliestMonth,
		DueThisMonth:      due,
		Overdue:           overdue,
		GeneratedAt:       formatUTC(s.now()),
	}, nil
}

// groupTeamsByTrainer agrupa el byTeam de aggregateReceivedWindow bajo su
// entrenador (D8, modulo-administrador-sistema, Finanzas globales — ambos
// niveles en una sola respuesta, decisión del usuario 2026-12-19). Pura:
// recibe los mapas que aggregateReceivedWindow ya resolvió, no vuelve a leer
// rows. Un equipo sin vendedor resuelto en ninguna fila (dato legacy, nunca
// debería pasar en la práctica: todo team_subscription payment tiene
// seller_user_id) queda fuera del agrupado -- no hay bajo qué entrenador
// ponerlo.
func groupTeamsByTrainer(byTeam []payment.TeamAmount, teamTrainerID map[int64]int64, trainerName map[int64][2]string) []adminfinance.TrainerAmount {
	trainers := map[int64]*adminfinance.TrainerAmount{}
	trainerNetSum := map[int64]float64{}
	order := make([]int64, 0, len(teamTrainerID))

	for _, team := range byTeam {
		trainerID, ok := teamTrainerID[team.TeamID]
		if !ok {
			continue
		}
		t, ok := trainers[trainerID]
		if !ok {
			names := trainerName[trainerID]
			t = &adminfinance.TrainerAmount{TrainerID: trainerID, TrainerName: names[0], TrainerSurname: names[1]}
			trainers[trainerID] = t
			order = append(order, trainerID)
		}
		t.GrossAmount += team.GrossAmount
		t.ApprovedCount += team.ApprovedCount
		if team.NetAmount != nil {
			trainerNetSum[trainerID] += *team.NetAmount
			t.NetKnownCount += team.NetKnownCount
		}
		t.Teams = append(t.Teams, team)
	}

	out := make([]adminfinance.TrainerAmount, 0, len(order))
	for _, id := range order {
		t := trainers[id]
		t.GrossAmount = round2(t.GrossAmount)
		t.NetAmount = knownNet(trainerNetSum[id], t.NetKnownCount)
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].GrossAmount != out[j].GrossAmount {
			return out[i].GrossAmount > out[j].GrossAmount
		}
		if out[i].TrainerSurname != out[j].TrainerSurname {
			return out[i].TrainerSurname < out[j].TrainerSurname
		}
		return out[i].TrainerID < out[j].TrainerID
	})
	return out
}
