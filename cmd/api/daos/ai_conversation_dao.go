package daos

import (
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
)

// AiConversationDaoInterface accede al historial de conversaciones con el asistente.
type AiConversationDaoInterface interface {
	Create(ctx *gin.Context, conv *dbs.AiConversation) error
	FindBySessionID(ctx *gin.Context, sessionID string) (*dbs.AiConversation, error)
	ListByUser(ctx *gin.Context, userID int64, limit int) ([]dbs.AiConversation, error)
	// RecordTurn suma un turno, pone el título si todavía no tiene y marca la
	// conversación como cerrada si el servidor de IA la cerró.
	RecordTurn(ctx *gin.Context, sessionID, title string, closed bool) error
}

type aiConversationDao struct {
	DB *gorm.DB
}

func NewAiConversationDao(database *gorm.DB) AiConversationDaoInterface {
	return &aiConversationDao{DB: database}
}

func (d *aiConversationDao) Create(ctx *gin.Context, conv *dbs.AiConversation) error {
	if err := d.DB.Create(conv).Error; err != nil {
		return fmt.Errorf("error creating ai conversation: %w", err)
	}
	return nil
}

func (d *aiConversationDao) FindBySessionID(ctx *gin.Context, sessionID string) (*dbs.AiConversation, error) {
	var conv dbs.AiConversation
	err := d.DB.Where("session_id = ?", sessionID).First(&conv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error finding ai conversation: %w", err)
	}
	return &conv, nil
}

func (d *aiConversationDao) ListByUser(ctx *gin.Context, userID int64, limit int) ([]dbs.AiConversation, error) {
	var convs []dbs.AiConversation
	err := d.DB.Where("user_id = ? AND message_count > 0", userID).
		Order("updated_at DESC").Limit(limit).Find(&convs).Error
	if err != nil {
		return nil, fmt.Errorf("error listing ai conversations: %w", err)
	}
	return convs, nil
}

func (d *aiConversationDao) RecordTurn(ctx *gin.Context, sessionID, title string, closed bool) error {
	updates := map[string]any{
		"message_count": gorm.Expr("message_count + 1"),
		"title":         gorm.Expr("CASE WHEN title = '' THEN ? ELSE title END", title),
		"updated_at":    time.Now(),
	}
	if closed {
		updates["status"] = "closed"
	}
	err := d.DB.Model(&dbs.AiConversation{}).Where("session_id = ?", sessionID).Updates(updates).Error
	if err != nil {
		return fmt.Errorf("error recording ai turn: %w", err)
	}
	return nil
}
