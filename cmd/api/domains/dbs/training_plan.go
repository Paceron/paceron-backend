package dbs

import "time"

// TrainingPlan es un template reusable, sin caducidad propia. Se borra
// físico (no soft-delete) — ver design.md D1.
//
// DayCount (2..31) es explícito porque, con slots que pueden quedar vacíos
// (ningún PlanActivity para ese sequence_no), la cantidad de días del plan
// ya no se puede derivar de max(sequence_no) de sus filas — un día vacío al
// final "acortaría" el plan en silencio (design.md §7.5).
type TrainingPlan struct {
	ID          int64     `gorm:"column:id;primaryKey"`
	OwnerID     int64     `gorm:"column:owner_id;not null;index"`
	Name        string    `gorm:"column:name;not null"`
	Description *string   `gorm:"column:description"`
	DayCount    int       `gorm:"column:day_count;not null;default:7"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

func (TrainingPlan) TableName() string { return "training_plans" }
