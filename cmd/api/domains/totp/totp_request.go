package totp

// VerifyRequest es el código de 6 dígitos que la app autenticadora del
// usuario genera a partir del secreto -- mismo código sirve para activar un
// secreto pendiente (primera vez) o para gatear la entrada al modo admin
// (secreto ya activo), ver UserTotpServiceInterface.Verify.
type VerifyRequest struct {
	Code string `json:"code" binding:"required"`
}
