package adminoperations

import "time"

// OnlineUserRow es un usuario con last_seen_at dentro de la ventana vigente
// (D4, Supervisión operativa, modulo-administrador-sistema).
type OnlineUserRow struct {
	UserID     int64     `json:"user_id"`
	Name       string    `json:"name"`
	Surname    string    `json:"surname"`
	Email      string    `json:"email"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

// OnlineUsersResponse es la respuesta paginada de GET /admin/online-users.
type OnlineUsersResponse struct {
	Users         []OnlineUserRow `json:"users"`
	Total         int64           `json:"total"`
	Page          int             `json:"page"`
	PageSize      int             `json:"page_size"`
	WindowMinutes int             `json:"window_minutes"`
}

// OperationalSummaryResponse agrega las métricas del panel principal que ya
// se pueden calcular sin depender de los módulos de Finanzas globales (Fase
// 6) o Soporte (Fase 8), que todavía no existen -- "tickets abiertos" y
// "cobrado este mes" quedan fuera a propósito (ver tasks.md 6.4).
type OperationalSummaryResponse struct {
	UsersOnline     int64 `json:"users_online"`
	SignupsToday    int64 `json:"signups_today"`
	SignupsThisWeek int64 `json:"signups_this_week"`
	LiveSessions    int   `json:"live_sessions"`
	WindowMinutes   int   `json:"window_minutes"`
}
