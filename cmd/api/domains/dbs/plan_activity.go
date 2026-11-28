package dbs

import "time"

// PlanActivity es una actividad de un slot secuencial (1..day_count) de un
// TrainingPlan. SequenceNo ya no es único por plan: un mismo día del plan
// puede tener N actividades (design.md §7.5), ordenadas entre sí por
// Position. Los campos default_* son informativos para el momento del stamp
// (ver el change de calendario), no afectan nada del catálogo en sí.
type PlanActivity struct {
	ID                int64   `gorm:"column:id;primaryKey"`
	PlanID            int64   `gorm:"column:plan_id;not null;index"`
	SequenceNo        int     `gorm:"column:sequence_no;not null"`
	Position          int     `gorm:"column:position;not null;default:1"`
	Kind              string  `gorm:"column:kind;not null"`
	OtherName         *string `gorm:"column:other_name"`
	SessionID         *int64  `gorm:"column:session_id"`
	DefaultPresencial bool    `gorm:"column:default_presencial;not null;default:false"`
	// DefaultTimeFrom/DefaultTimeTo: mismo caveat de UTC que
	// GroupAssignment.TimeFrom/To — siempre leer con .UTC() antes de
	// extraer Hour()/Minute(), nunca confiar en el time.Local del valor leído.
	DefaultTimeFrom *time.Time `gorm:"column:default_time_from"`
	DefaultTimeTo   *time.Time `gorm:"column:default_time_to"`
	DefaultLocation *string    `gorm:"column:default_location;type:jsonb"`
}

func (PlanActivity) TableName() string { return "plan_activities" }
