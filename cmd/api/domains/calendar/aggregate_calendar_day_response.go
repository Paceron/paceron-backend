package calendar

// AggregateCalendarDayResponse es el item del calendario agregado
// (member-calendar/administered-calendar, design.md D8): los campos de
// CalendarDayResponse embebidos, más group_id/group_name/team_id/team_name
// embebidos planos, resueltos server-side. El GroupID propio sombra al del
// struct embebido en el JSON (regla de profundidad de encoding/json).
type AggregateCalendarDayResponse struct {
	CalendarDayResponse

	GroupID   int64  `json:"group_id"`
	GroupName string `json:"group_name"`
	TeamID    int64  `json:"team_id"`
	TeamName  string `json:"team_name"`

	// PresencialCollision se completa tanto en administered-calendar como en
	// member-calendar (Task 16, asignaciones-multiples-por-dia, spec §9.3):
	// días presenciales que se superponen con otro día presencial de otro
	// grupo. En administered-calendar los grupos comparten dueño; en
	// member-calendar pueden pertenecer a equipos de dueños distintos — ahí
	// es, además, un aviso de LECTURA, nunca un bloqueo de escritura. nil =
	// sin colisión, omitido en el JSON.
	PresencialCollision *PresencialCollision `json:"presencial_collision,omitempty"`
}
