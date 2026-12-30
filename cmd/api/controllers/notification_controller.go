package controllers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/apierror"
	"simple-arq-golang/cmd/api/domains/notification"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// NotificationController expone el centro de notificaciones del usuario
// autenticado. No recibe un id de usuario: nadie puede leer los de otro.
type NotificationController interface {
	List(c *gin.Context)
	Unread(c *gin.Context)
	MarkRead(c *gin.Context)
}

type notificationController struct {
	service services.NotificationServiceInterface
}

func NewNotificationController(service services.NotificationServiceInterface) NotificationController {
	return &notificationController{service: service}
}

func notificationCaller(c *gin.Context) (int64, bool) {
	userID, ok := utils.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, apierror.APIError{StatusCode: http.StatusUnauthorized, Code: "Unauthorized", Message: "no se pudo resolver el usuario autenticado"})
	}
	return userID, ok
}

func respondNotification(c *gin.Context, body any, err error) {
	switch {
	case errors.Is(err, services.ErrNotificationInvalidRole):
		c.JSON(http.StatusBadRequest, apierror.APIError{StatusCode: http.StatusBadRequest, Code: "Bad request", Message: err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, apierror.APIError{StatusCode: http.StatusInternalServerError, Code: "Internal server error", Message: err.Error()})
	default:
		c.JSON(http.StatusOK, body)
	}
}

// List godoc
// @Summary      Notificaciones del usuario
// @Description  Avisos del usuario autenticado, del más nuevo al más viejo, de a 20. Con role devuelve los de ese rol y los que valen para ambos.
// @Tags         notifications
// @Produce      json
// @Param        role  query  string  false  "corredor o entrenador"
// @Param        page  query  int     false  "Página, desde 1"
// @Success      200  {object}  notification.ListResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      401  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/notifications [get]
func (nc *notificationController) List(c *gin.Context) {
	userID, ok := notificationCaller(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	response, err := nc.service.List(c, userID, c.Query("role"), page)
	respondNotification(c, response, err)
}

// Unread godoc
// @Summary      Cantidad de notificaciones sin leer
// @Description  Separadas por rol: quien tiene los dos ve también las que le esperan en el otro.
// @Tags         notifications
// @Produce      json
// @Success      200  {object}  notification.UnreadResponse
// @Failure      401  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/notifications/unread [get]
func (nc *notificationController) Unread(c *gin.Context) {
	userID, ok := notificationCaller(c)
	if !ok {
		return
	}
	response, err := nc.service.Unread(c, userID)
	respondNotification(c, response, err)
}

// MarkRead godoc
// @Summary      Marcar notificaciones como leídas
// @Description  Marca los ids dados. Sin ids, todas las del rol; sin rol, todas.
// @Tags         notifications
// @Accept       json
// @Produce      json
// @Param        body  body  notification.MarkReadRequest  true  "Qué marcar"
// @Success      200  {object}  notification.MarkReadResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      401  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/notifications/read [post]
func (nc *notificationController) MarkRead(c *gin.Context) {
	userID, ok := notificationCaller(c)
	if !ok {
		return
	}
	var req notification.MarkReadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{StatusCode: http.StatusBadRequest, Code: "Bad request", Message: "Cuerpo de solicitud inválido"})
		return
	}
	response, err := nc.service.MarkRead(c, userID, req)
	respondNotification(c, response, err)
}
