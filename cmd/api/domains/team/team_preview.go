package team

import (
	"time"

	"simple-arq-golang/cmd/api/domains/group"
)

// TeamPreviewMember es la ficha pública de un miembro del equipo en la vista
// previa. Deliberadamente NO expone email, rol ni estado de la membresía: el
// endpoint lo puede leer cualquier usuario autenticado, incluido un no-miembro.
type TeamPreviewMember struct {
	UserID   int64     `json:"user_id"`   // ID del miembro
	Name     string    `json:"name"`      // Nombre
	Surname  string    `json:"surname"`   // Apellido
	PhotoURL *string   `json:"photo_url"` // URL pública de la foto (nil = sin foto)
	GroupIDs []int64   `json:"group_ids"` // Grupos del equipo a los que pertenece (vacío = ninguno)
	JoinedAt time.Time `json:"joined_at"` // Fecha en que se asoció al equipo
}

// TeamPreviewResponse es la respuesta de GET /api/v1/teams/{id}/preview:
// el equipo, sus grupos y su roster público en una sola llamada.
type TeamPreviewResponse struct {
	Team    TeamResponse          `json:"team"`    // Datos del equipo (incluye can_receive_payments)
	Groups  []group.GroupResponse `json:"groups"`  // Grupos activos del equipo
	Members []TeamPreviewMember   `json:"members"` // Roster público
}
