package services

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/payment"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// ErrInvalidPaymentHistoryQuery indica parámetros inválidos en las consultas
// del historial de pagos. El controller lo traduce a 400 INVALID_QUERY.
var ErrInvalidPaymentHistoryQuery = errors.New("parámetros de consulta de pagos inválidos")

// paymentHistoryPageSize es el tamaño fijo de página de los listados (design D10).
const paymentHistoryPageSize = 20

// Ventana del resumen de cobros, en meses (el actual incluido).
const (
	PaymentSummaryDefaultMonths = 6
	paymentSummaryMinMonths     = 2
	paymentSummaryMaxMonths     = 12
)

// argentinaTZ corta los meses del resumen en hora argentina. Zona fija porque
// Argentina no tiene horario de verano desde 2009, y así no se depende de que
// el container tenga tzdata (design D6).
var argentinaTZ = time.FixedZone("ART", -3*3600)

// PaymentHistoryServiceInterface expone el historial de pagos y cobros del
// usuario autenticado (change historial-pagos-cobros-entrenador).
type PaymentHistoryServiceInterface interface {
	ListReceived(ctx *gin.Context, sellerID int64, filter payment.ReceivedFilter, page int) (*payment.ReceivedPaymentsResponse, error)
	ListHistory(ctx *gin.Context, userID int64, paymentType, statusGroup, profile string, page int) (*payment.HistoryPaymentsResponse, error)
	GetReceivedSummary(ctx *gin.Context, sellerID int64, months int, until string) (*payment.ReceivedSummaryResponse, error)
	GetUpcoming(ctx *gin.Context, userID int64, profile string) (*payment.UpcomingPaymentsResponse, error)
}

type paymentHistoryService struct {
	dao        daos.PaymentHistoryDaoInterface
	settingDao daos.PlatformSettingDaoInterface
	now        func() time.Time
}

// NewPaymentHistoryService depende del DAO de historial y del de ajustes, del
// que solo lee el porcentaje de comisión vigente para el neto de lo pendiente
// (change cobros-pendientes-y-vencimientos, design D5); settingDao nil = 5%.
// No combina services, así que no hace falta un delegate (design D2 de
// historial-pagos-cobros-entrenador).
func NewPaymentHistoryService(dao daos.PaymentHistoryDaoInterface, settingDao daos.PlatformSettingDaoInterface) PaymentHistoryServiceInterface {
	return &paymentHistoryService{dao: dao, settingDao: settingDao, now: time.Now}
}

func (s *paymentHistoryService) ListReceived(ctx *gin.Context, sellerID int64, filter payment.ReceivedFilter, page int) (*payment.ReceivedPaymentsResponse, error) {
	if page < 1 {
		return nil, fmt.Errorf("%w: page debe ser mayor o igual a 1", ErrInvalidPaymentHistoryQuery)
	}
	filters := daos.ReceivedPaymentFilters{
		TeamID:  filter.TeamID,
		PayerID: filter.PayerID,
		From:    filter.From,
		To:      filter.To,
	}
	if filter.StatusGroup != "" {
		statuses, ok := constants.StatusesForGroup(filter.StatusGroup)
		if !ok {
			return nil, fmt.Errorf("%w: status desconocido %q", ErrInvalidPaymentHistoryQuery, filter.StatusGroup)
		}
		filters.Statuses = statuses
	}

	rows, hasMore, err := s.dao.ListReceived(ctx, sellerID, filters, page, paymentHistoryPageSize)
	if err != nil {
		customlogger.Error(ctx, "error listing received payments", err, customlogger.TagMethod("ListReceived"))
		return nil, fmt.Errorf("error al obtener los cobros: %w", err)
	}

	items := make([]payment.ReceivedPaymentItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toReceivedPaymentItem(r))
	}
	return &payment.ReceivedPaymentsResponse{Payments: items, HasMore: hasMore}, nil
}

// ListHistory lista los pagos que hizo el usuario: suscripciones de tier y
// pagos a entrenadores. paymentType y statusGroup son filtros opcionales.
func (s *paymentHistoryService) ListHistory(ctx *gin.Context, userID int64, paymentType, statusGroup, profile string, page int) (*payment.HistoryPaymentsResponse, error) {
	if page < 1 {
		return nil, fmt.Errorf("%w: page debe ser mayor o igual a 1", ErrInvalidPaymentHistoryQuery)
	}
	if paymentType != "" && !constants.IsValidPaymentHistoryType(paymentType) {
		return nil, fmt.Errorf("%w: type desconocido %q", ErrInvalidPaymentHistoryQuery, paymentType)
	}
	if profile != "" && !constants.IsValidPaymentProfile(profile) {
		return nil, fmt.Errorf("%w: profile desconocido %q", ErrInvalidPaymentHistoryQuery, profile)
	}
	filters := daos.HistoryPaymentFilters{Type: paymentType, Profile: profile}
	if statusGroup != "" {
		statuses, ok := constants.StatusesForGroup(statusGroup)
		if !ok {
			return nil, fmt.Errorf("%w: status desconocido %q", ErrInvalidPaymentHistoryQuery, statusGroup)
		}
		filters.Statuses = statuses
	}

	rows, hasMore, err := s.dao.ListHistory(ctx, userID, filters, page, paymentHistoryPageSize)
	if err != nil {
		customlogger.Error(ctx, "error listing payment history", err, customlogger.TagMethod("ListHistory"))
		return nil, fmt.Errorf("error al obtener el historial de pagos: %w", err)
	}

	items := make([]payment.HistoryPaymentItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toHistoryPaymentItem(r))
	}
	return &payment.HistoryPaymentsResponse{Payments: items, HasMore: hasMore}, nil
}

// GetReceivedSummary resume los cobros de la ventana de meses que termina en
// until (YYYY-MM) o, si viene vacío, en el mes actual. La agregación se hace acá
// y no en SQL: el volumen por entrenador es chico y así la lógica queda
// testeable con mocks (design D9 y D14).
func (s *paymentHistoryService) GetReceivedSummary(ctx *gin.Context, sellerID int64, months int, until string) (*payment.ReceivedSummaryResponse, error) {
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

	// Una sola lectura del historial completo: la ventana del gráfico, los KPIs
	// históricos y el earliest salen del mismo set.
	allRows, err := s.dao.ListReceivedAll(ctx, sellerID)
	if err != nil {
		customlogger.Error(ctx, "error listing all received payments for summary", err, customlogger.TagMethod("GetReceivedSummary"))
		return nil, fmt.Errorf("error al obtener el resumen de cobros: %w", err)
	}
	windowEnd := end.AddDate(0, 1, 0)
	rows, earliestMonth := filterReceivedWindow(allRows, start, windowEnd)
	agg := aggregateReceivedWindow(rows, months, start)

	memberships, err := s.dao.ListTrainerFeeMemberships(ctx, sellerID)
	if err != nil {
		customlogger.Error(ctx, "error listing fee memberships for summary", err, customlogger.TagMethod("GetReceivedSummary"))
		return nil, fmt.Errorf("error al obtener el resumen de cobros: %w", err)
	}
	// `end` (primer día del ÚLTIMO mes de la ventana, ej. 1/sep), no
	// `windowEnd` (su límite EXCLUSIVO, 1/oct) -- addPendingObligations
	// arma su horizonte como windowEnd+1mes-1día; pasarle el exclusivo por
	// error corría el horizonte un mes de más (bug real, encontrado por
	// TestPaymentHistoryService_GetReceivedSummary_PendingPeriods al
	// extraer esta función).
	due, overdue, pendingPeriods, err := addPendingObligations(ctx, s.currentFeePercent(ctx), memberships, now, agg.monthly, agg.monthIndex, end)
	if err != nil {
		return nil, err
	}

	return &payment.ReceivedSummaryResponse{
		CurrencyID:        agg.currency,
		Months:            months,
		Monthly:           agg.monthly,
		ByTeam:            agg.byTeam,
		PendingCount:      agg.pendingCount,
		RejectedCount:     agg.rejectedCount,
		PendingAmount:     round2(agg.pendingAmt),
		PendingNetAmount:  round2(agg.pendingNet),
		RejectedAmount:    round2(agg.rejectedAmt),
		RejectedNetAmount: round2(agg.rejectedNet),
		PendingPeriods:    pendingPeriods,
		RejectedPeriods:   rejectedPeriodsFromRows(allRows, now),
		Payers:            payersFromRows(allRows),
		EarliestMonth:     earliestMonth,
		DueThisMonth:      due,
		Overdue:           overdue,
		GeneratedAt:       formatUTC(s.now()),
	}, nil
}

// receivedWindowAggregate es el resultado puro de agregar una ventana de
// cobros (sin pegarle a ningún DAO) -- extraído de GetReceivedSummary para
// reusarlo en Finanzas globales (D8, modulo-administrador-sistema) sin
// reescribir la lógica de agregación por mes/equipo y cálculo de neto.
type receivedWindowAggregate struct {
	monthly       []payment.MonthlyAmount
	monthIndex    map[string]int
	byTeam        []payment.TeamAmount
	pendingCount  int
	rejectedCount int
	pendingAmt    float64
	pendingNet    float64
	rejectedAmt   float64
	rejectedNet   float64
	currency      string
	// teamTrainerID/trainerName resuelven, por team_id, a qué entrenador
	// pertenece -- solo lo necesita Finanzas globales (D8) para agrupar
	// byTeam en byTrainer; GetReceivedSummary (un solo vendedor) los ignora.
	teamTrainerID map[int64]int64
	trainerName   map[int64][2]string
}

// filterReceivedWindow recorta allRows a [start, windowEnd) y devuelve
// también el mes del cobro más antiguo de TODO el set (no solo la ventana) --
// design D14, para que el frontend sepa hasta dónde puede seguir corriendo
// el gráfico hacia atrás.
func filterReceivedWindow(allRows []daos.ReceivedPaymentRow, start, windowEnd time.Time) ([]daos.ReceivedPaymentRow, *string) {
	rows := make([]daos.ReceivedPaymentRow, 0, len(allRows))
	var earliest *time.Time
	for i := range allRows {
		if !allRows[i].CreatedAt.Before(start) && allRows[i].CreatedAt.Before(windowEnd) {
			rows = append(rows, allRows[i])
		}
		if earliest == nil || allRows[i].CreatedAt.Before(*earliest) {
			earliest = &allRows[i].CreatedAt
		}
	}
	if earliest == nil {
		return rows, nil
	}
	m := earliest.In(argentinaTZ).Format("2006-01")
	return rows, &m
}

// aggregateReceivedWindow agrega cobros YA recortados a la ventana (ver
// filterReceivedWindow) en los totales mensuales y por equipo, más
// pendientes/rechazados por cuota (el último intento de cada una). Pura:
// sin pegarle a ningún DAO, mismo motivo que feePercentOf/knownNet de más
// abajo -- reusable tal cual desde Finanzas globales.
func aggregateReceivedWindow(rows []daos.ReceivedPaymentRow, months int, start time.Time) receivedWindowAggregate {
	monthly := make([]payment.MonthlyAmount, months)
	monthIndex := make(map[string]int, months)
	for i := 0; i < months; i++ {
		key := start.AddDate(0, i, 0).Format("2006-01")
		monthly[i] = payment.MonthlyAmount{Month: key}
		monthIndex[key] = i
	}

	teams := map[int64]*payment.TeamAmount{}
	teamNet := map[int64]float64{}
	monthNet := make([]float64, months)
	installments := map[int64]*installmentAttempts{}
	currency := "ARS"
	teamTrainerID := map[int64]int64{}
	trainerName := map[int64][2]string{}

	for _, r := range rows {
		if r.CurrencyID != "" {
			currency = r.CurrencyID
		}
		team, ok := teams[r.TeamID]
		if !ok {
			team = &payment.TeamAmount{TeamID: r.TeamID, TeamName: deref(r.TeamName)}
			teams[r.TeamID] = team
		}
		if r.TrainerID != nil {
			teamTrainerID[r.TeamID] = *r.TrainerID
			if _, seen := trainerName[*r.TrainerID]; !seen {
				trainerName[*r.TrainerID] = [2]string{deref(r.TrainerName), deref(r.TrainerSurname)}
			}
		}

		approved := r.Status == string(constants.PaymentStatusApproved)
		if approved {
			team.GrossAmount += r.GrossAmount
			team.ApprovedCount++
			if r.NetAmount != nil {
				teamNet[r.TeamID] += *r.NetAmount
				team.NetKnownCount++
			}
			if i, inWindow := monthIndex[r.CreatedAt.In(argentinaTZ).Format("2006-01")]; inWindow {
				monthly[i].GrossAmount += r.GrossAmount
				monthly[i].ApprovedCount++
				if r.NetAmount != nil {
					monthNet[i] += *r.NetAmount
					monthly[i].NetKnownCount++
				}
			}
		}

		attempts, ok := installments[r.InstallmentID]
		if !ok {
			attempts = &installmentAttempts{}
			installments[r.InstallmentID] = attempts
		}
		attempts.add(r, approved)
	}

	pending, rejected := 0, 0
	var pendingAmt, pendingNet, rejectedAmt, rejectedNet float64
	for _, a := range installments {
		if a.anyApproved {
			continue
		}
		gross := a.latest.GrossAmount
		net := gross - a.latest.FeeAmount
		switch constants.GroupOfPaymentStatus(a.latest.Status) {
		case constants.PaymentStatusGroupPending:
			pending++
			pendingAmt += gross
			pendingNet += net
			teams[a.latest.TeamID].PendingCount++
		case constants.PaymentStatusGroupRejected:
			rejected++
			rejectedAmt += gross
			rejectedNet += net
			teams[a.latest.TeamID].RejectedCount++
		}
	}

	for i := range monthly {
		monthly[i].GrossAmount = round2(monthly[i].GrossAmount)
		monthly[i].NetAmount = knownNet(monthNet[i], monthly[i].NetKnownCount)
	}

	byTeam := make([]payment.TeamAmount, 0, len(teams))
	for id, t := range teams {
		t.GrossAmount = round2(t.GrossAmount)
		t.NetAmount = knownNet(teamNet[id], t.NetKnownCount)
		byTeam = append(byTeam, *t)
	}
	sort.Slice(byTeam, func(i, j int) bool {
		if byTeam[i].GrossAmount != byTeam[j].GrossAmount {
			return byTeam[i].GrossAmount > byTeam[j].GrossAmount
		}
		if byTeam[i].TeamName != byTeam[j].TeamName {
			return byTeam[i].TeamName < byTeam[j].TeamName
		}
		return byTeam[i].TeamID < byTeam[j].TeamID
	})

	return receivedWindowAggregate{
		monthly: monthly, monthIndex: monthIndex, byTeam: byTeam,
		pendingCount: pending, rejectedCount: rejected,
		pendingAmt: pendingAmt, pendingNet: pendingNet,
		rejectedAmt: rejectedAmt, rejectedNet: rejectedNet,
		currency:      currency,
		teamTrainerID: teamTrainerID, trainerName: trainerName,
	}
}

// installmentAttempts guarda el último intento de pago de una cuota y si alguno
// fue aprobado: pendientes y rechazados se cuentan por cuota (design D8).
type installmentAttempts struct {
	latest      daos.ReceivedPaymentRow
	anyApproved bool
	seen        bool
}

func (a *installmentAttempts) add(r daos.ReceivedPaymentRow, approved bool) {
	if approved {
		a.anyApproved = true
	}
	if !a.seen || r.CreatedAt.After(a.latest.CreatedAt) ||
		(r.CreatedAt.Equal(a.latest.CreatedAt) && r.ID > a.latest.ID) {
		a.latest = r
		a.seen = true
	}
}

// feePercentOf es la comisión como porcentaje del bruto, a 2 decimales.
func feePercentOf(fee, gross float64) float64 {
	if gross <= 0 {
		return 0
	}
	return round2(fee / gross * 100)
}

// knownNet devuelve nil si ningún cobro del grupo tiene neto. Desde que el neto
// es bruto − comisión (design D2), todo cobro aprobado lo tiene.
func knownNet(sum float64, knownCount int) *float64 {
	if knownCount == 0 {
		return nil
	}
	v := round2(sum)
	return &v
}

func toReceivedPaymentItem(r daos.ReceivedPaymentRow) payment.ReceivedPaymentItem {
	return payment.ReceivedPaymentItem{
		ID:                r.ID,
		MPPaymentID:       r.MPPaymentID,
		Status:            r.Status,
		StatusGroup:       string(constants.GroupOfPaymentStatus(r.Status)),
		StatusDetail:      r.StatusDetail,
		GrossAmount:       round2(r.GrossAmount),
		NetAmount:         roundPtr(r.NetAmount),
		FeeAmount:         round2(r.FeeAmount),
		FeePercent:        feePercentOf(r.FeeAmount, r.GrossAmount),
		CurrencyID:        r.CurrencyID,
		PaymentMethodID:   r.PaymentMethodID,
		CreatedAt:         formatUTC(r.CreatedAt),
		InstallmentID:     r.InstallmentID,
		InstallmentNumber: r.InstallmentNumber,
		Team:              payment.PaymentTeamRef{ID: r.TeamID, Name: deref(r.TeamName)},
		Payer: payment.PaymentPayerRef{
			ID:      r.PayerID,
			Name:    deref(r.PayerName),
			Surname: deref(r.PayerSurname),
			Email:   deref(r.PayerEmail),
		},
	}
}

func toHistoryPaymentItem(r daos.HistoryPaymentRow) payment.HistoryPaymentItem {
	item := payment.HistoryPaymentItem{
		ID:                r.ID,
		MPPaymentID:       r.MPPaymentID,
		Status:            r.Status,
		StatusGroup:       string(constants.GroupOfPaymentStatus(r.Status)),
		StatusDetail:      r.StatusDetail,
		Amount:            round2(r.Amount),
		CurrencyID:        r.CurrencyID,
		PaymentMethodID:   r.PaymentMethodID,
		CreatedAt:         formatUTC(r.CreatedAt),
		InstallmentID:     r.InstallmentID,
		InstallmentNumber: r.InstallmentNumber,
	}
	if r.DueDate != nil {
		due := formatUTC(*r.DueDate)
		item.DueDate = &due
	}
	// La cuota tiene exactamente un padre (CHECK en installments): o una
	// suscripción de tier, o un equipo.
	if r.SubscriptionID != nil {
		item.Type = string(constants.PaymentHistoryTypeSubscription)
		if r.TierID != nil {
			item.Tier = &payment.PaymentTierRef{ID: *r.TierID, Name: deref(r.TierName), RoleName: deref(r.TierRoleName)}
		}
		return item
	}
	item.Type = string(constants.PaymentHistoryTypeTrainerPayment)
	if r.TeamID != nil {
		item.Team = &payment.PaymentTeamRef{ID: *r.TeamID, Name: deref(r.TeamName)}
	}
	if r.TrainerID != nil {
		item.Trainer = &payment.PaymentTrainerRef{ID: *r.TrainerID, Name: deref(r.TrainerName), Surname: deref(r.TrainerSurname)}
	}
	return item
}

func formatUTC(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func roundPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	r := round2(*v)
	return &r
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
