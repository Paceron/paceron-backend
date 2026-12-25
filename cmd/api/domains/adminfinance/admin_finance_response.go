package adminfinance

import "simple-arq-golang/cmd/api/domains/payment"

// TrainerAmount es el total cobrado por un entrenador dentro de la ventana,
// con sus equipos anidados debajo (D8, modulo-administrador-sistema,
// decisión del usuario 2026-12-19: ambos niveles en una sola respuesta, no
// dos requests separados). Teams reusa payment.TeamAmount tal cual -- es la
// misma agregación por equipo que ya existe, filtrada a los equipos de este
// entrenador.
type TrainerAmount struct {
	TrainerID      int64                `json:"trainer_id"`
	TrainerName    string               `json:"trainer_name"`
	TrainerSurname string               `json:"trainer_surname"`
	GrossAmount    float64              `json:"gross_amount"`
	NetAmount      *float64             `json:"net_amount"`
	ApprovedCount  int                  `json:"approved_count"`
	NetKnownCount  int                  `json:"net_known_count"`
	Teams          []payment.TeamAmount `json:"teams"`
}

// GlobalReceivedSummaryResponse es la respuesta de
// GET /admin/finance/summary -- misma forma que payment.ReceivedSummaryResponse
// (reusa Monthly/ObligationsBlock/PeriodAmounts tal cual) pero ByTeam pasa a
// ByTrainer con los equipos anidados, y sin Payers (acá sería "todos los
// corredores de la plataforma", no un selector de filtro útil).
type GlobalReceivedSummaryResponse struct {
	CurrencyID        string                   `json:"currency_id"`
	Months            int                      `json:"months"`
	Monthly           []payment.MonthlyAmount  `json:"monthly"`
	ByTrainer         []TrainerAmount          `json:"by_trainer"`
	PendingCount      int                      `json:"pending_count"`
	RejectedCount     int                      `json:"rejected_count"`
	PendingAmount     float64                  `json:"pending_amount"`
	PendingNetAmount  float64                  `json:"pending_net_amount"`
	RejectedAmount    float64                  `json:"rejected_amount"`
	RejectedNetAmount float64                  `json:"rejected_net_amount"`
	PendingPeriods    payment.PeriodAmounts    `json:"pending_periods"`
	RejectedPeriods   payment.PeriodAmounts    `json:"rejected_periods"`
	EarliestMonth     *string                  `json:"earliest_month"`
	DueThisMonth      payment.ObligationsBlock `json:"due_this_month"`
	Overdue           payment.ObligationsBlock `json:"overdue"`
	GeneratedAt       string                   `json:"generated_at"`
}
