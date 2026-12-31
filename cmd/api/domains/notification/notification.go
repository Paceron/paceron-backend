// Package notification es el contrato del centro de notificaciones.
package notification

import "time"

// Response es un aviso guardado. Role es "corredor", "entrenador" o vacío si vale
// para los dos.
type Response struct {
	ID        int64     `json:"id"`
	Type      string    `json:"type"`
	Role      string    `json:"role"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Route     string    `json:"route"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

type ListResponse struct {
	Items   []Response `json:"items"`
	HasMore bool       `json:"has_more"`
}

// UnreadResponse separa por rol: quien tiene los dos ve también lo que le espera
// en el otro. Los avisos sin rol cuentan en ambos.
type UnreadResponse struct {
	Runner  int64 `json:"runner"`
	Trainer int64 `json:"trainer"`
	Total   int64 `json:"total"`
}

// MarkReadRequest sin ids marca todos los del rol (o todos, sin rol).
type MarkReadRequest struct {
	IDs  []int64 `json:"ids"`
	Role string  `json:"role"`
}

type MarkReadResponse struct {
	Updated int64 `json:"updated"`
}
