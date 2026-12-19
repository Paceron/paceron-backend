package dbs

import "time"

// AdminAuditLog registra toda acción administrativa de plataforma (otorgar/
// revocar el rol admin, cambiar el estado de la cuenta de un tercero, editar
// un tier/permiso, publicar una versión de ToS, cambiar el estado de un
// ticket de soporte, etc.). Es append-only: no se actualiza ni se borra
// ninguna fila, solo se insertan nuevas. Before/After son JSON serializado
// (nullable: no todas las acciones tienen un estado anterior, ej. otorgar un
// rol que antes no existía).
type AdminAuditLog struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	ActorID    int64     `gorm:"column:actor_user_id;not null;index"`
	Action     string    `gorm:"column:action;not null"`      // ej. "user.status_changed", "role.admin_granted"
	EntityType string    `gorm:"column:entity_type;not null"` // ej. "user", "tier", "tos_version"
	EntityID   int64     `gorm:"column:entity_id;not null"`
	Before     *string   `gorm:"column:before;type:jsonb"`
	After      *string   `gorm:"column:after;type:jsonb"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime;index"`
}

func (AdminAuditLog) TableName() string {
	return "admin_audit_log"
}
