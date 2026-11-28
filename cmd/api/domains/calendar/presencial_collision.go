package calendar

// PresencialCollision es el marcado de colisión de administered-calendar y
// member-calendar (design.md D8; Task 16 de asignaciones-multiples-por-dia
// sumó member-calendar, spec §9.3): un día presencial que se superpone con
// otro día presencial de otro grupo. Type es "cross_team" si algún
// colisionante es de otro equipo (gana sobre same_team), "same_team" si
// todos son del mismo equipo. Conflicts lista todos los colisionantes.
type PresencialCollision struct {
	Type      string               `json:"type"` // "same_team" | "cross_team"
	Conflicts []PresencialConflict `json:"conflicts"`
}
