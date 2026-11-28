package calendar

import "simple-arq-golang/cmd/api/domains/trainingplan"

// CalendarDayRequest es el body de POST /groups/{id}/calendar (crear una
// asignación) y PUT /groups/{id}/calendar/assignments/{assignmentId} (editar
// una existente). TimeFrom/TimeTo viajan como "HH:MM"; TimeTo debe ser
// posterior a TimeFrom.
type CalendarDayRequest struct {
	// Date es la fecha de la asignación, "YYYY-MM-DD". Obligatoria en el POST
	// de creación; el PUT no mueve una asignación de fecha (§8.2 del diseño de
	// asignaciones múltiples por día) y la ignora si viene. *string (no
	// string) para poder distinguir "ausente" de "vacío" en esa validación.
	Date            *string                `json:"date"`
	Kind            string                 `json:"kind" binding:"required"`
	OtherName       *string                `json:"other_name"`
	SessionID       *int64                 `json:"session_id"`
	CancelledReason *string                `json:"cancelled_reason"`
	IsPresencial    *bool                  `json:"is_presencial"`
	TimeFrom        *string                `json:"time_from"`
	TimeTo          *string                `json:"time_to"`
	Location        *trainingplan.Location `json:"location"`
}

// StampRequest es el body de POST /groups/{id}/calendar/stamp.
// ExcludeDates es opcional: fechas "YYYY-MM-DD" del rango objetivo que se
// saltan por completo (no se crean/modifican/borran, no cuentan para el 409
// de conflictos ni para el guard de día cerrado, y no aparecen en la
// respuesta). Ausente o vacío = comportamiento idéntico a siempre.
type StampRequest struct {
	PlanID       int64    `json:"plan_id" binding:"required"`
	StartDate    string   `json:"start_date" binding:"required"` // "YYYY-MM-DD"
	Force        bool     `json:"force"`
	ExcludeDates []string `json:"exclude_dates"` // opcionales, "YYYY-MM-DD"
}
