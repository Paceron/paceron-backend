package services

import (
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/notification"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

const (
	notificationPageSize = 20
	// notificationMaxAge es cuánto se guardan: más viejo que eso no le sirve a nadie.
	notificationMaxAge = 120 * 24 * time.Hour
)

var ErrNotificationInvalidRole = errors.New("role debe ser corredor o entrenador")

type NotificationServiceInterface interface {
	List(ctx *gin.Context, userID int64, role string, page int) (*notification.ListResponse, error)
	Unread(ctx *gin.Context, userID int64) (*notification.UnreadResponse, error)
	MarkRead(ctx *gin.Context, userID int64, req notification.MarkReadRequest) (*notification.MarkReadResponse, error)
	PurgeOld()
}

type notificationService struct{ dao daos.NotificationDaoInterface }

func NewNotificationService(dao daos.NotificationDaoInterface) NotificationServiceInterface {
	return &notificationService{dao: dao}
}

func validNotificationRole(role string) bool {
	return role == "" || role == string(constants.TeamUserRoleCorredor) || role == string(constants.TeamUserRoleEntrenador)
}

func (s *notificationService) List(ctx *gin.Context, userID int64, role string, page int) (*notification.ListResponse, error) {
	if !validNotificationRole(role) {
		return nil, ErrNotificationInvalidRole
	}
	if page < 1 {
		page = 1
	}
	rows, err := s.dao.List(userID, role, notificationPageSize+1, (page-1)*notificationPageSize)
	if err != nil {
		customlogger.Error(ctx, "error listing notifications", err, customlogger.TagMethod("Notification.List"))
		return nil, fmt.Errorf("error al obtener las notificaciones")
	}
	response := &notification.ListResponse{Items: []notification.Response{}, HasMore: len(rows) > notificationPageSize}
	if response.HasMore {
		rows = rows[:notificationPageSize]
	}
	for _, row := range rows {
		response.Items = append(response.Items, notification.Response{
			ID: row.ID, Type: row.Type, Role: row.Role, Title: row.Title, Body: row.Body, Route: row.Route,
			Read: row.ReadAt != nil, CreatedAt: row.CreatedAt,
		})
	}
	return response, nil
}

func (s *notificationService) Unread(ctx *gin.Context, userID int64) (*notification.UnreadResponse, error) {
	counts, err := s.dao.UnreadByRole(userID)
	if err != nil {
		customlogger.Error(ctx, "error counting notifications", err, customlogger.TagMethod("Notification.Unread"))
		return nil, fmt.Errorf("error al contar las notificaciones")
	}
	both, runner, trainer := counts[""], counts[string(constants.TeamUserRoleCorredor)], counts[string(constants.TeamUserRoleEntrenador)]
	return &notification.UnreadResponse{Runner: runner + both, Trainer: trainer + both, Total: runner + trainer + both}, nil
}

func (s *notificationService) MarkRead(ctx *gin.Context, userID int64, req notification.MarkReadRequest) (*notification.MarkReadResponse, error) {
	if !validNotificationRole(req.Role) {
		return nil, ErrNotificationInvalidRole
	}
	updated, err := s.dao.MarkRead(userID, req.IDs, req.Role, time.Now().UTC())
	if err != nil {
		customlogger.Error(ctx, "error marking notifications as read", err, customlogger.TagMethod("Notification.MarkRead"))
		return nil, fmt.Errorf("error al marcar las notificaciones")
	}
	return &notification.MarkReadResponse{Updated: updated}, nil
}

// PurgeOld borra los avisos viejos. Corre al arrancar; un fallo no es grave.
func (s *notificationService) PurgeOld() {
	if deleted, err := s.dao.DeleteBefore(time.Now().UTC().Add(-notificationMaxAge)); err != nil {
		customlogger.Error(nil, "error purging notifications", err)
	} else if deleted > 0 {
		customlogger.Info(nil, "old notifications purged", customlogger.Tag("count", fmt.Sprintf("%d", deleted)))
	}
}
