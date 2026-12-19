package controllers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/apierror"
	totpdomain "simple-arq-golang/cmd/api/domains/totp"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// UserTotpController expone el segundo factor (TOTP) del modo admin --
// self-only en las 3 operaciones, igual que ChangeStatus/ChangePassword de
// UserController (ver user_controller.go): un usuario solo puede dar de
// alta, verificar o consultar SU PROPIO segundo factor.
type UserTotpController interface {
	Enroll(c *gin.Context)
	Verify(c *gin.Context)
	Status(c *gin.Context)
}

type userTotpController struct {
	totpService services.UserTotpServiceInterface
}

func NewUserTotpController(totpService services.UserTotpServiceInterface) UserTotpController {
	return &userTotpController{totpService: totpService}
}

func parseTotpUserID(c *gin.Context) (int64, bool) {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{
			StatusCode: http.StatusBadRequest,
			Code:       "Bad request",
			Message:    "ID de usuario inválido",
		})
		return 0, false
	}

	if authUserID, _ := utils.GetAuthUserID(c); authUserID != userID {
		c.JSON(http.StatusForbidden, apierror.APIError{
			StatusCode: http.StatusForbidden,
			Code:       "Forbidden",
			Message:    "solo podés gestionar tu propio segundo factor",
		})
		return 0, false
	}
	return userID, true
}

// Enroll godoc
// @Summary      Dar de alta el segundo factor (TOTP)
// @Description  Genera un secreto nuevo y lo deja pendiente hasta la primera verificación exitosa. Self-only.
// @Tags         totp
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      201  {object}  totp.EnrollResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      404  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/users/{id}/totp/enroll [post]
func (uc *userTotpController) Enroll(c *gin.Context) {
	userID, ok := parseTotpUserID(c)
	if !ok {
		return
	}

	resp, err := uc.totpService.Enroll(c, userID)
	if err != nil {
		statusCode, code := totpErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusCreated, resp)
}

// Verify godoc
// @Summary      Verificar un código TOTP
// @Description  Activa el secreto pendiente (primera vez) o valida el código contra el secreto ya activo (gating del modo admin). Self-only.
// @Tags         totp
// @Accept       json
// @Produce      json
// @Param        id    path  int                 true  "User ID"
// @Param        body  body  totp.VerifyRequest  true  "Código de 6 dígitos"
// @Success      200  {object}  totp.VerifyResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      401  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/users/{id}/totp/verify [post]
func (uc *userTotpController) Verify(c *gin.Context) {
	userID, ok := parseTotpUserID(c)
	if !ok {
		return
	}

	var req totpdomain.VerifyRequest
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, apierror.APIError{
			StatusCode: http.StatusBadRequest,
			Code:       "Bad request",
			Message:    "Cuerpo de solicitud inválido. code es requerido",
		})
		return
	}

	resp, err := uc.totpService.Verify(c, userID, req.Code)
	if err != nil {
		statusCode, code := totpErrorStatus(err.Error())
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// Status godoc
// @Summary      Consultar el estado del segundo factor
// @Description  Indica si el usuario ya tiene TOTP activo. Self-only.
// @Tags         totp
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      200  {object}  totp.StatusResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/users/{id}/totp/status [get]
func (uc *userTotpController) Status(c *gin.Context) {
	userID, ok := parseTotpUserID(c)
	if !ok {
		return
	}

	resp, err := uc.totpService.Status(c, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, apierror.APIError{
			StatusCode: http.StatusInternalServerError,
			Code:       "Internal Server Error",
			Message:    err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// totpErrorStatus centraliza el mapeo de errores de dominio a status code
// para Enroll/Verify.
func totpErrorStatus(errMsg string) (int, string) {
	switch errMsg {
	case "usuario no encontrado":
		return http.StatusNotFound, "Not Found"
	case "todavía no configuraste el segundo factor":
		return http.StatusBadRequest, "Bad request"
	case "código inválido":
		return http.StatusUnauthorized, "Unauthorized"
	default:
		return http.StatusInternalServerError, "Internal Server Error"
	}
}
