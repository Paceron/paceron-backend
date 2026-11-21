package dbs

import "time"

// GroupAssignment es una fila de una asignación del calendario real de un
// grupo — un grupo puede tener N asignaciones en una misma fecha (D1 de
// asignaciones-multiples-por-dia), direccionadas por su propio id. Un día sin
// filas es un día de descanso: no hay más kind "rest" ni invariante
// uno-por-día que este modelo deba afirmar.
type GroupAssignment struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	GroupID   int64     `gorm:"column:group_id;not null;index:idx_group_assignments_group_date"`
	Date      time.Time `gorm:"column:date;type:date;not null;index:idx_group_assignments_group_date"`
	Kind      string    `gorm:"column:kind;not null"`
	OtherName *string   `gorm:"column:other_name"`
	// SessionInstanceID apunta a una copia inmutable de la Session del catálogo
	// (design.md asignacion-por-instanciacion D1) — nunca al catálogo.
	SessionInstanceID *int64  `gorm:"column:session_instance_id;index"`
	CancelledReason   *string `gorm:"column:cancelled_reason"`
	IsPresencial      bool    `gorm:"column:is_presencial;not null;default:false"`
	// TimeFrom/TimeTo son horarios sueltos (sin fecha real)
	// persistidos como timestamptz con fecha 0000-01-01 — Postgres siempre
	// devuelve timestamptz convertido al TimeZone de la sesión, y el driver lo
	// escanea en time.Local, así que estos valores SIEMPRE se escriben y leen
	// en UTC por convención (nunca confiar en .Location() del valor leído,
	// llamar .UTC() antes de leer Hour()/Minute()) — si no, la hora se corrompe
	// por el offset de time.Local en cada round-trip.
	TimeFrom *time.Time `gorm:"column:time_from"`
	TimeTo   *time.Time `gorm:"column:time_to"`
	Location *string    `gorm:"column:location;type:jsonb"`
	// PresencialOpenedAt/PresencialClosedAt marcan la apertura/cierre del
	// entrenamiento presencial (design.md Gap 26 D5): abierta = opened != NULL
	// && closed == NULL; cerrada = closed != NULL (final, sin reopen). El
	// estado muere con el día: si el día se reasigna a otra instancia,
	// Upsert los limpia.
	PresencialOpenedAt *time.Time `gorm:"column:presencial_opened_at"`
	PresencialClosedAt *time.Time `gorm:"column:presencial_closed_at"`
	// Position ordena las asignaciones sin horario dentro de un mismo
	// (group_id, date) — design.md §7.4. Se asigna en el POST como
	// max(position)+1 dentro del día; no hay endpoint de reordenamiento.
	Position     int       `gorm:"column:position;not null;default:1"`
	SourcePlanID *int64    `gorm:"column:source_plan_id"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

func (GroupAssignment) TableName() string { return "group_assignments" }
