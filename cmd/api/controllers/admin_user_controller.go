package controllers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/apierror"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/user"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// AdminUserController cubre la sección 5 de tasks.md
// (modulo-administrador-sistema): listado administrativo de usuarios y
// moderación de cuentas de terceros -- paralelo al self-only de
// UserController, no lo reemplaza (ver D3 del change de OpenSpec).
type AdminUserController interface {
	List(c *gin.Context)
	ChangeStatus(c *gin.Context)
}

type adminUserController struct {
	adminUserService services.AdminUserServiceInterface
}

func NewAdminUserController(adminUserService services.AdminUserServiceInterface) AdminUserController {
	return &adminUserController{adminUserService: adminUserService}
}

// List godoc
// @Summary      Listado administrativo de usuarios
// @Description  Paginado, con filtros por estado, rol y texto libre. Admin-only.
// @Tags         admin
// @Produce      json
// @Param        page    query  int     false  "Página (1-based, default 1)"
// @Param        status  query  string  false  "Filtrar por estado de cuenta"
// @Param        role    query  string  false  "Filtrar por rol asignado"
// @Param        q       query  string  false  "Texto libre sobre nombre/apellido/email"
// @Success      200  {object}  adminuser.ListResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/admin/users [get]
func (auc *adminUserController) List(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	page, ok := parseIntQuery(c, "page", 1)
	if !ok {
		return
	}

	filter := daos.AdminUserFilter{
		Status:   c.Query("status"),
		RoleName: c.Query("role"),
		Query:    c.Query("q"),
	}

	resp, err := auc.adminUserService.ListUsers(c, actorID, filter, page)
	if err != nil {
		statusCode, code := adminUserErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ChangeStatus godoc
// @Summary      Cambiar el estado de cuenta de cualquier usuario
// @Description  Admin-only, paralelo al endpoint self-only (PATCH /users/:id/status), que sigue sin cambios.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        id    path  int                        true  "ID del usuario destino"
// @Param        body  body  user.StatusChangeRequest    true  "Nuevo estado"
// @Success      200  {object}  user.UserUpdateResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      404  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/admin/users/{id}/status [patch]
func (auc *adminUserController) ChangeStatus(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	targetUserID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{
			StatusCode: http.StatusBadRequest,
			Code:       "Bad request",
			Message:    "ID de usuario inválido",
		})
		return
	}

	var req user.StatusChangeRequest
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{
			StatusCode: http.StatusBadRequest,
			Code:       "Bad request",
			Message:    "Cuerpo de solicitud inválido. status es requerido",
		})
		return
	}

	resp, err := auc.adminUserService.ChangeStatus(c, actorID, targetUserID, req.Status)
	if err != nil {
		statusCode, code := adminUserErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// adminUserErrorStatus centraliza el mapeo de errores de dominio a status
// code para List/ChangeStatus.
func adminUserErrorStatus(errMsg string) (int, string) {
	switch {
	case errMsg == "no sos administrador de la plataforma":
		return http.StatusForbidden, constants.ErrorCodeNotAppOwner
	case errMsg == "usuario no encontrado":
		return http.StatusNotFound, "Not Found"
	case strings.HasPrefix(errMsg, "estado inválido"):
		return http.StatusBadRequest, "Bad request"
	case strings.Contains(errMsg, "page debe ser"):
		return http.StatusBadRequest, "Bad request"
	default:
		return http.StatusInternalServerError, "Internal Server Error"
	}
}
