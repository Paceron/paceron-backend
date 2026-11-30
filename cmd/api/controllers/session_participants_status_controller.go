package controllers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/apierror"
	"simple-arq-golang/cmd/api/domains/runnersession"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// SessionParticipantsStatusController define el handler HTTP del estado batch
// de participantes de una sesión en vivo.
type SessionParticipantsStatusController interface {
	GetParticipantsStatus(c *gin.Context)
}

type sessionParticipantsStatusController struct {
	participantsStatusService services.SessionParticipantsStatusServiceInterface
}

// NewSessionParticipantsStatusController crea una nueva instancia de
// SessionParticipantsStatusController.
func NewSessionParticipantsStatusController(participantsStatusService services.SessionParticipantsStatusServiceInterface) SessionParticipantsStatusController {
	return &sessionParticipantsStatusController{participantsStatusService: participantsStatusService}
}

// respondParticipantsStatusError mapea los errores de negocio del servicio a
// status HTTP. Los errores sin sentinel son crudos del DAO/driver: mensaje
// genérico para no filtrar detalles de SQL.
func respondParticipantsStatusError(c *gin.Context, err error) {
	statusCode := http.StatusInternalServerError
	code := "Internal Server Error"
	message := "error interno"
	switch {
	case errors.Is(err, services.ErrParticipantsForbidden):
		statusCode = http.StatusForbidden
		code = "Forbidden"
		message = err.Error()
	case errors.Is(err, services.ErrParticipantsNotFound):
		statusCode = http.StatusNotFound
		code = "Not Found"
		message = err.Error()
	}
	c.JSON(statusCode, apierror.APIError{
		StatusCode: statusCode,
		Code:       code,
		Message:    message,
	})
}

// GetParticipantsStatus godoc
// @Summary      Estado batch de participantes de una sesión
// @Description  Devuelve, para owner o entrenador del equipo, el estado de runner_session de cada miembro activo del grupo de la sesión y el feedback mínimo de la sesión. Reemplaza el fan-out de GET /session-instances/{id}/runner por atleta con un número constante de lecturas.
// @Tags         session-participants-status
// @Produce      json
// @Param        id  path  int  true  "ID de la sesión instanciada"
// @Success      200  {object}  runnersession.ParticipantsStatusResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      401  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      404  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/session-instances/{id}/participants-status [get]
func (sc *sessionParticipantsStatusController) GetParticipantsStatus(c *gin.Context) {
	authUserID, ok := utils.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, apierror.APIError{
			StatusCode: http.StatusUnauthorized,
			Code:       "unauthorized",
			Message:    "no se pudo resolver el usuario autenticado",
		})
		return
	}

	sessionInstanceID, err := parsePositivePathParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{
			StatusCode: http.StatusBadRequest,
			Code:       "Bad request",
			Message:    err.Error(),
		})
		return
	}

	data, err := sc.participantsStatusService.GetParticipantsStatus(c, authUserID, sessionInstanceID)
	if err != nil {
		respondParticipantsStatusError(c, err)
		return
	}

	c.JSON(http.StatusOK, runnersession.ParticipantsStatusResponse{Data: *data})
}
