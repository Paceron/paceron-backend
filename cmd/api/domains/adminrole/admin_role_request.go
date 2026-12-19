package adminrole

// GrantRequest es el DTO para que un admin otorgue el rol admin a otro usuario.
// No lleva el id del actor: sale del JWT (GetAuthUserID), no del body.
type GrantRequest struct {
	TargetUserID int64 `json:"target_user_id" binding:"required"`
}
