package dbs

import "time"

// AiConversation es una conversación de un usuario con el asistente de IA. Los
// mensajes viven en el servidor de IA (session_id es su id de sesión); acá queda
// lo necesario para listar el historial y saber de quién es cada sesión.
// harness es el tipo de conversación: "rag" (ayuda de uso), "sql" (consultas) o
// "exercises" (ejercicios); el front lo pinta de un color distinto.
type AiConversation struct {
	ID           int64     `gorm:"column:id;primaryKey;autoIncrement"`
	UserID       int64     `gorm:"column:user_id;not null;index:idx_ai_conversations_user_updated,priority:1"`
	SessionID    string    `gorm:"column:session_id;type:varchar(64);not null;uniqueIndex"`
	Harness      string    `gorm:"column:harness;type:varchar(20);not null"`
	Title        string    `gorm:"column:title;type:varchar(120);not null;default:''"`
	Status       string    `gorm:"column:status;type:varchar(10);not null;default:open"`
	MessageCount int       `gorm:"column:message_count;not null;default:0"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoUpdateTime;index:idx_ai_conversations_user_updated,priority:2,sort:desc"`
}

func (AiConversation) TableName() string {
	return "ai_conversations"
}
