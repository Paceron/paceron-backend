package trainingplan

import "time"

// PlanActivityResponse es UNA actividad dentro de un PlanDaySlotResponse
// (design.md §8.6, Tarea 10) — mismos campos que PlanActivityPayload más el
// ID persistido.
type PlanActivityResponse struct {
	ID                int64     `json:"id"`
	Position          int       `json:"position"`
	Kind              string    `json:"kind"`
	OtherName         *string   `json:"other_name"`
	SessionID         *int64    `json:"session_id"`
	DefaultPresencial bool      `json:"default_presencial"`
	DefaultTimeFrom   *string   `json:"default_time_from"`
	DefaultTimeTo     *string   `json:"default_time_to"`
	DefaultLocation   *Location `json:"default_location"`
}

// PlanDaySlotResponse es UN día del plan con sus actividades agrupadas
// (design.md §8.6). El server solo emite slots que tienen al menos una
// actividad — un sequence_no sin filas de PlanActivity simplemente no
// aparece en Days, que es equivalente por contrato a emitirlo con
// Activities: [] (Ruling C, Tarea 10): ningún consumidor debe asumir que
// Days cubre 1..DayCount sin huecos.
type PlanDaySlotResponse struct {
	SequenceNo int                    `json:"sequence_no"`
	Activities []PlanActivityResponse `json:"activities"`
}

// TrainingPlanResponse.DayCount es el valor autoritativo guardado en
// dbs.TrainingPlan — nunca max(sequence_no) ni len(Days) (design.md §7.5):
// un plan de 7 días con el último vacío tiene que leerse como 7, no 5 (ni
// la cantidad de slots con contenido).
type TrainingPlanResponse struct {
	ID          int64                 `json:"id"`
	OwnerID     int64                 `json:"owner_id"`
	Name        string                `json:"name"`
	Description *string               `json:"description"`
	DayCount    int                   `json:"day_count"`
	Days        []PlanDaySlotResponse `json:"days"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
}
