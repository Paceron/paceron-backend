package trainingplan

import "time"

type PlanDayResponse struct {
	ID                int64     `json:"id"`
	SequenceNo        int       `json:"sequence_no"`
	Kind              string    `json:"kind"`
	OtherName         *string   `json:"other_name"`
	SessionID         *int64    `json:"session_id"`
	DefaultPresencial bool      `json:"default_presencial"`
	DefaultTimeFrom   *string   `json:"default_time_from"`
	DefaultTimeTo     *string   `json:"default_time_to"`
	DefaultLocation   *Location `json:"default_location"`
}

// TrainingPlanResponse.DayCount es el valor autoritativo guardado en
// dbs.TrainingPlan — nunca max(sequence_no) de Days (design.md §7.5): un
// plan de 7 días con el último vacío tiene que leerse como 7, no 5.
type TrainingPlanResponse struct {
	ID          int64             `json:"id"`
	OwnerID     int64             `json:"owner_id"`
	Name        string            `json:"name"`
	Description *string           `json:"description"`
	DayCount    int               `json:"day_count"`
	Days        []PlanDayResponse `json:"days"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}
