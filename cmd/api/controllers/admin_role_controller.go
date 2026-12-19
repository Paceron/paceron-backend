package controllers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/adminrole"
	"simple-arq-golang/cmd/api/domains/apierror"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

type AdminRoleController interface {
	Grant(c *gin.Context)
	Revoke(c *gin.Context)
}

type adminRoleController struct {
	adminRoleService services.AdminRoleServiceInterface
}

func NewAdminRoleController(adminRoleService services.AdminRoleServiceInterface) AdminRoleController {
	return &adminRoleController{
		adminRoleService: adminRoleService,
	}
}

// Grant godoc
// @Summary      Otorgar el rol admin a un usuario
// @Description  Solo un usuario con rol admin puede otorgarlo, y nunca a sí mismo.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        body  body      adminrole.GrantRequest  true  "Usuario destino"
// @Success      201   {object}  adminrole.GrantResponse
// @Failure      400   {object}  apierror.APIError
// @Failure      403   {object}  apierror.APIError
// @Failure      404   {object}  apierror.APIError
// @Failure      409   {object}  apierror.APIError
// @Failure      500   {object}  apierror.APIError
// @Router       /api/v1/admin/roles/grant [post]
func (arc *adminRoleController) Grant(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	var req adminrole.GrantRequest
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{
			StatusCode: http.StatusBadRequest,
			Code:       "Bad request",
			Message:    "Cuerpo de solicitud inválido",
		})
		return
	}

	if err := arc.adminRoleService.GrantAdminRole(c, actorID, &req); err != nil {
		statusCode, code := adminRoleErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusCreated, adminrole.GrantResponse{Message: "Rol admin otorgado correctamente"})
}

// Revoke godoc
// @Summary      Revocar el rol admin de un usuario
// @Description  Solo un usuario con rol admin puede revocarlo, y nunca a sí mismo.
// @Tags         admin
// @Produce      json
// @Param        target_user_id  path  int  true  "ID del usuario al que se le revoca el rol"
// @Success      200 {object}  adminrole.GrantResponse
// @Failure      400 {object}  apierror.APIError
// @Failure      403 {object}  apierror.APIError
// @Failure      404 {object}  apierror.APIError
// @Failure      500 {object}  apierror.APIError
// @Router       /api/v1/admin/roles/{target_user_id} [delete]
func (arc *adminRoleController) Revoke(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	targetUserID, err := strconv.ParseInt(c.Param("target_user_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{
			StatusCode: http.StatusBadRequest,
			Code:       "Bad request",
			Message:    "target_user_id debe ser un número válido",
		})
		return
	}

	if err := arc.adminRoleService.RevokeAdminRole(c, actorID, targetUserID); err != nil {
		statusCode, code := adminRoleErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusOK, adminrole.GrantResponse{Message: "Rol admin revocado correctamente"})
}

// adminRoleErrorStatus centraliza el mapeo de errores de dominio a status code
// para Grant/Revoke — mismos mensajes posibles en los dos flujos.
func adminRoleErrorStatus(errMsg string) (int, string) {
	switch {
	case errMsg == "no sos administrador de la plataforma":
		return http.StatusForbidden, constants.ErrorCodeNotAppOwner
	case strings.Contains(errMsg, "a vos mismo"):
		return http.StatusBadRequest, "Bad request"
	case errMsg == "usuario no encontrado":
		return http.StatusNotFound, "Not Found"
	case errMsg == "el usuario ya tiene el rol admin":
		return http.StatusConflict, "Conflict"
	case errMsg == "el usuario no tiene el rol admin":
		return http.StatusNotFound, "Not Found"
	case strings.Contains(errMsg, "no existe en este ambiente"):
		return http.StatusInternalServerError, "Internal Server Error"
	default:
		return http.StatusInternalServerError, "Internal Server Error"
	}
}
