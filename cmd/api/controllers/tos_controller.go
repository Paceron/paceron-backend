package controllers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/apierror"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/tos"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// TosController cubre el versionado de ToS con reaceptación bloqueante (D6,
// modulo-administrador-sistema). Publish/List/Stats son admin-only (el check
// vive en el service); Current/Accept son para CUALQUIER usuario autenticado.
type TosController interface {
	PublishVersion(c *gin.Context)
	ListVersions(c *gin.Context)
	GetAcceptanceStats(c *gin.Context)
	GetCurrent(c *gin.Context)
	Accept(c *gin.Context)
}

type tosController struct {
	tosService services.TosServiceInterface
}

func NewTosController(tosService services.TosServiceInterface) TosController {
	return &tosController{tosService: tosService}
}

// PublishVersion godoc
// @Summary      Publicar una nueva versión de ToS
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        body  body  tos.PublishVersionRequest  true  "Versión a publicar"
// @Success      200  {object}  tos.VersionWithStats
// @Failure      400  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/admin/tos-versions [post]
func (tc *tosController) PublishVersion(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	var req tos.PublishVersionRequest
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{StatusCode: http.StatusBadRequest, Code: "Bad request", Message: "version_label y content son requeridos"})
		return
	}

	resp, err := tc.tosService.PublishVersion(c, actorID, req)
	if err != nil {
		statusCode, code := tosErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// ListVersions godoc
// @Summary      Listar versiones publicadas de ToS
// @Tags         admin
// @Produce      json
// @Success      200  {object}  tos.ListVersionsResponse
// @Failure      403  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/admin/tos-versions [get]
func (tc *tosController) ListVersions(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	resp, err := tc.tosService.ListVersions(c, actorID)
	if err != nil {
		statusCode, code := tosErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// GetAcceptanceStats godoc
// @Summary      Estadísticas de aceptación de una versión de ToS
// @Tags         admin
// @Produce      json
// @Param        id  path  int  true  "ID de la versión"
// @Success      200  {object}  tos.AcceptanceStatsResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      404  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/admin/tos-versions/{id}/acceptance-stats [get]
func (tc *tosController) GetAcceptanceStats(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	versionID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{StatusCode: http.StatusBadRequest, Code: "Bad request", Message: "ID de versión inválido"})
		return
	}

	resp, err := tc.tosService.GetAcceptanceStats(c, actorID, versionID)
	if err != nil {
		statusCode, code := tosErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// GetCurrent godoc
// @Summary      Versión vigente de ToS y si el usuario la aceptó
// @Description  Para CUALQUIER usuario autenticado, no admin-only.
// @Tags         tos
// @Produce      json
// @Success      200  {object}  tos.CurrentResponse
// @Failure      401  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/tos-versions/current [get]
func (tc *tosController) GetCurrent(c *gin.Context) {
	userID, ok := utils.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, apierror.APIError{StatusCode: http.StatusUnauthorized, Code: "unauthorized", Message: "no se pudo resolver el usuario autenticado"})
		return
	}

	resp, err := tc.tosService.GetCurrent(c, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, apierror.APIError{StatusCode: http.StatusInternalServerError, Code: "Internal Server Error", Message: err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// Accept godoc
// @Summary      Aceptar una versión de ToS
// @Description  Para CUALQUIER usuario autenticado, no admin-only.
// @Tags         tos
// @Produce      json
// @Param        id  path  int  true  "ID de la versión"
// @Success      204
// @Failure      400  {object}  apierror.APIError
// @Failure      401  {object}  apierror.APIError
// @Failure      404  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/tos-versions/{id}/accept [post]
func (tc *tosController) Accept(c *gin.Context) {
	userID, ok := utils.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, apierror.APIError{StatusCode: http.StatusUnauthorized, Code: "unauthorized", Message: "no se pudo resolver el usuario autenticado"})
		return
	}

	versionID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{StatusCode: http.StatusBadRequest, Code: "Bad request", Message: "ID de versión inválido"})
		return
	}

	if err := tc.tosService.Accept(c, userID, versionID); err != nil {
		statusCode, code := tosErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

func tosErrorStatus(message string) (int, string) {
	switch message {
	case "no sos administrador de la plataforma":
		return http.StatusForbidden, constants.ErrorCodeNotAppOwner
	case "versión no encontrada":
		return http.StatusNotFound, "Not found"
	case "version_label y content son obligatorios":
		return http.StatusBadRequest, "Bad request"
	default:
		return http.StatusInternalServerError, "Internal Server Error"
	}
}
