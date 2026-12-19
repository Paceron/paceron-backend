package adminuser

import "time"

// UserRow es la proyección de un usuario para el listado administrativo
// (sección 5 de tasks.md, modulo-administrador-sistema) -- a diferencia de
// /users/search, expone estado de cuenta, roles asignados y fecha de alta.
type UserRow struct {
	UserID    int64     `json:"user_id"`
	Name      string    `json:"name"`
	Surname   string    `json:"surname"`
	Email     string    `json:"email"`
	Status    string    `json:"status"`
	Roles     []string  `json:"roles"`
	CreatedAt time.Time `json:"created_at"`
}

// ListResponse es la respuesta paginada de GET /admin/users.
type ListResponse struct {
	Users    []UserRow `json:"users"`
	Total    int64     `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"page_size"`
}
