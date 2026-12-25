package dbs

import "time"

// UserTosAcceptance registra que un usuario aceptó una versión puntual de
// TosVersion (D6, modulo-administrador-sistema, reaceptación bloqueante). Un
// usuario puede tener una fila por cada versión que fue aceptando a lo largo
// del tiempo -- el índice único es sobre (user_id, tos_version_id), no una
// fila por usuario, para no perder el historial de qué versiones aceptó.
type UserTosAcceptance struct {
	ID           int64     `gorm:"column:id;primaryKey"`
	UserID       int64     `gorm:"column:user_id;uniqueIndex:idx_user_tos_acceptances_user_version;not null"`
	TosVersionID int64     `gorm:"column:tos_version_id;uniqueIndex:idx_user_tos_acceptances_user_version;not null"`
	AcceptedAt   time.Time `gorm:"column:accepted_at;not null;autoCreateTime"`
}

func (UserTosAcceptance) TableName() string {
	return "user_tos_acceptances"
}
