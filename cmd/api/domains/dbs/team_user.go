package dbs

import "time"

// TeamUser representa la asociación de un usuario a un equipo.
// Cada registro indica que un usuario pertenece a un equipo con un rol específico
// (entrenador, corredor) y un estado de la asociación. Desde el change
// suscripcion-teams-split además modela la suscripción del corredor a la
// mensualidad del equipo (membership): subscription_status / init_amount /
// paid_installments. El `team_user` es la membresía vigente; el dinero vive en
// `installments` (historial financiero, arco exclusivo con `team_id`).
type TeamUser struct {
	ID                 int64        `gorm:"column:id;primaryKey"`                                                          // ID único de la asociación
	TeamID             int64        `gorm:"column:team_id;not null;index:idx_team_users_team_id_user_id,priority:1"`       // ID del equipo
	UserID             int64        `gorm:"column:user_id;not null;index;index:idx_team_users_team_id_user_id,priority:2"` // ID del usuario
	RoleInTeam         string       `gorm:"column:role_in_team;not null"`                                                  // Rol del usuario en el equipo (entrenador, corredor)
	Status             string       `gorm:"column:status;not null;default:active"`                                         // Estado de la asociación (active, inactive)
	SubscriptionStatus string       `gorm:"column:subscription_status"`                                                    // first_payment_pending | active (nil para equipos gratis previos)
	InitAmount         float64      `gorm:"column:init_amount;not null;default:0"`                                         // Monto de la próxima cuota: el membership_fee vigente (0 = entró gratis)
	PaidInstallments   int          `gorm:"column:paid_installments;not null;default:0"`                                   // Contador de cuotas pagadas
	FreePeriods        []FreePeriod `gorm:"column:free_periods;type:jsonb;serializer:json"`                                // Tramos sin cuota: el equipo dejó de cobrar con esta membresía en curso
	AssignmentDate     time.Time    `gorm:"column:assignment_date;not null"`                                               // Fecha en que se asoció el usuario al equipo
	DeletedAt          *time.Time   `gorm:"column:deleted_at"`                                                             // Fecha de eliminación lógica (nil = activo)
	CreatedAt          time.Time    `gorm:"column:created_at;autoCreateTime"`                                              // Fecha de creación
	UpdatedAt          time.Time    `gorm:"column:updated_at;autoUpdateTime"`                                              // Fecha de última actualización
}

func (TeamUser) TableName() string {
	return "team_users"
}

// TeamMemberCount es el resultado de un COUNT GROUP BY team_id sobre
// team_users activos (CountActiveByTeams).
type TeamMemberCount struct {
	TeamID int64 `gorm:"column:team_id"`
	Count  int64 `gorm:"column:count"`
}

// FreePeriod es un tramo en el que el equipo no cobró cuota. Lo que venció hasta
// From se sigue debiendo; lo que vencería adentro no existe. To nil = sigue
// abierto.
type FreePeriod struct {
	From time.Time  `json:"from"`
	To   *time.Time `json:"to,omitempty"`
}
