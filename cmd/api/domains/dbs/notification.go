package dbs

import "time"

// Notification es un aviso guardado para el centro de notificaciones. El push es
// best-effort y se pierde si el teléfono está apagado; esto queda.
type Notification struct {
	ID     int64 `gorm:"column:id;primaryKey"`
	UserID int64 `gorm:"column:user_id;not null;index:idx_notifications_user_created,priority:1"`
	// Role es el rol al que le habla ("corredor", "entrenador"), vacío si a ambos.
	Role  string `gorm:"column:role;not null;default:''"`
	Type  string `gorm:"column:type;not null"`
	Title string `gorm:"column:title;not null"`
	Body  string `gorm:"column:body;not null;default:''"`
	// Route es la pantalla de la app a la que lleva.
	Route string `gorm:"column:route;not null;default:''"`
	// SourceKey junta los avisos de una misma cosa ("group:39"): si el anterior
	// sigue sin leer se actualiza ese, en vez de apilar veinte iguales.
	SourceKey string     `gorm:"column:source_key;not null;default:''"`
	CreatedAt time.Time  `gorm:"column:created_at;not null;index:idx_notifications_user_created,priority:2,sort:desc"`
	ReadAt    *time.Time `gorm:"column:read_at"`
}

func (Notification) TableName() string { return "notifications" }
