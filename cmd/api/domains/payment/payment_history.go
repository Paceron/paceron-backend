package payment

import "time"

// DTOs del historial de pagos y cobros del entrenador
// (change historial-pagos-cobros-entrenador).

// PaymentTeamRef identifica al equipo de un cobro.
type PaymentTeamRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// PaymentPayerRef identifica al corredor que pagó un cobro. Sale de
// installments.user_id: payments.user_id no es confiable.
type PaymentPayerRef struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Surname string `json:"surname"`
	Email   string `json:"email"`
}

// AmountPeriod es el monto y la cantidad de cuotas de un período. Amount es
// bruto y NetAmount es el neto (bruto menos la comisión de Paceron).
type AmountPeriod struct {
	Count     int     `json:"count"`
	Amount    float64 `json:"amount"`
	NetAmount float64 `json:"net_amount"`
}

// PeriodAmounts agrupa los períodos que ofrece el selector de los KPIs.
//
//   - all: cuotas vencidas + las que vencen en el mes en curso.
//   - current: cuotas que vencen en el mes en curso.
//   - last: cuotas que vencen en el mes anterior.
//   - quarter: cuotas que vencen en el mes en curso y los dos anteriores.
type PeriodAmounts struct {
	All     AmountPeriod `json:"all"`
	Current AmountPeriod `json:"current"`
	Last    AmountPeriod `json:"last"`
	Quarter AmountPeriod `json:"quarter"`
}

// ReceivedFilter agrupa los filtros del listado de cobros. From es inclusivo y
// To es exclusivo, ambos en hora argentina.
type ReceivedFilter struct {
	TeamID      *int64
	PayerID     *int64
	StatusGroup string
	From        *time.Time
	To          *time.Time
}

// ReceivedPaymentItem es un cobro de membresía de equipo. NetAmount es el bruto
// menos la comisión de Paceron, y es nil solo si el cobro no está aprobado
// (change cobros-pendientes-y-vencimientos, design D2).
type ReceivedPaymentItem struct {
	ID                int64           `json:"id"`
	MPPaymentID       string          `json:"mp_payment_id"`
	Status            string          `json:"status"`
	StatusGroup       string          `json:"status_group"`
	StatusDetail      string          `json:"status_detail"`
	GrossAmount       float64         `json:"gross_amount"`
	NetAmount         *float64        `json:"net_amount"`
	FeeAmount         float64         `json:"fee_amount"`
	FeePercent        float64         `json:"fee_percent"`
	CurrencyID        string          `json:"currency_id"`
	PaymentMethodID   string          `json:"payment_method_id"`
	CreatedAt         string          `json:"created_at"`
	InstallmentID     int64           `json:"installment_id"`
	InstallmentNumber int             `json:"installment_number"`
	Team              PaymentTeamRef  `json:"team"`
	Payer             PaymentPayerRef `json:"payer"`
}

// ReceivedPaymentsResponse es la página de GET /api/v1/payments/received.
type ReceivedPaymentsResponse struct {
	Payments []ReceivedPaymentItem `json:"payments"`
	HasMore  bool                  `json:"has_more"`
}

// PaymentTierRef identifica el tier de un pago de suscripción.
type PaymentTierRef struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	RoleName string `json:"role_name"`
}

// PaymentTrainerRef identifica al entrenador que recibió un pago de membresía.
type PaymentTrainerRef struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Surname string `json:"surname"`
}

// HistoryPaymentItem es un pago del historial del usuario. Type es
// "subscription" (tier) o "trainer_payment" (membresía de un equipo); según el
// tipo viene Tier, o Team + Trainer, y el otro par queda en null.
type HistoryPaymentItem struct {
	ID                int64              `json:"id"`
	MPPaymentID       string             `json:"mp_payment_id"`
	Type              string             `json:"type"`
	Status            string             `json:"status"`
	StatusGroup       string             `json:"status_group"`
	StatusDetail      string             `json:"status_detail"`
	Amount            float64            `json:"amount"`
	CurrencyID        string             `json:"currency_id"`
	PaymentMethodID   string             `json:"payment_method_id"`
	CreatedAt         string             `json:"created_at"`
	InstallmentID     int64              `json:"installment_id"`
	InstallmentNumber int                `json:"installment_number"`
	DueDate           *string            `json:"due_date"`
	Tier              *PaymentTierRef    `json:"tier"`
	Team              *PaymentTeamRef    `json:"team"`
	Trainer           *PaymentTrainerRef `json:"trainer"`
}

// HistoryPaymentsResponse es la página de GET /api/v1/payments/history.
type HistoryPaymentsResponse struct {
	Payments []HistoryPaymentItem `json:"payments"`
	HasMore  bool                 `json:"has_more"`
}

// MonthlyAmount es el total cobrado en un mes (YYYY-MM, hora argentina). Los
// Pending* son las obligaciones sin pagar que vencen en ese mes (change
// cobros-pendientes-y-vencimientos, design D5).
type MonthlyAmount struct {
	Month            string   `json:"month"`
	GrossAmount      float64  `json:"gross_amount"`
	NetAmount        *float64 `json:"net_amount"`
	ApprovedCount    int      `json:"approved_count"`
	NetKnownCount    int      `json:"net_known_count"`
	PendingAmount    float64  `json:"pending_amount"`
	PendingNetAmount float64  `json:"pending_net_amount"`
	PendingCount     int      `json:"pending_count"`
}

// ObligationItem es una cuota esperada que todavía no se pagó: no existe como
// fila, se calcula a partir de la membresía (design D3).
type ObligationItem struct {
	Team              PaymentTeamRef  `json:"team"`
	Payer             PaymentPayerRef `json:"payer"`
	InstallmentNumber int             `json:"installment_number"`
	Amount            float64         `json:"amount"`
	// NetAmount es Amount menos la comisión vigente de Paceron, con el mismo
	// cálculo que ObligationsBlock.NetAmount: el entrenador ve siempre el neto.
	NetAmount float64 `json:"net_amount"`
	DueDate   string  `json:"due_date"`
	// Trainer solo viene en Finanzas globales (D8, modulo-administrador-sistema)
	// -- el resumen de un entrenador puntual no lo necesita, ya sabe que son
	// sus propias cuotas.
	Trainer *PaymentTrainerRef `json:"trainer,omitempty"`
}

// ObligationsBlock agrupa obligaciones sin pagar del mes actual.
type ObligationsBlock struct {
	Count     int              `json:"count"`
	Amount    float64          `json:"amount"`
	NetAmount float64          `json:"net_amount"`
	Items     []ObligationItem `json:"items"`
}

// TeamAmount es el total cobrado por un equipo dentro de la ventana.
type TeamAmount struct {
	TeamID        int64    `json:"team_id"`
	TeamName      string   `json:"team_name"`
	GrossAmount   float64  `json:"gross_amount"`
	NetAmount     *float64 `json:"net_amount"`
	ApprovedCount int      `json:"approved_count"`
	NetKnownCount int      `json:"net_known_count"`
	PendingCount  int      `json:"pending_count"`
	RejectedCount int      `json:"rejected_count"`
}

// ReceivedSummaryResponse es la respuesta de GET /api/v1/payments/received/summary.
type ReceivedSummaryResponse struct {
	CurrencyID    string          `json:"currency_id"`
	Months        int             `json:"months"`
	Monthly       []MonthlyAmount `json:"monthly"`
	ByTeam        []TeamAmount    `json:"by_team"`
	PendingCount  int             `json:"pending_count"`
	RejectedCount int             `json:"rejected_count"`
	// Montos de esas mismas cuotas (el último intento de cada una), en bruto y
	// en neto (bruto menos la comisión del intento).
	PendingAmount     float64 `json:"pending_amount"`
	PendingNetAmount  float64 `json:"pending_net_amount"`
	RejectedAmount    float64 `json:"rejected_amount"`
	RejectedNetAmount float64 `json:"rejected_net_amount"`
	// PendingPeriods y RejectedPeriods son los montos y cantidades de cuotas
	// para el selector de los KPIs. PendingPeriods sale de las obligaciones
	// esperadas (cuotas sin pagar), no de los intentos de pago; RejectedPeriods
	// sí sale de los intentos rechazados.
	PendingPeriods  PeriodAmounts `json:"pending_periods"`
	RejectedPeriods PeriodAmounts `json:"rejected_periods"`
	// Payers son los corredores con cobros en el historial, para el filtro por
	// corredor del listado. Se ordenan por nombre y apellido.
	Payers []PaymentPayerRef `json:"payers"`
	// EarliestMonth es el primer mes con cobros del vendedor (YYYY-MM, hora
	// argentina), o null si no tiene ninguno (design D14).
	EarliestMonth *string `json:"earliest_month"`
	// DueThisMonth vence desde hoy hasta fin del mes actual; Overdue es todo
	// lo que ya venció sin pagar, de este mes o de meses anteriores (design D4
	// y D5). No dependen de la ventana de meses.
	DueThisMonth ObligationsBlock `json:"due_this_month"`
	Overdue      ObligationsBlock `json:"overdue"`
	GeneratedAt  string           `json:"generated_at"`
}

// UpcomingPaymentItem es la próxima cuota sin pagar de una membresía de equipo
// (Type "trainer_payment", con Team y Trainer) o de una suscripción de tier
// (Type "subscription", con Tier). OverdueCount cuenta las cuotas sin pagar
// que ya vencieron (design D6).
type UpcomingPaymentItem struct {
	Type              string             `json:"type"`
	Team              *PaymentTeamRef    `json:"team"`
	Trainer           *PaymentTrainerRef `json:"trainer"`
	Tier              *PaymentTierRef    `json:"tier"`
	InstallmentNumber int                `json:"installment_number"`
	Amount            float64            `json:"amount"`
	CurrencyID        string             `json:"currency_id"`
	DueDate           string             `json:"due_date"`
	Overdue           bool               `json:"overdue"`
	OverdueCount      int                `json:"overdue_count"`
}

// UpcomingPaymentsResponse es la respuesta de GET /api/v1/payments/upcoming.
type UpcomingPaymentsResponse struct {
	Items []UpcomingPaymentItem `json:"items"`
}
