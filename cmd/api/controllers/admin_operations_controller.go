package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/apierror"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// AdminOperationsController cubre la sección 6 de tasks.md
// (modulo-administrador-sistema): usuarios conectados ahora y el resumen
// operativo del panel principal. Admin-only (requireAdminRole en la ruta).
type AdminOperationsController interface {
	ListOnlineUsers(c *gin.Context)
	GetOperationalSummary(c *gin.Context)
}

type adminOperationsController struct {
	adminOperationsService services.AdminOperationsServiceInterface
}

func NewAdminOperationsController(adminOperationsService services.AdminOperationsServiceInterface) AdminOperationsController {
	return &adminOperationsController{adminOperationsService: adminOperationsService}
}

// ListOnlineUsers godoc
// @Summary      Usuarios conectados ahora
// @Description  last_seen_at dentro de la ventana vigente (5 minutos), paginado. Admin-only.
// @Tags         admin
// @Produce      json
// @Param        page  query  int  false  "Página (1-based, default 1)"
// @Success      200  {object}  adminoperations.OnlineUsersResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/admin/online-users [get]
func (aoc *adminOperationsController) ListOnlineUsers(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	page, ok := parseIntQuery(c, "page", 1)
	if !ok {
		return
	}

	resp, err := aoc.adminOperationsService.ListOnlineUsers(c, actorID, page)
	if err != nil {
		statusCode, code := adminOperationsErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// GetOperationalSummary godoc
// @Summary      Resumen operativo del panel principal
// @Description  Usuarios online, altas de hoy/semana, sesiones en vivo activas. Admin-only.
// @Tags         admin
// @Produce      json
// @Success      200  {object}  adminoperations.OperationalSummaryResponse
// @Failure      403  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/admin/operational-summary [get]
func (aoc *adminOperationsController) GetOperationalSummary(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	resp, err := aoc.adminOperationsService.GetOperationalSummary(c, actorID)
	if err != nil {
		statusCode, code := adminOperationsErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

func adminOperationsErrorStatus(errMsg string) (int, string) {
	switch {
	case errMsg == "no sos administrador de la plataforma":
		return http.StatusForbidden, constants.ErrorCodeNotAppOwner
	case errMsg == "page debe ser mayor o igual a 1":
		return http.StatusBadRequest, "Bad request"
	default:
		return http.StatusInternalServerError, "Internal Server Error"
	}
}
