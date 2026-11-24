package trainingplan

// PlanDayRequest.DefaultTimeFrom/DefaultTimeTo viajan como "HH:MM" (string) —
// el service los parsea con time.Parse("15:04", ...). DefaultTimeTo debe ser
// posterior a DefaultTimeFrom.
type PlanDayRequest struct {
	SequenceNo        int       `json:"sequence_no" binding:"required"`
	Kind              string    `json:"kind" binding:"required"`
	OtherName         *string   `json:"other_name"`
	SessionID         *int64    `json:"session_id"`
	DefaultPresencial *bool     `json:"default_presencial"`
	DefaultTimeFrom   *string   `json:"default_time_from"`
	DefaultTimeTo     *string   `json:"default_time_to"`
	DefaultLocation   *Location `json:"default_location"`
}

// TrainingPlanRequest es el body de POST /training-plans (reemplazo total).
//
// DayCount es autoritativo (design.md §7.5, asignaciones-multiples-por-dia):
// el server valida 2..31 y que todo SequenceNo de Days caiga en 1..DayCount,
// pero NUNCA lo deriva de la cantidad de filas de Days — un día sin
// actividades (el ex "rest") no tiene fila, así que contar filas
// "acortaría" en silencio un plan con el último día vacío. El shape anidado
// de Days (slots con N actividades cada uno) es trabajo de la Tarea 10; acá
// Days sigue siendo la lista plana de PlanDayRequest de antes.
type TrainingPlanRequest struct {
	OwnerID     int64            `json:"owner_id" binding:"required"`
	Name        string           `json:"name" binding:"required"`
	Description *string          `json:"description"`
	DayCount    int              `json:"day_count" binding:"required"`
	Days        []PlanDayRequest `json:"days" binding:"required"`
}

// TrainingPlanUpdateRequest es el body de PUT /training-plans/{id} — parcial,
// Days (si viene) reemplaza el set entero. DayCount viaja junto con Days: si
// Days viene, DayCount también tiene que venir (no tiene sentido reemplazar
// las actividades sin decir cuántos días tiene el plan).
type TrainingPlanUpdateRequest struct {
	Name        *string           `json:"name"`
	Description *string           `json:"description"`
	DayCount    *int              `json:"day_count"`
	Days        *[]PlanDayRequest `json:"days"`
}
