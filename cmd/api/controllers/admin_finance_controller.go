package controllers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/apierror"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// AdminFinanceController cubre Finanzas globales (D8,
// modulo-administrador-sistema): el resumen de cobros de TODA la
// plataforma, agrupado por entrenador con sus equipos anidados.
type AdminFinanceController interface {
	GetGlobalSummary(c *gin.Context)
}

type adminFinanceController struct {
	adminFinanceService services.AdminFinanceServiceInterface
}

func NewAdminFinanceController(adminFinanceService services.AdminFinanceServiceInterface) AdminFinanceController {
	return &adminFinanceController{adminFinanceService: adminFinanceService}
}

// GetGlobalSummary godoc
// @Summary      Resumen financiero de toda la plataforma
// @Description  Misma ventana de meses que el resumen de cobros del entrenador, pero sin scope de un solo vendedor -- agrupado por entrenador con sus equipos anidados. Admin-only.
// @Tags         admin
// @Produce      json
// @Param        months  query  int     false  "Cantidad de meses de la ventana (2-12, default 6)"
// @Param        until   query  string  false  "Último mes de la ventana, YYYY-MM (default: mes actual)"
// @Success      200  {object}  adminfinance.GlobalReceivedSummaryResponse
// @Failure      400  {object}  apierror.APIError
// @Failure      403  {object}  apierror.APIError
// @Failure      500  {object}  apierror.APIError
// @Router       /api/v1/admin/finance/summary [get]
func (afc *adminFinanceController) GetGlobalSummary(c *gin.Context) {
	actorID, _ := utils.GetAuthUserID(c)

	months, ok := parseIntQuery(c, "months", services.PaymentSummaryDefaultMonths)
	if !ok {
		return
	}

	resp, err := afc.adminFinanceService.GetGlobalSummary(c, actorID, months, c.Query("until"))
	if err != nil {
		statusCode, code := adminFinanceErrorStatus(err)
		c.JSON(statusCode, apierror.APIError{StatusCode: statusCode, Code: code, Message: err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

func adminFinanceErrorStatus(err error) (int, string) {
	if errors.Is(err, services.ErrInvalidPaymentHistoryQuery) {
		return http.StatusBadRequest, "Bad request"
	}
	if err.Error() == "no sos administrador de la plataforma" {
		return http.StatusForbidden, constants.ErrorCodeNotAppOwner
	}
	return http.StatusInternalServerError, "Internal Server Error"
}
