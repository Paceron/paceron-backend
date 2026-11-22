package controllers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/calendar"
	_ "simple-arq-golang/cmd/api/domains/instance"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

type CalendarController interface {
	GetRange(c *gin.Context)
	PostAssignment(c *gin.Context)
	PutAssignment(c *gin.Context)
	DeleteAssignment(c *gin.Context)
	ClearDay(c *gin.Context)
	Stamp(c *gin.Context)
	Bulk(c *gin.Context)
	BulkClear(c *gin.Context)
	Shift(c *gin.Context)
	NextSession(c *gin.Context)
	NextPresencialSession(c *gin.Context)
	MemberCalendar(c *gin.Context)
	AdministeredCalendar(c *gin.Context)
	CalendarSummary(c *gin.Context)
	SessionInstanceDetail(c *gin.Context)
}

type calendarController struct {
	calendarService services.CalendarServiceInterface
}

func NewCalendarController(calendarService services.CalendarServiceInterface) CalendarController {
	return &calendarController{calendarService: calendarService}
}

func mapCalendarError(err error) (int, string) {
	switch {
	case errors.Is(err, services.ErrCalendarGroupNotFound):
		return http.StatusNotFound, "grupo no encontrado"
	case errors.Is(err, services.ErrCalendarInstanceNotFound):
		return http.StatusNotFound, "sesión instancia no encontrada"
	case errors.Is(err, services.ErrCalendarPlanNotFound):
		return http.StatusNotFound, "plan no encontrado"
	case errors.Is(err, services.ErrCalendarAssignmentNotFound):
		return http.StatusNotFound, "asignación no encontrada"
	case errors.Is(err, services.ErrCalendarForbidden):
		return http.StatusForbidden, "no autorizado"
	case errors.Is(err, services.ErrCalendarPlanForbidden):
		return http.StatusForbidden, "el plan no pertenece al entrenador dueño del grupo"
	case errors.Is(err, services.ErrCalendarInvalidKind):
		return http.StatusUnprocessableEntity, "kind inválido"
	case errors.Is(err, services.ErrCalendarFieldMismatch):
		return http.StatusUnprocessableEntity, "combinación de campos inválida"
	case errors.Is(err, services.ErrCalendarSessionNotFound):
		return http.StatusUnprocessableEntity, "sesión referenciada no encontrada"
	case errors.Is(err, services.ErrSessionExerciseNotFound):
		return http.StatusUnprocessableEntity, "ejercicio referenciado no encontrado"
	case errors.Is(err, services.ErrCalendarInvalidCancelTransition):
		return http.StatusUnprocessableEntity, "solo se puede cancelar un día en training"
	case errors.Is(err, services.ErrCalendarInvalidTimeFormat):
		return http.StatusUnprocessableEntity, "presencial_time_from/presencial_time_to deben tener formato HH:MM"
	case errors.Is(err, services.ErrCalendarInvalidTimeRange):
		return http.StatusUnprocessableEntity, "presencial_time_to debe ser posterior a presencial_time_from"
	case errors.Is(err, services.ErrCalendarDayClosed):
		return http.StatusUnprocessableEntity, err.Error()
	case errors.Is(err, services.ErrCalendarTrainingWithoutInstance):
		return http.StatusUnprocessableEntity, err.Error()
	case errors.Is(err, services.ErrCalendarInvalidDate):
		return http.StatusUnprocessableEntity, err.Error()
	case errors.Is(err, services.ErrCalendarStampConflict):
		return http.StatusConflict, err.Error()
	case errors.Is(err, services.ErrCalendarShiftCollision):
		return http.StatusConflict, "el corrimiento haría chocar dos fechas"
	case errors.Is(err, services.ErrCalendarPresencialCollision):
		return http.StatusConflict, "colisión presencial con otro equipo"
	default:
		return http.StatusInternalServerError, "error interno"
	}
}

// presencialCollisionResponse es el body JSON del 409 por colisión presencial
// (D4): mensaje fijo + lista de conflictos, no un string plano como el resto
// de los errores de calendario.
type presencialCollisionResponse struct {
	Message   string                        `json:"message"`
	Conflicts []calendar.PresencialConflict `json:"conflicts"`
}

func respondCalendarError(c *gin.Context, err error) {
	if errors.Is(err, services.ErrCalendarPresencialCollision) {
		conflicts := services.PresencialCollisionConflicts(err)
		if conflicts == nil {
			conflicts = []calendar.PresencialConflict{}
		}
		c.JSON(http.StatusConflict, presencialCollisionResponse{
			Message:   "colisión presencial con otro equipo",
			Conflicts: conflicts,
		})
		return
	}
	status, message := mapCalendarError(err)
	respondCatalogError(c, status, message)
}

// GetRange godoc
// @Summary      Calendario de un grupo en un rango de fechas
// @Tags         calendar
// @Produce      json
// @Param        id    path   int     true   "Group ID"
// @Param        from  query  string  true   "Fecha desde (YYYY-MM-DD)"
// @Param        to    query  string  true   "Fecha hasta (YYYY-MM-DD)"
// @Success      200  {array}  calendar.CalendarDayResponse
// @Failure      400
// @Failure      403
// @Router       /api/v1/groups/{id}/calendar [get]
func (cc *calendarController) GetRange(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	fromStr, toStr := c.Query("from"), c.Query("to")
	if fromStr == "" || toStr == "" {
		respondCatalogError(c, http.StatusBadRequest, "from y to son obligatorios")
		return
	}
	from, err := time.Parse("2006-01-02", fromStr)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "from debe tener formato YYYY-MM-DD")
		return
	}
	to, err := time.Parse("2006-01-02", toStr)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "to debe tener formato YYYY-MM-DD")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	resp, err := cc.calendarService.GetRange(c, groupID, callerID, from, to)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// PostAssignment godoc
// @Summary      Crear una asignación en el calendario del grupo
// @Tags         calendar
// @Accept       json
// @Produce      json
// @Param        id    path   int                          true   "Group ID"
// @Param        body  body   calendar.CalendarDayRequest  true   "Datos de la asignación. date es obligatorio. En kind=training, session_id es opcional: si se omite y el día ya tiene instancia, se conserva sin reinstanciar"
// @Success      201  {object}  calendar.CalendarDayResponse  "Incluye same_team_warnings (opcional) si queda presencial y se superpone con grupos del mismo equipo"
// @Failure      400
// @Failure      403
// @Failure      409  {object}  controllers.presencialCollisionResponse  "Colisión presencial con un grupo de otro equipo (sin forma de forzar)"
// @Failure      422  {string}  string  "Día cerrado, o kind=training sin session_id y sin instancia previa que conservar"
// @Router       /api/v1/groups/{id}/calendar [post]
func (cc *calendarController) PostAssignment(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	var req calendar.CalendarDayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCatalogError(c, http.StatusBadRequest, "payload inválido")
		return
	}
	// date es obligatorio en el POST de creación (§8.2): es un campo de la
	// asignación, no la clave del recurso, pero sin él no hay dónde crearla.
	if req.Date == nil || *req.Date == "" {
		respondCatalogError(c, http.StatusBadRequest, "date es obligatorio")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	resp, err := cc.calendarService.CreateAssignment(c, groupID, callerID, req)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// PutAssignment godoc
// @Summary      Editar una asignación del calendario por id
// @Tags         calendar
// @Accept       json
// @Produce      json
// @Param        id            path   int                          true   "Group ID (solo para consistencia de la URL anidada; no se valida contra el group_id real de la asignación, ver UpdateAssignment)"
// @Param        assignmentId  path   int                          true   "Assignment ID"
// @Param        body          body   calendar.CalendarDayRequest  true   "Datos de la asignación. date se ignora: el PUT no mueve una asignación de fecha, para eso se borra y se crea de nuevo"
// @Success      200  {object}  calendar.CalendarDayResponse  "Incluye same_team_warnings (opcional) si queda presencial y se superpone con grupos del mismo equipo"
// @Failure      400
// @Failure      403
// @Failure      404
// @Failure      409  {object}  controllers.presencialCollisionResponse  "Colisión presencial con un grupo de otro equipo (sin forma de forzar)"
// @Failure      422  {string}  string  "Día cerrado, o kind=training sin session_id y sin instancia previa que conservar"
// @Router       /api/v1/groups/{id}/calendar/assignments/{assignmentId} [put]
func (cc *calendarController) PutAssignment(c *gin.Context) {
	// Nota: el segmento :id (group id) de esta ruta se acepta solo por
	// consistencia de anidamiento en la URL — no se lee ni se valida acá.
	// UpdateAssignment ya re-deriva el group_id real a partir de la fila de
	// la asignación encontrada por assignmentId y chequea ownership contra
	// ESE valor, que es más seguro que confiar en lo que venga en la URL.
	// Esto es deliberado, no un hueco: no agregar una validación cruzada
	// contra c.Param("id") sin releer el finding correspondiente.
	assignmentID, err := strconv.ParseInt(c.Param("assignmentId"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "assignmentId debe ser un número válido")
		return
	}
	var req calendar.CalendarDayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCatalogError(c, http.StatusBadRequest, "payload inválido")
		return
	}
	// El PUT no mueve una asignación de fecha (§8.2): un date en el body se
	// ignora explícitamente en vez de leerse. UpdateAssignment no lee
	// req.Date, pero se limpia acá también para que el contrato sea el mismo
	// sin importar qué haga el servicio.
	req.Date = nil
	callerID, _ := utils.GetAuthUserID(c)
	resp, err := cc.calendarService.UpdateAssignment(c, assignmentID, callerID, req)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// DeleteAssignment godoc
// @Summary      Eliminar una asignación del calendario por id
// @Tags         calendar
// @Param        id            path  int  true  "Group ID (solo para consistencia de la URL anidada; no se valida contra el group_id real de la asignación, ver DeleteAssignment)"
// @Param        assignmentId  path  int  true  "Assignment ID"
// @Success      204
// @Failure      400
// @Failure      403
// @Failure      404
// @Router       /api/v1/groups/{id}/calendar/assignments/{assignmentId} [delete]
func (cc *calendarController) DeleteAssignment(c *gin.Context) {
	// Nota: el segmento :id (group id) de esta ruta se acepta solo por
	// consistencia de anidamiento en la URL — no se lee ni se valida acá.
	// El servicio re-deriva el group_id real a partir de la fila encontrada
	// por assignmentID y chequea ownership contra ESE valor, que es más
	// seguro que confiar en lo que venga en la URL. Deliberado, no un hueco
	// — no agregar validación cruzada contra c.Param("id") sin releer el
	// finding correspondiente.
	assignmentID, err := strconv.ParseInt(c.Param("assignmentId"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "assignmentId debe ser un número válido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	if err := cc.calendarService.DeleteAssignment(c, assignmentID, callerID); err != nil {
		respondCalendarError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ClearDay godoc
// @Summary      Vaciar un día del calendario (borra todas sus asignaciones)
// @Tags         calendar
// @Param        id    path  int     true  "Group ID"
// @Param        date  path  string  true  "Fecha (YYYY-MM-DD)"
// @Success      204
// @Failure      400
// @Failure      403
// @Failure      422
// @Router       /api/v1/groups/{id}/calendar/{date} [delete]
func (cc *calendarController) ClearDay(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	date, err := time.Parse("2006-01-02", c.Param("date"))
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "date debe tener formato YYYY-MM-DD")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	if err := cc.calendarService.ClearDay(c, groupID, callerID, date); err != nil {
		respondCalendarError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Stamp godoc
// @Summary      Copiar plan al calendario del grupo
// @Tags         calendar
// @Accept       json
// @Produce      json
// @Param        id    path  int                    true  "Group ID"
// @Param        body  body  calendar.StampRequest  true  "Datos del stamp. exclude_dates (opcional): fechas YYYY-MM-DD del rango que se saltan por completo — no cuentan para el 409 de conflictos ni para el 422 de día cerrado, y no aparecen en la respuesta"
// @Success      201  {object}  calendar.CalendarMutationResponse  "Días estampados (days) + same_team_warnings opcional por superposición same-team"
// @Failure      400
// @Failure      403
// @Failure      404
// @Failure      409  {object}  controllers.presencialCollisionResponse  "Fechas ocupadas sin force, o colisión presencial con otro equipo (force no la bypassa)"
// @Failure      422  {string}  string "Día cerrado, o exclude_dates con formato inválido"
// @Router       /api/v1/groups/{id}/calendar/stamp [post]
func (cc *calendarController) Stamp(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	var req calendar.StampRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCatalogError(c, http.StatusBadRequest, "payload inválido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	resp, err := cc.calendarService.Stamp(c, groupID, callerID, req)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// Bulk godoc
// @Summary      Operación masiva de días en el calendario
// @Tags         calendar
// @Accept       json
// @Produce      json
// @Param        id    path  int                   true  "Group ID"
// @Param        body  body  calendar.BulkRequest  true  "Datos de la operación. En kind=training, session_id es opcional: cada fecha con instancia previa la conserva; si alguna fecha no tiene instancia que conservar se rechaza el lote completo"
// @Success      200  {object}  calendar.CalendarMutationResponse  "Días aplicados (days) + same_team_warnings opcional por superposición same-team"
// @Failure      400
// @Failure      403
// @Failure      409  {object}  controllers.presencialCollisionResponse  "Colisión presencial con otro equipo en alguna fecha: se rechaza el lote completo (all-or-nothing)"
// @Failure      422
// @Router       /api/v1/groups/{id}/calendar/bulk [post]
func (cc *calendarController) Bulk(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	var req calendar.BulkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCatalogError(c, http.StatusBadRequest, "payload inválido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	resp, err := cc.calendarService.Bulk(c, groupID, callerID, req)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// BulkClear godoc
// @Summary      Limpiar múltiples días del calendario
// @Tags         calendar
// @Accept       json
// @Produce      json
// @Param        id    path  int                       true  "Group ID"
// @Param        body  body  calendar.BulkClearRequest  true  "Datos de limpiar"
// @Success      204
// @Failure      400
// @Failure      403
// @Failure      422
// @Router       /api/v1/groups/{id}/calendar/bulk-clear [post]
func (cc *calendarController) BulkClear(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	var req calendar.BulkClearRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCatalogError(c, http.StatusBadRequest, "payload inválido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	if err := cc.calendarService.BulkClear(c, groupID, callerID, req); err != nil {
		respondCalendarError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Shift godoc
// @Summary      Desplazar días del calendario
// @Tags         calendar
// @Accept       json
// @Produce      json
// @Param        id    path  int                   true  "Group ID"
// @Param        body  body  calendar.ShiftRequest  true  "Datos del desplazamiento"
// @Success      200  {object}  calendar.CalendarMutationResponse  "Días corridos (days) + same_team_warnings opcional por superposición same-team en las fechas nuevas"
// @Failure      400
// @Failure      403
// @Failure      409  {object}  controllers.presencialCollisionResponse  "Fecha destino ocupada, o colisión presencial con otro equipo en las fechas nuevas (rollback completo)"
// @Failure      422
// @Router       /api/v1/groups/{id}/calendar/shift [post]
func (cc *calendarController) Shift(c *gin.Context) {
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	var req calendar.ShiftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCatalogError(c, http.StatusBadRequest, "payload inválido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	resp, err := cc.calendarService.Shift(c, groupID, callerID, req)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// NextSession godoc
// @Summary      Banners de próxima sesión del usuario
// @Description  BREAKING (in-place): el shape anterior (una sola sesión con
// @Description  `session_instance` embebida, `204` si no había) fue reemplazado.
// @Description  Ahora siempre responde `200` con `{next_cancelled, next_training}`,
// @Description  cada uno la más próxima de su kind entre todos los grupos del
// @Description  usuario (independientes, nullable). Conforme a
// @Description  openspec/changes/colisiones-presenciales-y-calendario-agregado (D6).
// @Tags         calendar
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      200  {object}  calendar.NextSessionResponse
// @Failure      400
// @Failure      403
// @Router       /api/v1/users/{id}/next-session [get]
func (cc *calendarController) NextSession(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	if userID != callerID {
		respondCatalogError(c, http.StatusForbidden, "no podés consultar los datos de otro usuario")
		return
	}
	resp, err := cc.calendarService.NextSession(c, userID)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// NextPresencialSession godoc
// @Summary      Banner de próxima sesión presencial del entrenador
// @Description  La próxima sesión training+presencial entre todos los grupos
// @Description  que administra el usuario (owner de sus equipos), la primera
// @Description  cronológicamente sin importar el equipo, con el filtro "hoy
// @Description  cuenta" (hoy presencial ya arrancado no cuenta). Responde `204`
// @Description  si no hay ninguna. Conforme a
// @Description  openspec/changes/colisiones-presenciales-y-calendario-agregado (D7).
// @Tags         calendar
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      200  {object}  calendar.NextPresencialSessionResponse
// @Success      204  "Sin próxima sesión presencial"
// @Failure      400
// @Failure      403
// @Router       /api/v1/users/{id}/next-presencial-session [get]
func (cc *calendarController) NextPresencialSession(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	if userID != callerID {
		respondCatalogError(c, http.StatusForbidden, "no podés consultar los datos de otro usuario")
		return
	}
	resp, err := cc.calendarService.NextPresencialSession(c, userID)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	if resp == nil {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// MemberCalendar godoc
// @Summary      Calendario agregado del corredor
// @Description  Los días de calendario de TODOS los grupos con membresía
// @Description  activa del usuario en el rango, ordenados por fecha, con
// @Description  group_id/group_name/team_id/team_name resueltos server-side.
// @Description  Conforme a openspec/changes/colisiones-presenciales-y-calendario-agregado (D8).
// @Tags         calendar
// @Produce      json
// @Param        id    path   int     true   "User ID"
// @Param        from  query  string  true   "Fecha desde (YYYY-MM-DD)"
// @Param        to    query  string  true   "Fecha hasta (YYYY-MM-DD)"
// @Success      200  {array}  calendar.AggregateCalendarDayResponse
// @Failure      400
// @Failure      403
// @Router       /api/v1/users/{id}/member-calendar [get]
func (cc *calendarController) MemberCalendar(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	if userID != callerID {
		respondCatalogError(c, http.StatusForbidden, "no podés consultar los datos de otro usuario")
		return
	}
	fromStr, toStr := c.Query("from"), c.Query("to")
	if fromStr == "" || toStr == "" {
		respondCatalogError(c, http.StatusBadRequest, "from y to son obligatorios")
		return
	}
	from, err := time.Parse("2006-01-02", fromStr)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "from debe tener formato YYYY-MM-DD")
		return
	}
	to, err := time.Parse("2006-01-02", toStr)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "to debe tener formato YYYY-MM-DD")
		return
	}
	if from.After(to) {
		respondCatalogError(c, http.StatusBadRequest, "from debe ser anterior o igual a to")
		return
	}
	resp, err := cc.calendarService.MemberCalendar(c, userID, from, to)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// AdministeredCalendar godoc
// @Summary      Calendario agregado del entrenador
// @Description  Los días de calendario de TODOS los grupos administrados por
// @Description  el usuario (owner de los equipos) en el rango, ordenados por
// @Description  fecha, con group_id/group_name/team_id/team_name resueltos
// @Description  server-side. Cada día presencial que superpone con otro día
// @Description  presencial de otro grupo administrado trae presencial_collision
// @Description  {type: "same_team"|"cross_team", conflicts: [...]} (cross_team
// @Description  gana si hay de ambos; conflicts lista todos los colisionantes;
// @Description  ausente si no colisiona). Incluye colisiones viejas guardadas
// @Description  antes del guard. Conforme a
// @Description  openspec/changes/colisiones-presenciales-y-calendario-agregado (D8).
// @Tags         calendar
// @Produce      json
// @Param        id    path   int     true   "User ID"
// @Param        from  query  string  true   "Fecha desde (YYYY-MM-DD)"
// @Param        to    query  string  true   "Fecha hasta (YYYY-MM-DD)"
// @Success      200  {array}  calendar.AggregateCalendarDayResponse
// @Failure      400
// @Failure      403
// @Router       /api/v1/users/{id}/administered-calendar [get]
func (cc *calendarController) AdministeredCalendar(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	if userID != callerID {
		respondCatalogError(c, http.StatusForbidden, "no podés consultar los datos de otro usuario")
		return
	}
	fromStr, toStr := c.Query("from"), c.Query("to")
	if fromStr == "" || toStr == "" {
		respondCatalogError(c, http.StatusBadRequest, "from y to son obligatorios")
		return
	}
	from, err := time.Parse("2006-01-02", fromStr)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "from debe tener formato YYYY-MM-DD")
		return
	}
	to, err := time.Parse("2006-01-02", toStr)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "to debe tener formato YYYY-MM-DD")
		return
	}
	if from.After(to) {
		respondCatalogError(c, http.StatusBadRequest, "from debe ser anterior o igual a to")
		return
	}
	resp, err := cc.calendarService.AdministeredCalendar(c, userID, from, to)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// CalendarSummary godoc
// @Summary      Resumen de calendario del usuario
// @Tags         calendar
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      200  {array}  calendar.CalendarSummaryItem
// @Failure      400
// @Failure      403
// @Router       /api/v1/users/{id}/calendar-summary [get]
func (cc *calendarController) CalendarSummary(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	callerID, _ := utils.GetAuthUserID(c)
	if userID != callerID {
		respondCatalogError(c, http.StatusForbidden, "no podés consultar los datos de otro usuario")
		return
	}
	resp, err := cc.calendarService.CalendarSummary(c, userID)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// SessionInstanceDetail godoc
// @Summary      Detalle completo de una sesión instancia
// @Description  Devuelve la instancia completa (nombre, descripción, ejercicios con series) a partir de solo su id. Acceso si hay un día de calendario del grupo/equipo del caller con esta instancia, o un feedback activo del caller (atleta/reportante/owner) sobre ella. Si la instancia es el día training+presencial de calendario, suma el estado presencial (Gap 26): presencial_open (bool real, false si cerrada o sin abrir), opened_at y closed_at (RFC3339 o null); en instancia huérfana o día no presencial los 3 campos no aparecen.
// @Tags         calendar
// @Produce      json
// @Param        id   path  int  true  "Session Instance ID"
// @Success      200  {object}  instance.SessionInstanceResponse
// @Failure      401
// @Failure      403  "sin vínculo con la instancia"
// @Failure      404  "instancia no encontrada"
// @Router       /api/v1/session-instances/{id} [get]
func (cc *calendarController) SessionInstanceDetail(c *gin.Context) {
	authUserID, ok := utils.GetAuthUserID(c)
	if !ok {
		respondCatalogError(c, http.StatusUnauthorized, "no se pudo resolver el usuario autenticado")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		respondCatalogError(c, http.StatusBadRequest, "id debe ser un número válido")
		return
	}
	resp, err := cc.calendarService.SessionInstanceDetail(c, id, authUserID)
	if err != nil {
		respondCalendarError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}
