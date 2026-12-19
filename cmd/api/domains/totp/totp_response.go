package totp

// EnrollResponse trae lo que el frontend necesita para armar la pantalla de
// alta: la URL otpauth:// estándar (de ahí sale el QR) y el secreto en
// base32 en texto plano para carga manual, por si la app autenticadora del
// usuario no puede escanear. El secreto en texto plano solo existe en esta
// respuesta puntual -- en la base siempre queda cifrado.
type EnrollResponse struct {
	Secret     string `json:"secret"`
	OtpAuthURL string `json:"otpauth_url"`
}

// VerifyResponse confirma que el código era válido. Active siempre es true
// en una respuesta exitosa (si el secreto estaba pendiente, Verify ya lo
// activó antes de responder) -- un código inválido nunca llega a esta
// respuesta, se devuelve como error.
type VerifyResponse struct {
	Active bool `json:"active"`
}

// StatusResponse resuelve si el usuario ya tiene el segundo factor activo --
// lo consulta el frontend antes de decidir si interpone la pantalla de
// verificación al entrar al modo admin, o si todavía tiene que dar de alta.
type StatusResponse struct {
	Active bool `json:"active"`
}
