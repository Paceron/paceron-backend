package services

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dashboard"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
)

// ErrDashboardInvalidQuery envuelve todo 400 de parámetro del dashboard.
var ErrDashboardInvalidQuery = fmt.Errorf("dashboard: parámetro inválido")

// DashboardParamError es el 400 con code estable. El cliente no debe ofrecer
// reintentar sin cambiar la request: por eso viaja el code y no solo el mensaje.
type DashboardParamError struct {
	Code    string
	Message string
}

func (e *DashboardParamError) Error() string { return e.Message }

func (e *DashboardParamError) Unwrap() error { return ErrDashboardInvalidQuery }

func newDashboardParamError(code, format string, args ...interface{}) error {
	return &DashboardParamError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// DashboardAthleteForbidden nombra al corredor fuera de scope en el 403 de
// /comparisons, sin devolver datos de los válidos.
func newDashboardAthleteForbidden(athleteUserID int64) error {
	return &DashboardAthleteOutOfScope{AthleteUserID: athleteUserID}
}

// Límites de las consultas analíticas (design.md D12). Acotan el peor caso de cada
// request individual: no hay rate limiter en el backend, y agregar uno sería
// dependencia o patrón nuevo.
const (
	// dashboardMaxRangeDays es el rango máximo en días.
	dashboardMaxRangeDays = 731
	// dashboardMaxPageSize es el tope de page_size.
	dashboardMaxPageSize = 100
	// dashboardMinTolerance / dashboardMaxTolerance acotan la tolerancia para que
	// nadie la use como atajo de "no compares nada" (design.md D5).
	dashboardMinTolerance = 0.01
	dashboardMaxTolerance = 0.20

	dashboardDefaultPage     = 1
	dashboardDefaultPageSize = 20
	dashboardDefaultSort     = dashboard.SortBestTimeMs
	dashboardDefaultOrder    = dashboard.OrderAsc
	// El default de sort tiene que ser best_time_ms con orden ascendente porque con
	// mean_speed_kph el ascendente pondría PRIMERO al más lento, que es lo
	// contrario de un ranking.
	dashboardDefaultGranularity = "session"
)

// dashboardGranularities son los cuatro anclajes de bucket admitidos.
var dashboardGranularities = map[string]bool{
	dashboardDefaultGranularity: true,
	"week":                      true,
	"month":                     true,
	"quarter":                   true,
}

// dashboardOrders son los dos sentidos admitidos.
var dashboardOrders = map[string]bool{
	dashboard.OrderAsc:  true,
	dashboard.OrderDesc: true,
}

// MetricsQuery son los parámetros crudos de los endpoints de métricas, tal como
// llegan del controller. La validación vive en el service y no en el DAO (el
// precedente del repo es historySortWhitelist en
// workout_feedback_service.go:661): el DAO no tiene que saber qué es una whitelist
// para no poder ejecutar una consulta con un ORDER BY inyectado.
type MetricsQuery struct {
	TeamID     int64
	GroupID    *int64
	ExerciseID *int64
	// ExerciseIDs y Kind llegan del body en los POST; en GET los arma el controller
	// desde los query params.
	ExerciseIDs []int64
	// Kind es un valor único: un string vacío es "sin filtro de tipo", que es lo que
	// viaja cuando el front elige la opción "todos".
	Kind        string
	From        string
	To          string
	Granularity string
	Tolerance   string
	Page        string
	PageSize    string
	Sort        string
	Order       string
	// Rango de datos: metros y minutos enteros, en nil cuando no viene el filtro.
	// El service los valida y los pasa al DAO ya en las unidades de las columnas.
	DistanceFromM  *int64
	DistanceToM    *int64
	TimeFromMin    *int64
	TimeToMin      *int64
	AthleteUserIDs []int64
}

// validatedMetricsQuery es la query ya normalizada: defaults aplicados, whitelist
// validada y fechas parseadas. A partir de acá no queda nada por rechazar.
type validatedMetricsQuery struct {
	// Scope es el scope ya resuelto: se calcula una vez por request y se pasa ya
	// resuelto a los DAOs, de modo que ningún DAO pueda aceptar un group_id crudo.
	Scope       *DashboardScope
	TeamID      int64
	GroupIDs    []int64
	ExerciseIDs []int64
	// LegacyExerciseInstanceIDs son instancias resueltas por nombre normalizado
	// (tarea 4.1b): sin ellas, /exercises/{id}/series perdería en silencio todo el
	// histórico anterior al change de instancia-referencia-catálogo.
	LegacyExerciseInstanceIDs []int64
	// Rango de datos ya en las unidades de las columnas: metros como float y tiempo
	// en ms, porque es contra el tiempo logrado que se compara.
	DistanceFromM  *float64
	DistanceToM    *float64
	TimeFromMs     *int64
	TimeToMs       *int64
	From           time.Time
	To             time.Time
	Granularity    string
	Tolerance      float64
	Page           int
	PageSize       int
	Sort           string
	Order          string
	AthleteUserIDs []int64
}

// DashboardServiceInterface expone los siete endpoints del dashboard.
type DashboardServiceInterface interface {
	Filters(ctx *gin.Context, callerID, teamID int64) (*dashboard.FiltersResponse, error)
	Summary(ctx *gin.Context, callerID int64, query MetricsQuery) (*dashboard.SummaryResponse, error)
	TimeSeries(ctx *gin.Context, callerID int64, query MetricsQuery) (*dashboard.TimeseriesResponse, error)
	Leaderboard(ctx *gin.Context, callerID int64, query MetricsQuery) (*dashboard.LeaderboardResponse, error)
	ExerciseSeries(ctx *gin.Context, callerID int64, catalogExerciseID int64, query MetricsQuery) (*dashboard.SeriesResponse, error)
	Comparisons(ctx *gin.Context, callerID int64, request dashboard.ComparisonsRequest) (*dashboard.ComparisonsResponse, error)
	Periods(ctx *gin.Context, callerID int64, request dashboard.PeriodsRequest) (*dashboard.PeriodsResponse, error)
	SessionComparison(ctx *gin.Context, callerID int64, request dashboard.SessionComparisonRequest) (*dashboard.SessionComparisonResponse, error)
	RunnerKpis(ctx *gin.Context, callerID int64, query RunnerKpisQuery) (*dashboard.RunnerKpisResponse, error)
	// RunnerProgress es el historial propio: volumen semanal, marcas y evolución.
	RunnerProgress(ctx *gin.Context, callerID int64) (*dashboard.RunnerProgressResponse, error)
}

// RunnerKpisQuery son los tres parámetros del Home del corredor. No incluye
// ningún id de corredor: el alcance es siempre el del token.
type RunnerKpisQuery struct {
	Period        string
	ReferenceDate string
	Tab           string
}

type dashboardService struct {
	dashboardDao daos.DashboardDaoInterface
	scopeService DashboardScopeServiceInterface
	userDao      daos.UserDaoInterface
	groupUserDao daos.GroupUserDaoInterface
}

func NewDashboardService(
	dashboardDao daos.DashboardDaoInterface,
	scopeService DashboardScopeServiceInterface,
	userDao daos.UserDaoInterface,
	groupUserDao daos.GroupUserDaoInterface,
) DashboardServiceInterface {
	return &dashboardService{
		dashboardDao: dashboardDao,
		scopeService: scopeService,
		userDao:      userDao,
		groupUserDao: groupUserDao,
	}
}

// ---------- filtros ----------

// Filters devuelve equipos, grupos, corredores, tipos de ejercicio, catálogo y
// rango de fechas REAL, todo recortado por el scope del solicitante.
func (s *dashboardService) Filters(ctx *gin.Context, callerID, teamID int64) (*dashboard.FiltersResponse, error) {
	scope, err := s.scopeService.Resolve(ctx, callerID)
	if err != nil {
		return nil, err
	}
	groupIDs, err := s.resolveTeamGroup(ctx, scope, &teamID, nil)
	if err != nil {
		return nil, err
	}

	response := &dashboard.FiltersResponse{
		Teams:         []dashboard.FiltersTeam{},
		Groups:        []dashboard.FiltersGroup{},
		Athletes:      []dashboard.FiltersAthlete{},
		ExerciseTypes: constants.DashboardMetricKinds(),
		Exercises:     []dashboard.FiltersExercise{},
	}

	// resolveTeamGroup ya devolvió 403 si el equipo no está en el scope. La
	// respuesta trae SOLO ese equipo, aunque el corredor pertenezca a otros: el
	// equipo del que se llegó es el ancla de la autorización, no una de varias.
	response.Teams = append(response.Teams, dashboard.FiltersTeam{ID: teamID, Name: scope.Teams[teamID].Name})

	_, ownsTeam := scope.OwnedTeamIDs[teamID]
	for _, groupID := range groupIDs {
		group := scope.Groups[groupID]
		role := "member"
		if _, isOwnerGroup := scope.OwnedGroupIDs[groupID]; isOwnerGroup {
			role = "owner"
		}
		response.Groups = append(response.Groups, dashboard.FiltersGroup{
			ID: group.ID, TeamID: group.TeamID, Name: group.Name, Role: role,
		})
	}

	athleteIDs, err := s.dashboardDao.ScopeAthletes(ctx, groupIDs)
	if err != nil {
		customlogger.Error(ctx, "error listing dashboard scope athletes", err,
			customlogger.TagMethod("Dashboard.Filters"))
		return nil, fmt.Errorf("error al resolver los corredores del dashboard")
	}
	// El trainer necesita el roster completo (leaderboard y comparaciones lo
	// requieren); el corredor ve solo su propia entrada, aunque comparta grupo.
	if !ownsTeam {
		athleteIDs = intersectIDs(athleteIDs, []int64{callerID})
	}
	names, err := s.athleteNames(ctx, athleteIDs)
	if err != nil {
		return nil, err
	}
	for _, athleteID := range athleteIDs {
		name, ok := names[athleteID]
		if !ok {
			continue
		}
		response.Athletes = append(response.Athletes, dashboard.FiltersAthlete{
			ID: athleteID, Name: name.Name, Surname: name.Surname,
		})
	}

	exercises, err := s.catalogExercisesOfTeamOwners(ctx, scope, teamID)
	if err != nil {
		return nil, err
	}
	response.Exercises = exercises

	minDate, maxDate, err := s.dashboardDao.ScopeDateRange(ctx, groupIDs)
	if err != nil {
		customlogger.Error(ctx, "error reading dashboard date range", err,
			customlogger.TagMethod("Dashboard.Filters"))
		return nil, fmt.Errorf("error al resolver el rango de fechas del dashboard")
	}
	// Null y no {min: null, max: null}: el front usa ese null para distinguir
	// "nunca hubo datos" de "hay datos acotados".
	if minDate != nil && maxDate != nil {
		response.DateRange = &dashboard.DateRange{
			Min: dashboard.FormatDate(*minDate),
			Max: dashboard.FormatDate(*maxDate),
		}
	}
	return response, nil
}

// ---------- métricas ----------

func (s *dashboardService) Summary(ctx *gin.Context, callerID int64, query MetricsQuery) (*dashboard.SummaryResponse, error) {
	prepared, err := s.prepare(ctx, callerID, query, false)
	if err != nil {
		return nil, err
	}
	rows, openSessions, err := s.seriesAndQuality(ctx, prepared)
	if err != nil {
		return nil, err
	}
	response := dashboard.BuildSummary(rows, prepared.Tolerance, openSessions)
	return &response, nil
}

func (s *dashboardService) TimeSeries(ctx *gin.Context, callerID int64, query MetricsQuery) (*dashboard.TimeseriesResponse, error) {
	prepared, err := s.prepare(ctx, callerID, query, false)
	if err != nil {
		return nil, err
	}
	rows, openSessions, err := s.seriesAndQuality(ctx, prepared)
	if err != nil {
		return nil, err
	}
	response := dashboard.BuildTimeSeries(rows, prepared.Granularity, prepared.Tolerance, openSessions)
	return &response, nil
}

func (s *dashboardService) Leaderboard(ctx *gin.Context, callerID int64, query MetricsQuery) (*dashboard.LeaderboardResponse, error) {
	prepared, err := s.prepare(ctx, callerID, query, true)
	if err != nil {
		return nil, err
	}
	rows, openSessions, err := s.seriesAndQuality(ctx, prepared)
	if err != nil {
		return nil, err
	}

	byAthlete := map[int64][]dashboard.ScopedSeries{}
	for _, row := range rows {
		byAthlete[row.AthleteUserID] = append(byAthlete[row.AthleteUserID], row)
	}
	athleteIDs := make([]int64, 0, len(byAthlete))
	for athleteID := range byAthlete {
		athleteIDs = append(athleteIDs, athleteID)
	}
	sort.Slice(athleteIDs, func(i, j int) bool { return athleteIDs[i] < athleteIDs[j] })

	// Los nombres se resuelven después de ordenar/paginar: solo se piden los de
	// la página (y los empates que la cruzan).
	entries := make([]dashboard.LeaderboardEntry, 0, len(athleteIDs))
	for _, athleteID := range athleteIDs {
		entries = append(entries, dashboard.NewLeaderboardEntry(athleteID, "", "",
			byAthlete[athleteID], prepared.Tolerance))
	}

	quality := dashboard.BuildDataQuality(rows, openSessions)
	response, err := dashboard.BuildLeaderboardLazy(entries, prepared.Sort, prepared.Order,
		prepared.Page, prepared.PageSize, callerID, quality, func(ids []int64) (map[int64]dashboard.AthleteName, error) {
			return s.athleteNames(ctx, ids)
		})
	if err != nil {
		return nil, err
	}
	return &response, nil
}

// ExerciseSeries devuelve el detalle por serie de un ejercicio de CATÁLOGO. El id
// del path es exercises.id, el mismo que expone /filters, para que el selector de
// la barra de filtros pueda encadenarse directo.
func (s *dashboardService) ExerciseSeries(ctx *gin.Context, callerID, catalogExerciseID int64, query MetricsQuery) (*dashboard.SeriesResponse, error) {
	prepared, err := s.prepare(ctx, callerID, query, false)
	if err != nil {
		return nil, err
	}
	// El filtro por ejercicio del request tiene que ser el del path, o el
	// endpoint podría devolver series de otro ejercicio.
	prepared.ExerciseIDs = []int64{catalogExerciseID}
	prepared.LegacyExerciseInstanceIDs, err = s.resolveLegacyInstances(ctx, prepared, catalogExerciseID)
	if err != nil {
		return nil, err
	}

	rows, openSessions, err := s.seriesAndQuality(ctx, prepared)
	if err != nil {
		return nil, err
	}
	quality := dashboard.BuildDataQuality(rows, openSessions)
	response := dashboard.BuildSeriesDetail(rows, prepared.Tolerance, prepared.Page, prepared.PageSize, quality)
	return &response, nil
}

// ---------- comparaciones ----------

// Comparisons compara corredores del scope. Cada athlete_user_id se valida por
// separado: si uno está fuera de scope responde 403 nombrándolo, sin devolver los
// datos de los válidos (spec "Comparación con un corredor fuera de scope").
func (s *dashboardService) Comparisons(ctx *gin.Context, callerID int64, request dashboard.ComparisonsRequest) (*dashboard.ComparisonsResponse, error) {
	scope, err := s.scopeService.Resolve(ctx, callerID)
	if err != nil {
		return nil, err
	}
	if !scope.OwnsTeam(request.TeamID) {
		return nil, ErrDashboardForbidden
	}
	query, err := s.validate(ctx, scope, MetricsQuery{
		TeamID:         request.TeamID,
		GroupID:        request.GroupID,
		ExerciseID:     request.ExerciseID,
		ExerciseIDs:    request.ExerciseIDs,
		Kind:           derefString(request.Kind),
		From:           request.From,
		To:             request.To,
		Tolerance:      formatOptionalFloat(request.Tolerance),
		DistanceFromM:  request.DistanceFromM,
		DistanceToM:    request.DistanceToM,
		TimeFromMin:    request.TimeFromMin,
		TimeToMin:      request.TimeToMin,
		AthleteUserIDs: request.AthleteUserIDs,
	}, true)
	if err != nil {
		return nil, err
	}
	if len(query.AthleteUserIDs) == 0 {
		query.AthleteUserIDs, err = s.dashboardDao.ScopeAthletes(ctx, query.GroupIDs)
		if err != nil {
			customlogger.Error(ctx, "error listing dashboard comparison athletes", err,
				customlogger.TagMethod("Dashboard.Comparisons"))
			return nil, fmt.Errorf("error al resolver los corredores del dashboard")
		}
	}

	rows, openSessions, err := s.seriesAndQuality(ctx, query)
	if err != nil {
		return nil, err
	}
	quality := dashboard.BuildDataQuality(rows, openSessions)
	response := dashboard.BuildComparisons(rows, query.Tolerance, quality)
	names, err := s.athleteNames(ctx, query.AthleteUserIDs)
	if err != nil {
		return nil, err
	}
	dashboard.ApplyAthleteNames(response.Series, names)
	return &response, nil
}

// Periods compara el período pedido contra el inmediatamente anterior de la misma
// longitud. previous es opcional: sin él, el backend lo deriva.
func (s *dashboardService) Periods(ctx *gin.Context, callerID int64, request dashboard.PeriodsRequest) (*dashboard.PeriodsResponse, error) {
	scope, err := s.scopeService.Resolve(ctx, callerID)
	if err != nil {
		return nil, err
	}
	if !scope.OwnsTeam(request.TeamID) {
		return nil, ErrDashboardForbidden
	}
	base, err := s.validate(ctx, scope, MetricsQuery{
		TeamID:        request.TeamID,
		GroupID:       request.GroupID,
		ExerciseID:    request.ExerciseID,
		ExerciseIDs:   request.ExerciseIDs,
		Kind:          derefString(request.Kind),
		Tolerance:     formatOptionalFloat(request.Tolerance),
		DistanceFromM: request.DistanceFromM,
		DistanceToM:   request.DistanceToM,
		TimeFromMin:   request.TimeFromMin,
		TimeToMin:     request.TimeToMin,
	}, false)
	if err != nil {
		return nil, err
	}

	currentFrom, currentTo, err := parseDashboardRange(request.Current.From, request.Current.To)
	if err != nil {
		return nil, err
	}
	previousFrom, previousTo := dashboard.DerivePreviousPeriod(currentFrom, currentTo)
	if request.Previous != nil {
		previousFrom, previousTo, err = parseDashboardRange(request.Previous.From, request.Previous.To)
		if err != nil {
			return nil, err
		}
	}

	currentQuery := *base
	currentQuery.From, currentQuery.To = currentFrom, currentTo
	currentRows, openSessions, err := s.seriesAndQuality(ctx, &currentQuery)
	if err != nil {
		return nil, err
	}
	previousQuery := *base
	previousQuery.From, previousQuery.To = previousFrom, previousTo
	previousRows, err := s.fetchSeries(ctx, &previousQuery)
	if err != nil {
		return nil, err
	}

	// El data_quality de la respuesta es el del período actual: es el que la
	// pantalla muestra junto a los KPIs que está mirando.
	quality := dashboard.BuildDataQuality(currentRows, openSessions)
	response := dashboard.BuildPeriods(currentFrom, currentTo, previousFrom, previousTo,
		currentRows, previousRows, base.Tolerance, quality)
	return &response, nil
}

// SessionComparison compara dos ejecuciones completas. Cada referencia se valida
// dentro del scope antes de devolver cualquier parte de la respuesta.
func (s *dashboardService) SessionComparison(ctx *gin.Context, callerID int64, request dashboard.SessionComparisonRequest) (*dashboard.SessionComparisonResponse, error) {
	if request.TeamID <= 0 || request.A == nil || request.B == nil {
		return nil, newDashboardParamError(constants.ErrorCodeInvalidRange,
			"team_id, a y b son obligatorios")
	}
	scope, err := s.scopeService.Resolve(ctx, callerID)
	if err != nil {
		return nil, err
	}
	if _, inScope := scope.Teams[request.TeamID]; !inScope {
		return nil, ErrDashboardForbidden
	}
	from, to, err := parseDashboardRange(request.From, request.To)
	if err != nil {
		return nil, err
	}
	if span := int(to.Sub(from).Hours() / 24); span > dashboardMaxRangeDays {
		return nil, newDashboardParamError(constants.ErrorCodeInvalidRange,
			"el rango no puede superar los 2 años (va de %s a %s)",
			dashboard.FormatDate(from), dashboard.FormatDate(to))
	}

	cache := newComparisonCache()
	a, err := s.sessionComparisonSide(ctx, callerID, scope, request.TeamID, from, to, *request.A, cache)
	if err != nil {
		return nil, err
	}
	b, err := s.sessionComparisonSide(ctx, callerID, scope, request.TeamID, from, to, *request.B, cache)
	if err != nil {
		return nil, err
	}
	response := dashboard.BuildSessionComparison(a, b)
	return &response, nil
}

func (s *dashboardService) sessionComparisonSide(
	ctx *gin.Context,
	callerID int64,
	scope *DashboardScope,
	teamID int64,
	from, to time.Time,
	ref dashboard.SessionExerciseRef,
	cache *comparisonCache,
) (dashboard.SessionComparisonSide, error) {
	if ref.GroupID <= 0 || ref.AthleteUserID <= 0 || ref.SessionInstanceID <= 0 || ref.ExerciseID <= 0 {
		return dashboard.SessionComparisonSide{}, newDashboardParamError(constants.ErrorCodeInvalidRange,
			"los IDs de cada lado deben ser enteros mayores a cero")
	}
	groupID := ref.GroupID
	groupIDs, err := s.resolveTeamGroup(ctx, scope, &teamID, &groupID)
	if err != nil {
		return dashboard.SessionComparisonSide{}, err
	}
	group, ok := scope.Groups[ref.GroupID]
	if !ok || group.TeamID != teamID {
		return dashboard.SessionComparisonSide{}, ErrDashboardForbidden
	}
	if !scope.OwnsTeam(teamID) && ref.AthleteUserID != callerID {
		return dashboard.SessionComparisonSide{}, newDashboardAthleteForbidden(ref.AthleteUserID)
	}
	if err := s.validateComparisonAthlete(ctx, groupIDs, ref.AthleteUserID, cache); err != nil {
		return dashboard.SessionComparisonSide{}, err
	}

	catalog, err := s.comparisonCatalog(ctx, ref.ExerciseID, cache)
	if err != nil {
		return dashboard.SessionComparisonSide{}, err
	}
	if catalog == nil {
		return dashboard.SessionComparisonSide{}, ErrDashboardNotFound
	}
	if !catalogOwnerInScope(scope, teamID, catalog.OwnerID) {
		return dashboard.SessionComparisonSide{}, ErrDashboardForbidden
	}
	prepared := &validatedMetricsQuery{Scope: scope, TeamID: teamID, GroupIDs: groupIDs, From: from, To: to}
	legacyIDs, err := s.resolveComparisonLegacyInstances(ctx, prepared, catalog, cache)
	if err != nil {
		return dashboard.SessionComparisonSide{}, err
	}
	sessionID := ref.SessionInstanceID
	rows, err := s.dashboardDao.FindSeries(ctx, daos.DashboardScopeFilter{
		GroupIDs:                  groupIDs,
		From:                      from,
		To:                        to,
		SessionInstanceID:         &sessionID,
		ExerciseIDs:               []int64{ref.ExerciseID},
		LegacyExerciseInstanceIDs: legacyIDs,
		AthleteUserIDs:            []int64{ref.AthleteUserID},
	})
	if err != nil {
		customlogger.Error(ctx, "error reading session comparison series", err,
			customlogger.TagMethod("Dashboard.SessionComparison"))
		return dashboard.SessionComparisonSide{}, fmt.Errorf("error al consultar las series de la comparación")
	}
	if len(rows) == 0 {
		return dashboard.SessionComparisonSide{}, ErrDashboardNotFound
	}
	kind := rows[0].Kind
	if !constants.IsDashboardMetricKind(kind) {
		return dashboard.SessionComparisonSide{}, ErrDashboardNotFound
	}
	for _, row := range rows[1:] {
		if row.Kind != kind {
			return dashboard.SessionComparisonSide{}, newDashboardParamError(constants.ErrorCodeInvalidRange,
				"el ejercicio de la sesión resuelve a más de un tipo")
		}
	}

	athleteName, err := s.comparisonAthleteName(ctx, ref.AthleteUserID, cache)
	if err != nil {
		return dashboard.SessionComparisonSide{}, err
	}
	context := dashboard.SessionComparisonContext{
		TeamID: teamID, GroupID: group.ID, GroupName: group.Name,
		AthleteUserID: ref.AthleteUserID, AthleteName: athleteName.Name,
		AthleteSurname: athleteName.Surname, SessionInstanceID: ref.SessionInstanceID,
		ExerciseID: catalog.ID, ExerciseName: catalog.Name,
	}
	return dashboard.BuildSessionComparisonSide(context, mapSeriesRows(rows)), nil
}

// comparisonCache memoiza por request lo que el lado A ya resolvió y el lado B
// puede reusar si comparte grupo/ejercicio/atleta. Nunca adelanta lecturas de B:
// cada lado consulta en su paso original y solo evita repetir lo cacheado.
type comparisonCache struct {
	catalogs map[int64]*daos.DashboardCatalogExercises
	members  map[string]map[int64]struct{}
	legacy   map[string][]daos.UnlinkedExerciseInstance
	names    map[int64]dashboard.AthleteName
}

func newComparisonCache() *comparisonCache {
	return &comparisonCache{
		catalogs: map[int64]*daos.DashboardCatalogExercises{},
		members:  map[string]map[int64]struct{}{},
		legacy:   map[string][]daos.UnlinkedExerciseInstance{},
		names:    map[int64]dashboard.AthleteName{},
	}
}

// groupSetKey identifica un conjunto de grupos dentro del request.
func groupSetKey(groupIDs []int64) string {
	parts := make([]string, len(groupIDs))
	for i, id := range groupIDs {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}

// comparisonCatalog resuelve el catálogo del ejercicio del lado que lo pide en
// su paso original; si A ya lo resolvió, B lo reusa sin consultar.
func (s *dashboardService) comparisonCatalog(ctx *gin.Context, exerciseID int64, cache *comparisonCache) (*daos.DashboardCatalogExercises, error) {
	if catalog, ok := cache.catalogs[exerciseID]; ok {
		return catalog, nil
	}
	catalog, err := s.dashboardDao.FindDashboardCatalogExerciseByID(ctx, exerciseID)
	if err != nil {
		customlogger.Error(ctx, "error resolving session comparison catalog exercise", err,
			customlogger.TagMethod("Dashboard.SessionComparison"))
		return nil, fmt.Errorf("error al resolver el ejercicio de la comparación")
	}
	cache.catalogs[exerciseID] = catalog
	return catalog, nil
}

// resolveComparisonLegacyInstances reusa las ExerciseInstance sin origen ya
// leídas para los grupos y el rango del request; la resolución por nombre sigue
// siendo por ejercicio.
func (s *dashboardService) resolveComparisonLegacyInstances(ctx *gin.Context, prepared *validatedMetricsQuery, catalog *daos.DashboardCatalogExercises, cache *comparisonCache) ([]int64, error) {
	key := groupSetKey(prepared.GroupIDs)
	unlinked, ok := cache.legacy[key]
	if !ok {
		var err error
		unlinked, err = s.dashboardDao.UnlinkedExerciseInstances(ctx, prepared.GroupIDs, prepared.From, prepared.To)
		if err != nil {
			customlogger.Error(ctx, "error listing unlinked exercise instances", err,
				customlogger.TagMethod("Dashboard.resolveLegacyInstances"))
			return nil, fmt.Errorf("error al resolver el histórico del ejercicio")
		}
		cache.legacy[key] = unlinked
	}
	return legacyInstanceIDs(ctx, catalog, unlinked), nil
}

// validateComparisonAthlete valida un corredor contra las membresías de sus
// grupos, memoizadas por conjunto de grupos.
func (s *dashboardService) validateComparisonAthlete(ctx *gin.Context, groupIDs []int64, athleteUserID int64, cache *comparisonCache) error {
	key := groupSetKey(groupIDs)
	allowed, ok := cache.members[key]
	if !ok {
		members, err := s.groupUserDao.FindByGroupIDs(ctx, groupIDs)
		if err != nil {
			customlogger.Error(ctx, "error validating dashboard athletes", err,
				customlogger.TagMethod("Dashboard.validateAthletes"))
			return fmt.Errorf("error al validar los corredores del dashboard")
		}
		allowed = make(map[int64]struct{}, len(members))
		for _, member := range members {
			allowed[member.UserID] = struct{}{}
		}
		cache.members[key] = allowed
	}
	if _, ok := allowed[athleteUserID]; !ok {
		return newDashboardAthleteForbidden(athleteUserID)
	}
	return nil
}

// comparisonAthleteName resuelve el nombre del atleta que pide el lado, en su
// paso original; si A ya lo resolvió (mismo atleta), B lo reusa.
func (s *dashboardService) comparisonAthleteName(ctx *gin.Context, athleteUserID int64, cache *comparisonCache) (dashboard.AthleteName, error) {
	if name, ok := cache.names[athleteUserID]; ok {
		return name, nil
	}
	names, err := s.athleteNames(ctx, []int64{athleteUserID})
	if err != nil {
		return dashboard.AthleteName{}, err
	}
	name := names[athleteUserID]
	cache.names[athleteUserID] = name
	return name, nil
}

// ---------- KPIs del Home del corredor ----------

// RunnerKpis arma los KPIs del Home para el corredor autenticado. No resuelve
// scope de equipo: el alcance es el athlete_user_id del token y el agregado
// incluye todos sus grupos, incluso los que dejó.
func (s *dashboardService) RunnerKpis(ctx *gin.Context, callerID int64, query RunnerKpisQuery) (*dashboard.RunnerKpisResponse, error) {
	reference := time.Now()
	if raw := strings.TrimSpace(query.ReferenceDate); raw != "" {
		parsed, err := time.Parse(dashboard.DateLayoutISO, raw)
		if err != nil {
			return nil, newDashboardParamError(constants.ErrorCodeInvalidDate,
				"reference_date debe ser una fecha real en formato YYYY-MM-DD")
		}
		reference = parsed
	}

	periodName := strings.TrimSpace(query.Period)
	if periodName == "" {
		periodName = "month"
	}
	tab := dashboard.RunnerKpiTab(strings.TrimSpace(query.Tab))
	if tab == "" {
		tab = dashboard.RunnerKpiTabGeneral
	}
	if !dashboard.IsValidRunnerKpiTab(tab) {
		return nil, newDashboardParamError(constants.ErrorCodeInvalidTab,
			"tab debe ser uno de: general, ritmo_continuo, velocidad_tiempo, velocidad_distancia")
	}

	period, err := dashboard.ResolveRunnerPeriod(periodName, reference)
	if err != nil {
		return nil, newDashboardParamError(constants.ErrorCodeInvalidPeriod,
			"period debe ser uno de: month, week, day")
	}

	rows, err := s.dashboardDao.FindRunnerSeries(ctx, callerID, period.From, period.To)
	if err != nil {
		customlogger.Error(ctx, "error finding runner kpis series", err,
			customlogger.TagMethod("Dashboard.RunnerKpis"))
		return nil, fmt.Errorf("error al obtener las series del corredor")
	}
	series := mapSeriesRows(rows)
	tabRows := dashboard.FilterRunnerKpiRows(series, tab)

	validSeries := 0
	sessions := map[int64]struct{}{}
	for _, row := range tabRows {
		if row.Valid() {
			validSeries++
		}
		sessions[row.SessionInstanceID] = struct{}{}
	}

	return &dashboard.RunnerKpisResponse{
		Period:         periodName,
		ReferenceDate:  dashboard.FormatDate(period.ReferenceDate),
		From:           dashboard.FormatDate(period.From),
		To:             dashboard.FormatDate(period.To),
		DaysConsidered: period.DaysConsidered,
		Tab:            string(tab),
		Units:          dashboard.RunnerKpisUnitsBlock,
		HasData:        len(tabRows) > 0,
		SeriesCount:    len(tabRows),
		ValidSeries:    validSeries,
		Sessions:       len(sessions),
		Metrics:        dashboard.BuildRunnerKpis(series, tab),
	}, nil
}

// RunnerProgress lee todo el historial del corredor autenticado.
func (s *dashboardService) RunnerProgress(ctx *gin.Context, callerID int64) (*dashboard.RunnerProgressResponse, error) {
	now := time.Now()
	rows, err := s.dashboardDao.FindRunnerHistory(ctx, callerID, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), now.AddDate(0, 0, 1))
	if err != nil {
		customlogger.Error(ctx, "error finding runner progress series", err,
			customlogger.TagMethod("Dashboard.RunnerProgress"))
		return nil, fmt.Errorf("error al obtener el progreso del corredor")
	}
	response := dashboard.BuildRunnerProgress(scopedSeriesOf(rows), now)
	return &response, nil
}

// ---------- validación ----------

// prepare es el camino común: valida los parámetros y resuelve el scope. Con
// ownerOnly se aplica el 403 de las tres endpoints de comparación (la regla vive
// en el backend y no en el front).
func (s *dashboardService) prepare(ctx *gin.Context, callerID int64, query MetricsQuery, ownerOnly bool) (*validatedMetricsQuery, error) {
	scope, err := s.scopeService.Resolve(ctx, callerID)
	if err != nil {
		return nil, err
	}
	if ownerOnly && !scope.OwnsTeam(query.TeamID) {
		return nil, ErrDashboardForbidden
	}
	// Quien no es dueño del equipo ve sus propias series y nada más.
	if !scope.OwnsTeam(query.TeamID) {
		for _, athleteID := range query.AthleteUserIDs {
			if athleteID != callerID {
				return nil, newDashboardAthleteForbidden(athleteID)
			}
		}
		query.AthleteUserIDs = []int64{callerID}
	}
	return s.validate(ctx, scope, query, true)
}

// validate aplica la whitelist y las cotas ANTES de tocar la DB (spec "Los
// parámetros inválidos se rechazan con 400 y sin consulta"). El rango de datos se
// valida antes de resolver el filtro de ejercicio, que sí consulta el catálogo: un
// rango inválido no tiene por qué llegar a mirar un solo ejercicio.
//
// requireRange es false en /comparisons/periods, que valida sus dos períodos por
// su cuenta: el `from`/`to` de la query compartida no aplica ahí.
func (s *dashboardService) validate(ctx *gin.Context, scope *DashboardScope, query MetricsQuery, requireRange bool) (*validatedMetricsQuery, error) {
	groupIDs, err := s.resolveTeamGroup(ctx, scope, &query.TeamID, query.GroupID)
	if err != nil {
		return nil, err
	}
	if err := s.validateAthletes(ctx, scope, groupIDs, query.AthleteUserIDs); err != nil {
		return nil, err
	}

	var from, to time.Time
	if requireRange {
		from, to, err = parseDashboardRange(query.From, query.To)
		if err != nil {
			return nil, err
		}
		if span := int(to.Sub(from).Hours() / 24); span > dashboardMaxRangeDays {
			return nil, newDashboardParamError(constants.ErrorCodeInvalidRange,
				"el rango no puede superar los 2 años (va de %s a %s)",
				dashboard.FormatDate(from), dashboard.FormatDate(to))
		}
	}

	tolerance, err := parseDashboardTolerance(query.Tolerance)
	if err != nil {
		return nil, err
	}
	granularity, err := parseDashboardGranularity(query.Granularity)
	if err != nil {
		return nil, err
	}
	sortColumn, err := parseDashboardSort(query.Sort)
	if err != nil {
		return nil, err
	}
	order, err := parseDashboardOrder(query.Order)
	if err != nil {
		return nil, err
	}
	page, pageSize, err := parseDashboardPaging(query.Page, query.PageSize)
	if err != nil {
		return nil, err
	}
	seriesRange, err := parseDashboardSeriesRange(query)
	if err != nil {
		return nil, err
	}

	exerciseIDs, err := s.resolveExerciseFilter(ctx, scope, query)
	if err != nil {
		return nil, err
	}

	return &validatedMetricsQuery{
		Scope:          scope,
		TeamID:         query.TeamID,
		GroupIDs:       groupIDs,
		ExerciseIDs:    exerciseIDs,
		DistanceFromM:  seriesRange.DistanceFromM,
		DistanceToM:    seriesRange.DistanceToM,
		TimeFromMs:     seriesRange.TimeFromMs,
		TimeToMs:       seriesRange.TimeToMs,
		From:           from,
		To:             to,
		Granularity:    granularity,
		Tolerance:      tolerance,
		Page:           page,
		PageSize:       pageSize,
		Sort:           sortColumn,
		Order:          order,
		AthleteUserIDs: query.AthleteUserIDs,
	}, nil
}

// parseDashboardRange aplica el contrato de fechas: from obligatorio, ISO de
// entrada y salida, y to opcional (sin él, el rango cierra en from).
func parseDashboardRange(fromRaw, toRaw string) (time.Time, time.Time, error) {
	if strings.TrimSpace(fromRaw) == "" {
		return time.Time{}, time.Time{}, newDashboardParamError(constants.ErrorCodeMissingFrom,
			"from es obligatorio")
	}
	from, err := time.Parse(dashboard.DateLayoutISO, fromRaw)
	if err != nil {
		return time.Time{}, time.Time{}, newDashboardParamError(constants.ErrorCodeInvalidRange,
			"from debe tener formato YYYY-MM-DD")
	}
	to := from
	if strings.TrimSpace(toRaw) != "" {
		to, err = time.Parse(dashboard.DateLayoutISO, toRaw)
		if err != nil {
			return time.Time{}, time.Time{}, newDashboardParamError(constants.ErrorCodeInvalidRange,
				"to debe tener formato YYYY-MM-DD")
		}
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, newDashboardParamError(constants.ErrorCodeInvalidRange,
			"to no puede ser anterior a from")
	}
	return dateOnly(from), dateOnly(to), nil
}

func parseDashboardTolerance(raw string) (float64, error) {
	if strings.TrimSpace(raw) == "" {
		return dashboard.DefaultTolerance, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < dashboardMinTolerance || value > dashboardMaxTolerance {
		return 0, newDashboardParamError(constants.ErrorCodeInvalidTolerance,
			"tolerance debe estar entre %s y %s", trimFloat(dashboardMinTolerance), trimFloat(dashboardMaxTolerance))
	}
	return value, nil
}

func parseDashboardGranularity(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return dashboardDefaultGranularity, nil
	}
	if !dashboardGranularities[raw] {
		return "", newDashboardParamError(constants.ErrorCodeInvalidGranularity,
			"granularity debe ser uno de: session, week, month, quarter")
	}
	return raw, nil
}

func parseDashboardSort(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return dashboardDefaultSort, nil
	}
	if !dashboard.DashboardSortWhitelist[raw] {
		return "", newDashboardParamError(constants.ErrorCodeInvalidSort,
			"sort debe ser uno de: best_time_ms, mean_speed_kph, total_distance_m, compliance_rate")
	}
	return raw, nil
}

func parseDashboardOrder(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return dashboardDefaultOrder, nil
	}
	if !dashboardOrders[raw] {
		// El conjunto de codes del spec es cerrado y no tiene uno para `order`:
		// `order` es parte de la misma cláusula de orden que `sort`, así que comparte
		// su código en vez de inventar uno nuevo que el cliente no conoce.
		return "", newDashboardParamError(constants.ErrorCodeInvalidSort,
			"order debe ser asc o desc")
	}
	return raw, nil
}

func parseDashboardPaging(pageRaw, pageSizeRaw string) (int, int, error) {
	page := dashboardDefaultPage
	if strings.TrimSpace(pageRaw) != "" {
		parsed, err := strconv.Atoi(pageRaw)
		if err != nil || parsed < 1 {
			return 0, 0, newDashboardParamError(constants.ErrorCodeInvalidPageSize,
				"page debe ser un entero mayor o igual a 1")
		}
		page = parsed
	}
	pageSize := dashboardDefaultPageSize
	if strings.TrimSpace(pageSizeRaw) != "" {
		parsed, err := strconv.Atoi(pageSizeRaw)
		if err != nil || parsed < 1 || parsed > dashboardMaxPageSize {
			return 0, 0, newDashboardParamError(constants.ErrorCodeInvalidPageSize,
				"page_size debe estar entre 1 y %d", dashboardMaxPageSize)
		}
		pageSize = parsed
	}
	return page, pageSize, nil
}

// ---------- filtros de rango de datos ----------

// dashboardMillisPerMinute es la conversión del contrato de los filtros de tiempo:
// llegan en minutos y las columnas están en milisegundos.
const dashboardMillisPerMinute = 60000

// dashboardSeriesRange es el rango de datos ya normalizado a las unidades de las
// columnas: metros como float —distance_meters es float— y tiempo en ms.
type dashboardSeriesRange struct {
	DistanceFromM *float64
	DistanceToM   *float64
	TimeFromMs    *int64
	TimeToMs      *int64
}

// parseDashboardSeriesRange aplica las reglas de los cuatro filtros de rango:
// enteros no negativos y, si vienen los dos lados de la misma magnitud, el piso no
// puede superar al techo — un rango invertido no matchea nunca, así que es un 400 y
// no un filtro que siempre viene vacío.
//
// La conversión de minutos a ms vive acá y no en el DAO para que el wrap de int64
// sea un 400 conocido: un techo que da negativo dejaría entrar TODAS las series, que
// es justo lo contrario de lo que pidió el cliente.
func parseDashboardSeriesRange(query MetricsQuery) (dashboardSeriesRange, error) {
	out := dashboardSeriesRange{}
	for _, bound := range []struct {
		name  string
		value *int64
	}{
		{"distance_from_m", query.DistanceFromM},
		{"distance_to_m", query.DistanceToM},
		{"time_from_min", query.TimeFromMin},
		{"time_to_min", query.TimeToMin},
	} {
		if bound.value != nil && *bound.value < 0 {
			return out, newDashboardParamError(constants.ErrorCodeInvalidRangeFilter,
				"%s no puede ser negativo", bound.name)
		}
	}
	if query.DistanceFromM != nil {
		from := float64(*query.DistanceFromM)
		out.DistanceFromM = &from
	}
	if query.DistanceToM != nil {
		to := float64(*query.DistanceToM)
		out.DistanceToM = &to
	}
	if query.DistanceFromM != nil && query.DistanceToM != nil && *query.DistanceFromM > *query.DistanceToM {
		return out, newDashboardParamError(constants.ErrorCodeInvalidRangeFilter,
			"distance_from_m no puede ser mayor que distance_to_m")
	}
	if query.TimeFromMin != nil && query.TimeToMin != nil && *query.TimeFromMin > *query.TimeToMin {
		return out, newDashboardParamError(constants.ErrorCodeInvalidRangeFilter,
			"time_from_min no puede ser mayor que time_to_min")
	}
	timeFrom, err := dashboardMinutesToMs("time_from_min", query.TimeFromMin)
	if err != nil {
		return out, err
	}
	timeTo, err := dashboardMinutesToMs("time_to_min", query.TimeToMin)
	if err != nil {
		return out, err
	}
	out.TimeFromMs, out.TimeToMs = timeFrom, timeTo
	return out, nil
}

// dashboardMinutesToMs convierte los minutos del contrato a milisegundos. El contrato
// acepta cualquier entero, así que el único valor que se rechaza es el que no se
// puede expresar en ms: multiplicarlo dejaría un negativo.
func dashboardMinutesToMs(name string, minutes *int64) (*int64, error) {
	if minutes == nil {
		return nil, nil
	}
	if *minutes > math.MaxInt64/dashboardMillisPerMinute {
		return nil, newDashboardParamError(constants.ErrorCodeInvalidRangeFilter,
			"%s es demasiado grande para expresarse en milisegundos", name)
	}
	milliseconds := *minutes * dashboardMillisPerMinute
	return &milliseconds, nil
}

// ---------- resolución de filtros ----------

// resolveExerciseFilter aplica las tres formas excluyentes de elegir ejercicio
// (spec "Los endpoints de métricas declaran sus filtros"): exactamente una de
// exercise_id, exercise_ids[] o kind, o ninguna.
//
// kind se resuelve a los ids de catálogo de ese tipo YA en el backend: el front tiene
// prohibido recalcular KPIs, así que un ritmo_continuo de 4 km y uno de 21 km llegan
// en la misma fila con sus KPIs agregados por volumen.
func (s *dashboardService) resolveExerciseFilter(ctx *gin.Context, scope *DashboardScope, query MetricsQuery) ([]int64, error) {
	selected := 0
	if query.ExerciseID != nil {
		selected++
	}
	if len(query.ExerciseIDs) > 0 {
		selected++
	}
	if query.Kind != "" {
		selected++
	}
	if selected > 1 {
		return nil, newDashboardParamError(constants.ErrorCodeInvalidRange,
			"exercise_id, exercise_ids y kind son excluyentes: mandá solo uno")
	}

	switch {
	case query.ExerciseID != nil:
		return s.catalogExercisesInScope(ctx, scope, query.TeamID, []int64{*query.ExerciseID}, nil)
	case len(query.ExerciseIDs) > 0:
		return s.catalogExercisesInScope(ctx, scope, query.TeamID, query.ExerciseIDs, nil)
	case query.Kind != "":
		if !constants.IsDashboardMetricKind(query.Kind) {
			return nil, newDashboardParamError(constants.ErrorCodeInvalidRange,
				"kind %q no es un tipo con métrica: el dashboard mide %s",
				query.Kind, strings.Join(constants.DashboardMetricKinds(), ", "))
		}
		return s.catalogExercisesInScope(ctx, scope, query.TeamID, nil, []string{query.Kind})
	default:
		return nil, nil
	}
}

// catalogExercisesInScope traduce el filtro de ejercicio a ids de catálogo de los
// dueños del equipo pedido, y se asegura de que esos ejercicios existan. Un
// ejercicio de otro entrenador no está en el scope: 404 si no existe, 403 si
// existe pero es de otro dueño.
func (s *dashboardService) catalogExercisesInScope(ctx *gin.Context, scope *DashboardScope, teamID int64, ids []int64, kinds []string) ([]int64, error) {
	ownerIDs := s.teamOwnerIDs(scope, teamID)
	resolved := make([]int64, 0, len(ids))
	seen := map[int64]struct{}{}
	for _, ownerID := range ownerIDs {
		var found []daos.DashboardCatalogExercises
		var err error
		if len(kinds) > 0 {
			// Los tipos del filtro, no la lista entera de vigentes.
			found, err = s.dashboardDao.FindCatalogExercisesByOwner(ctx, ownerID, kinds)
		} else {
			found, err = s.dashboardDao.FindDashboardCatalogExercisesByIDs(ctx, ids)
		}
		if err != nil {
			customlogger.Error(ctx, "error resolving dashboard exercise filter", err,
				customlogger.TagMethod("Dashboard.resolveExerciseFilter"))
			return nil, fmt.Errorf("error al resolver el filtro de ejercicios")
		}
		for _, exercise := range found {
			if exercise.OwnerID != ownerID {
				continue
			}
			if _, dup := seen[exercise.ID]; dup {
				continue
			}
			seen[exercise.ID] = struct{}{}
			resolved = append(resolved, exercise.ID)
		}
	}
	if len(resolved) == 0 {
		return nil, ErrDashboardNotFound
	}
	if len(ids) > 0 && len(resolved) != len(dedupeIDs(ids)) {
		// Pediste N ejercicios y solo N-k están en el scope: 404 en vez de devolver
		// silenciosamente los que sí, que es lo que haría creer al cliente que el
		// ejercicio pedido existe.
		//
		// La comparación es solo para el filtro por id: con `kind` no hay ids que
		// comparar, y pedir que el set resuelto tenga el tamaño de una lista vacía
		// convertía TODO filtro por tipo en un 404.
		return nil, ErrDashboardNotFound
	}
	sort.Slice(resolved, func(i, j int) bool { return resolved[i] < resolved[j] })
	return resolved, nil
}

// resolveLegacyInstances traduce las ExerciseInstance sin source_exercise_id a
// ids de catálogo por coincidencia de nombre normalizado, acotada al mismo dueño.
//
// Descartarlas perdería ese histórico EN SILENCIO, que es el riesgo principal de
// /exercises/{id}/series. Un nombre que matchea más de un ejercicio del mismo
// dueño resuelve al id más bajo (dashboard.NewNameIndex) y se loguea: el fallback
// tiene que ser visible, no una decisión invisible de una query.
func (s *dashboardService) resolveLegacyInstances(ctx *gin.Context, prepared *validatedMetricsQuery, catalogExerciseID int64) ([]int64, error) {
	catalog, err := s.dashboardDao.FindDashboardCatalogExerciseByID(ctx, catalogExerciseID)
	if err != nil {
		customlogger.Error(ctx, "error reading dashboard catalog exercise", err,
			customlogger.TagMethod("Dashboard.resolveLegacyInstances"))
		return nil, fmt.Errorf("error al resolver el ejercicio del dashboard")
	}
	if catalog == nil {
		return nil, ErrDashboardNotFound
	}
	if !catalogOwnerInScope(prepared.Scope, prepared.TeamID, catalog.OwnerID) {
		return nil, ErrDashboardForbidden
	}

	unlinked, err := s.dashboardDao.UnlinkedExerciseInstances(ctx, prepared.GroupIDs, prepared.From, prepared.To)
	if err != nil {
		customlogger.Error(ctx, "error listing unlinked exercise instances", err,
			customlogger.TagMethod("Dashboard.resolveLegacyInstances"))
		return nil, fmt.Errorf("error al resolver el histórico del ejercicio")
	}
	return legacyInstanceIDs(ctx, catalog, unlinked), nil
}

// legacyInstanceIDs resuelve, para un catálogo, las ExerciseInstance sin origen
// que matchean por nombre normalizado acotado al mismo dueño.
func legacyInstanceIDs(ctx *gin.Context, catalog *daos.DashboardCatalogExercises, unlinked []daos.UnlinkedExerciseInstance) []int64 {
	if len(unlinked) == 0 {
		return nil
	}

	index := dashboard.NewNameIndex([]dashboard.CatalogExercise{{
		ID: catalog.ID, OwnerID: catalog.OwnerID, Name: catalog.Name,
	}})
	ambiguous := map[string]int{}
	resolved := make([]int64, 0, len(unlinked))
	for _, instance := range unlinked {
		catalogID, isAmbiguous, ok := index.Resolve(instance.OwnerID, instance.Name)
		if !ok || catalogID != catalog.ID {
			continue
		}
		resolved = append(resolved, instance.ExerciseInstanceID)
		if isAmbiguous {
			ambiguous[dashboard.NormalizeExerciseName(instance.Name)]++
		}
	}
	if len(ambiguous) > 0 {
		customlogger.Warn(ctx, "dashboard legacy name fallback matched several catalog exercises",
			customlogger.Tag("exercise_id", strconv.FormatInt(catalog.ID, 10)),
			customlogger.Tag("owner_id", strconv.FormatInt(catalog.OwnerID, 10)),
			customlogger.Tag("ambiguous_names", strconv.Itoa(len(ambiguous))),
			customlogger.Tag("resolved_instances", strconv.Itoa(len(resolved))))
	}
	return resolved
}

// ---------- consultas ----------

func (s *dashboardService) fetchSeries(ctx *gin.Context, prepared *validatedMetricsQuery) ([]dashboard.ScopedSeries, error) {
	rows, err := s.dashboardDao.FindSeries(ctx, daos.DashboardScopeFilter{
		GroupIDs:                  prepared.GroupIDs,
		From:                      prepared.From,
		To:                        prepared.To,
		Granularity:               prepared.Granularity,
		ExerciseIDs:               prepared.ExerciseIDs,
		LegacyExerciseInstanceIDs: prepared.LegacyExerciseInstanceIDs,
		AthleteUserIDs:            prepared.AthleteUserIDs,
		DistanceFromM:             prepared.DistanceFromM,
		DistanceToM:               prepared.DistanceToM,
		TimeFromMs:                prepared.TimeFromMs,
		TimeToMs:                  prepared.TimeToMs,
	})
	if err != nil {
		customlogger.Error(ctx, "error finding dashboard series", err,
			customlogger.TagMethod("Dashboard.fetchSeries"))
		return nil, fmt.Errorf("error al obtener las series del dashboard")
	}
	return mapSeriesRows(rows), nil
}

func (s *dashboardService) countOpenSessions(ctx *gin.Context, prepared *validatedMetricsQuery) (int, error) {
	open, err := s.dashboardDao.CountOpenSessions(ctx, daos.DashboardScopeFilter{
		GroupIDs:       prepared.GroupIDs,
		From:           prepared.From,
		To:             prepared.To,
		AthleteUserIDs: prepared.AthleteUserIDs,
	})
	if err != nil {
		customlogger.Error(ctx, "error counting dashboard open sessions", err,
			customlogger.TagMethod("Dashboard.countOpenSessions"))
		return 0, fmt.Errorf("error al contar las sesiones abiertas del dashboard")
	}
	return open.Sessions, nil
}

func (s *dashboardService) seriesAndQuality(ctx *gin.Context, prepared *validatedMetricsQuery) ([]dashboard.ScopedSeries, int, error) {
	rows, err := s.fetchSeries(ctx, prepared)
	if err != nil {
		return nil, 0, err
	}
	openSessions, err := s.countOpenSessions(ctx, prepared)
	if err != nil {
		return nil, 0, err
	}
	return rows, openSessions, nil
}

// ---------- helpers ----------

func mapSeriesRows(rows []daos.DashboardSeriesRow) []dashboard.ScopedSeries {
	// Los KPIs y métricas del dashboard solo consideran los TRES tipos con
	// métrica. El DAO ya lo filtra en SQL; esto cubre cualquier caller que
	// arme filas por otro camino y deja la regla en un solo lugar.
	metric := make([]daos.DashboardSeriesRow, 0, len(rows))
	for _, row := range rows {
		if constants.IsDashboardMetricKind(row.Kind) {
			metric = append(metric, row)
		}
	}
	return scopedSeriesOf(metric)
}

// scopedSeriesOf convierte las filas sin descartar ninguna.
func scopedSeriesOf(rows []daos.DashboardSeriesRow) []dashboard.ScopedSeries {
	out := make([]dashboard.ScopedSeries, 0, len(rows))
	for _, row := range rows {
		out = append(out, dashboard.ScopedSeries{
			Series: dashboard.Series{
				Kind:             row.Kind,
				DurationMs:       row.DurationMs,
				ActiveDurationMs: row.ActiveDurationMs,
				DistanceMeters:   row.DistanceMeters,
				RPE:              row.RPE,
				CompletionStatus: row.CompletionStatus,
				HasRunnerSession: row.HasRunnerSession,
				ResolvedByName:   row.ResolvedByName,
			},
			FeedbackID:          row.FeedbackID,
			SessionInstanceID:   row.SessionInstanceID,
			ExerciseInstanceID:  row.ExerciseInstanceID,
			SessionDate:         row.SessionDate,
			BucketStart:         row.BucketStart,
			AthleteUserID:       row.AthleteUserID,
			FeedbackOwnerUserID: row.FeedbackOwnerUserID,
			SetNumber:           row.SetNumber,
			ExerciseName:        row.ExerciseName,
			TargetMinutes:       row.TargetMinutes,
			TargetDistanceM:     row.TargetDistanceM,
		})
	}
	return out
}

func (s *dashboardService) athleteNames(ctx *gin.Context, athleteIDs []int64) (map[int64]dashboard.AthleteName, error) {
	names := map[int64]dashboard.AthleteName{}
	if len(athleteIDs) == 0 {
		return names, nil
	}
	users, err := s.userDao.FindNamesByIDs(ctx, athleteIDs)
	if err != nil {
		customlogger.Error(ctx, "error resolving dashboard athlete names", err,
			customlogger.TagMethod("Dashboard.athleteNames"))
		return nil, fmt.Errorf("error al resolver los corredores del dashboard")
	}
	for _, user := range users {
		names[user.ID] = dashboard.AthleteName{Name: user.Name, Surname: user.Surname}
	}
	return names, nil
}

// catalogExercisesOfTeamOwners arma el catálogo que ve /filters: los ejercicios
// de los dueños de los grupos del scope. Los owners de un equipo son uno solo
// (teams.owner_id), así que en la práctica es un dueño por equipo.
func (s *dashboardService) catalogExercisesOfTeamOwners(ctx *gin.Context, scope *DashboardScope, teamID int64) ([]dashboard.FiltersExercise, error) {
	exercises := []dashboard.FiltersExercise{}
	seen := map[int64]struct{}{}
	for _, ownerID := range s.teamOwnerIDs(scope, teamID) {
		found, err := s.dashboardDao.FindCatalogExercisesByOwner(ctx, ownerID, constants.DashboardMetricKinds())
		if err != nil {
			customlogger.Error(ctx, "error listing dashboard catalog exercises", err,
				customlogger.TagMethod("Dashboard.Filters"))
			return nil, fmt.Errorf("error al resolver el catálogo del dashboard")
		}
		for _, exercise := range found {
			if _, dup := seen[exercise.ID]; dup {
				continue
			}
			seen[exercise.ID] = struct{}{}
			exercises = append(exercises, dashboard.FiltersExercise{
				ID:                     exercise.ID,
				Name:                   exercise.Name,
				Kind:                   exercise.Kind,
				CurrentTargetMinutes:   exercise.Minutes,
				CurrentTargetDistanceM: exercise.DistanceM,
			})
		}
	}
	return exercises, nil
}

func (s *dashboardService) teamOwnerIDs(scope *DashboardScope, teamID int64) []int64 {
	team, ok := scope.Teams[teamID]
	if !ok {
		return nil
	}
	return []int64{team.OwnerID}
}

// catalogOwnerInScope acota un ejercicio de catálogo al dueño del equipo pedido:
// `exercises` es catálogo por dueño, así que un ejercicio de otro entrenador no
// puede entrar ni por id.
func catalogOwnerInScope(scope *DashboardScope, teamID, ownerID int64) bool {
	team, ok := scope.Teams[teamID]
	return ok && team.OwnerID == ownerID
}

// validateAthletes rechaza, uno por uno, los corredores fuera de scope.
func (s *dashboardService) validateAthletes(ctx *gin.Context, scope *DashboardScope, groupIDs, athleteUserIDs []int64) error {
	if len(athleteUserIDs) == 0 {
		return nil
	}
	members, err := s.groupUserDao.FindByGroupIDs(ctx, groupIDs)
	if err != nil {
		customlogger.Error(ctx, "error validating dashboard athletes", err,
			customlogger.TagMethod("Dashboard.validateAthletes"))
		return fmt.Errorf("error al validar los corredores del dashboard")
	}
	allowed := map[int64]struct{}{}
	for _, member := range members {
		allowed[member.UserID] = struct{}{}
	}
	for _, athleteID := range athleteUserIDs {
		if _, ok := allowed[athleteID]; !ok {
			return newDashboardAthleteForbidden(athleteID)
		}
	}
	return nil
}

func (s *dashboardService) resolveTeamGroup(ctx *gin.Context, scope *DashboardScope, teamID, groupID *int64) ([]int64, error) {
	if teamID == nil {
		return nil, ErrDashboardNotFound
	}
	if _, inScope := scope.Teams[*teamID]; !inScope {
		return nil, ErrDashboardForbidden
	}
	groupIDs := scope.GroupsForTeam(*teamID)
	if groupID == nil {
		return groupIDs, nil
	}
	// El scope ya trae los grupos legibles: consultar el DAO solo hace falta para
	// distinguir 404 de 403 cuando el grupo no está en el scope.
	if _, inScope := scope.Groups[*groupID]; inScope {
		return []int64{*groupID}, nil
	}
	group, err := s.scopeService.FindGroup(ctx, *groupID)
	if err != nil {
		return nil, fmt.Errorf("error al buscar grupo")
	}
	if group == nil {
		return nil, ErrDashboardNotFound
	}
	if !scope.CanReadGroup(*groupID) {
		return nil, ErrDashboardForbidden
	}
	return []int64{*groupID}, nil
}

func dateOnly(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
}

func intersectIDs(all, wanted []int64) []int64 {
	keep := map[int64]struct{}{}
	for _, id := range wanted {
		keep[id] = struct{}{}
	}
	out := make([]int64, 0, len(wanted))
	for _, id := range all {
		if _, ok := keep[id]; ok {
			out = append(out, id)
		}
	}
	return out
}

func dedupeIDs(ids []int64) []int64 {
	seen := map[int64]struct{}{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func formatOptionalFloat(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

// derefString aplana un string opcional del body a la forma que maneja MetricsQuery:
// un string vacío es "el filtro no vino", que es como lo trata resolveExerciseFilter.
func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func trimFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
