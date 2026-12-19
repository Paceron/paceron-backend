package dbs

import "time"

// UserTotpSecret guarda el secreto TOTP (RFC 6238) de un usuario para el
// segundo factor del modo admin (D9, modulo-administrador-sistema). El
// secreto viaja siempre cifrado (SecretEncrypted, infrastructure/crypto) --
// nunca en texto plano. Un secreto nuevo nace Active=false (pendiente) y
// recién pasa a true tras la primera verificación exitosa (ver D9: "no
// activar hasta verificar"). Un (re-)enroll sobre un usuario que ya tiene
// fila pisa el secreto -- siempre vuelve a quedar pendiente, incluso si el
// anterior ya estaba activo (re-enrollar es la forma de cambiar de
// dispositivo, y hay que confirmar el nuevo con Verify antes de que cuente).
type UserTotpSecret struct {
	ID              int64      `gorm:"column:id;primaryKey"`
	UserID          int64      `gorm:"column:user_id;uniqueIndex;not null"`
	SecretEncrypted string     `gorm:"column:secret_encrypted;not null"`
	Active          bool       `gorm:"column:active;not null;default:false"`
	ActivatedAt     *time.Time `gorm:"column:activated_at"`
	CreatedAt       time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;autoUpdateTime"`
}

func (UserTotpSecret) TableName() string {
	return "user_totp_secrets"
}
