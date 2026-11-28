package trainingplan

// PlanActivityPayload es UNA actividad dentro de un PlanDaySlot (design.md
// §8.6, asignaciones-multiples-por-dia). Position ordena las actividades
// dentro del mismo slot — el server no exige que sea único/consecutivo
// (mismo criterio laxo que ya aplicaba a SequenceNo); el cliente lo manda
// según el orden visual del form.
//
// DefaultTimeFrom/DefaultTimeTo viajan como "HH:MM" (string) — el service
// los parsea con time.Parse("15:04", ...). DefaultTimeTo debe ser posterior
// a DefaultTimeFrom.
type PlanActivityPayload struct {
	Position          int       `json:"position" binding:"required"`
	Kind              string    `json:"kind" binding:"required"`
	OtherName         *string   `json:"other_name"`
	SessionID         *int64    `json:"session_id"`
	DefaultPresencial *bool     `json:"default_presencial"`
	DefaultTimeFrom   *string   `json:"default_time_from"`
	DefaultTimeTo     *string   `json:"default_time_to"`
	DefaultLocation   *Location `json:"default_location"`
}

// PlanDaySlot es UN día del plan (design.md §8.6): SequenceNo identifica el
// día dentro del plan, Activities es la lista (0..N) de actividades de ese
// día. Un slot con Activities vacío y un slot omitido de Days son
// equivalentes — los dos significan "sin actividades ese día" (el ex
// "rest", sin representación server-side propia).
type PlanDaySlot struct {
	SequenceNo int                   `json:"sequence_no" binding:"required"`
	Activities []PlanActivityPayload `json:"activities"`
}

// TrainingPlanRequest es el body de POST /training-plans (reemplazo total).
//
// DayCount es autoritativo (design.md §7.5/§8.6, asignaciones-multiples-por-dia):
// el server valida 2..31 y que todo SequenceNo de Days caiga en 1..DayCount,
// pero NUNCA lo deriva de la cantidad de slots/actividades — un día sin
// actividades no necesita slot (o puede llevar uno con Activities: []), así
// que contar filas "acortaría" en silencio un plan con el último día vacío.
//
// Days es anidado, no plano (Tarea 10): cada slot agrupa las N actividades
// de un sequence_no, en vez de un array plano de filas con sequence_no
// repetido — espeja el shape que ya tiene el form del frontend (una lista
// de slots) y el que necesita el preview del stamp. Un array plano
// obligaría a reagrupar en los dos lados del cable.
type TrainingPlanRequest struct {
	OwnerID     int64         `json:"owner_id" binding:"required"`
	Name        string        `json:"name" binding:"required"`
	Description *string       `json:"description"`
	DayCount    int           `json:"day_count" binding:"required"`
	Days        []PlanDaySlot `json:"days" binding:"required"`
}

// TrainingPlanUpdateRequest es el body de PUT /training-plans/{id} — parcial,
// Days (si viene) reemplaza el set entero. DayCount viaja junto con Days: si
// Days viene, DayCount también tiene que venir (no tiene sentido reemplazar
// las actividades sin decir cuántos días tiene el plan).
type TrainingPlanUpdateRequest struct {
	Name        *string        `json:"name"`
	Description *string        `json:"description"`
	DayCount    *int           `json:"day_count"`
	Days        *[]PlanDaySlot `json:"days"`
}
