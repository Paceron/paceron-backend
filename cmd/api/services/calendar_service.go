package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/instance"
	"simple-arq-golang/cmd/api/domains/trainingplan"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/utils/gametime"
)

var (
	ErrCalendarGroupNotFound           = errors.New("grupo no encontrado")
	ErrCalendarForbidden               = errors.New("no autorizado")
	ErrCalendarInvalidKind             = errors.New("kind inválido")
	ErrCalendarFieldMismatch           = errors.New("combinación de campos inválida para el kind del día")
	ErrCalendarInvalidCancelTransition = errors.New("solo se puede cancelar un día que está en training")
	ErrCalendarPlanNotFound            = errors.New("plan no encontrado")
	ErrCalendarPlanForbidden           = errors.New("el plan no pertenece al entrenador dueño del grupo")
	ErrCalendarStampConflict           = errors.New("hay fechas con contenido existente")
	ErrCalendarShiftCollision          = errors.New("el corrimiento haría chocar dos fechas")
	ErrCalendarDayClosed               = errors.New("el día de calendario está cerrado")
	ErrCalendarSessionNotFound         = errors.New("sesión de catálogo no encontrada")
	ErrCalendarUserMismatch            = errors.New("no podés consultar los datos de otro usuario")
	ErrCalendarInvalidTimeFormat       = errors.New("presencial_time_from/presencial_time_to deben tener formato HH:MM")
	ErrCalendarInvalidTimeRange        = errors.New("presencial_time_to debe ser posterior a presencial_time_from")
	ErrCalendarTrainingWithoutInstance = errors.New("los días indicados no tienen una sesión instanciada que conservar")
	ErrCalendarInvalidDate             = errors.New("exclude_dates debe tener formato YYYY-MM-DD")
	ErrCalendarPresencialCollision     = errors.New("colisión presencial con otro equipo")
	ErrCalendarInstanceNotFound        = errors.New("sesión instancia no encontrada")
	ErrCalendarAssignmentNotFound      = errors.New("asignación no encontrada")
)

// CalendarServiceInterface reúne las operaciones de lectura y escritura del
// calendario; las escrituras comparten las transacciones del service.
type CalendarServiceInterface interface {
	GetRange(ctx *gin.Context, groupID, callerID int64, from, to time.Time) ([]calendar.CalendarDayResponse, error)
	// CreateAssignment agrega UNA asignación al día que viene en req.Date: no
	// pisa nada de lo que ya haya en esa fecha (§8.1).
	CreateAssignment(ctx *gin.Context, groupID, callerID int64, req calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error)
	// UpdateAssignment edita UNA asignación por su id. No mueve la fecha
	// (§8.2) y el grupo sale de la fila, no de la ruta — las rutas nuevas no
	// lo llevan.
	UpdateAssignment(ctx *gin.Context, assignmentID, callerID int64, req calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error)
	// DeleteAssignment borra UNA asignación por su id, dejando el resto del
	// día intacto.
	DeleteAssignment(ctx *gin.Context, assignmentID, callerID int64) error
	// ClearDay vacía la fecha completa (todas sus asignaciones).
	ClearDay(ctx *gin.Context, groupID, callerID int64, date time.Time) error
	Stamp(ctx *gin.Context, groupID, callerID int64, req calendar.StampRequest) (calendar.CalendarMutationResponse, error)
	Bulk(ctx *gin.Context, groupID, callerID int64, req calendar.BulkRequest) (calendar.CalendarMutationResponse, error)
	BulkClear(ctx *gin.Context, groupID, callerID int64, req calendar.BulkClearRequest) error
	Shift(ctx *gin.Context, groupID, callerID int64, req calendar.ShiftRequest) (calendar.CalendarMutationResponse, error)
	NextSession(ctx *gin.Context, userID int64) (*calendar.NextSessionResponse, error)
	NextPresencialSession(ctx *gin.Context, userID int64) (*calendar.NextPresencialSessionResponse, error)
	MemberCalendar(ctx *gin.Context, userID int64, from, to time.Time) ([]calendar.AggregateCalendarDayResponse, error)
	AdministeredCalendar(ctx *gin.Context, userID int64, from, to time.Time) ([]calendar.AggregateCalendarDayResponse, error)
	SessionInstanceDetail(ctx *gin.Context, id, callerID int64) (*instance.SessionInstanceResponse, error)
	CalendarSummary(ctx *gin.Context, userID int64) ([]calendar.CalendarSummaryItem, error)
}

type calendarClosedDaysError struct {
	dates []string
}

func (e *calendarClosedDaysError) Error() string {
	return fmt.Sprintf("%s: %s", ErrCalendarDayClosed, strings.Join(e.dates, ", "))
}

func (e *calendarClosedDaysError) Unwrap() error { return ErrCalendarDayClosed }

func newCalendarClosedDaysError(dates []string) error {
	if len(dates) == 0 {
		return ErrCalendarDayClosed
	}
	return &calendarClosedDaysError{dates: dates}
}

type calendarTrainingWithoutInstanceError struct {
	dates []string
}

func (e *calendarTrainingWithoutInstanceError) Error() string {
	return fmt.Sprintf("%s: %s", ErrCalendarTrainingWithoutInstance, strings.Join(e.dates, ", "))
}

func (e *calendarTrainingWithoutInstanceError) Unwrap() error {
	return ErrCalendarTrainingWithoutInstance
}

func newCalendarTrainingWithoutInstanceError(dates []string) error {
	if len(dates) == 0 {
		return ErrCalendarTrainingWithoutInstance
	}
	return &calendarTrainingWithoutInstanceError{dates: dates}
}

func isCalendarValidationError(err error) bool {
	for _, target := range []error{
		ErrCalendarInvalidKind, ErrCalendarFieldMismatch, ErrCalendarInvalidCancelTransition,
		ErrCalendarInvalidTimeFormat, ErrCalendarInvalidTimeRange, ErrCalendarSessionNotFound,
		ErrSessionExerciseNotFound, ErrCalendarTrainingWithoutInstance,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

type calendarStampConflictError struct {
	dates []string
}

func (e *calendarStampConflictError) Error() string {
	return fmt.Sprintf("%s: %s", ErrCalendarStampConflict, strings.Join(e.dates, ", "))
}

func (e *calendarStampConflictError) Unwrap() error { return ErrCalendarStampConflict }

type calendarPresencialCollisionError struct {
	conflicts []calendar.PresencialConflict
}

func (e *calendarPresencialCollisionError) Error() string {
	parts := make([]string, 0, len(e.conflicts))
	for _, c := range e.conflicts {
		parts = append(parts, fmt.Sprintf("%s grupo %s (%s) %s-%s", c.Date, c.GroupName, c.TeamName, c.PresencialTimeFrom, c.PresencialTimeTo))
	}
	return fmt.Sprintf("%s: %s", ErrCalendarPresencialCollision, strings.Join(parts, "; "))
}

func (e *calendarPresencialCollisionError) Unwrap() error { return ErrCalendarPresencialCollision }

func newCalendarPresencialCollisionError(conflicts []calendar.PresencialConflict) error {
	if len(conflicts) == 0 {
		return ErrCalendarPresencialCollision
	}
	return &calendarPresencialCollisionError{conflicts: conflicts}
}

// PresencialCollisionConflicts extrae la lista de conflictos de un error de
// colisión presencial (para el body JSON del 409 en el controller).
func PresencialCollisionConflicts(err error) []calendar.PresencialConflict {
	var typed *calendarPresencialCollisionError
	if errors.As(err, &typed) {
		return typed.conflicts
	}
	return nil
}

func presencialTimeHHMM(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format("15:04")
}

func sameCalendarDate(a, b time.Time) bool {
	ya, ma, da := a.Date()
	yb, mb, db := b.Date()
	return ya == yb && ma == mb && da == db
}

// presencialRangesOverlap aplica el overlap medio-abierto de design.md D1:
// colisión sii fromA < toB && fromB < toA (los bordes que se tocan no chocan;
// los strings "HH:MM" comparan lexicográficamente igual que el reloj).
func presencialRangesOverlap(fromA, toA, fromB, toB string) bool {
	return fromA < toB && fromB < toA
}

// findPresencialCollisions detecta colisiones presenciales (D3/D5): días
// presenciales (is_presencial, cualquier kind salvo cancelled) de TODOS los
// grupos activos de los equipos del owner en las fechas pedidas, cruzados
// contra los días candidatos que se van a escribir. Cada colisionante se
// clasifica relativo al/los grupo(s) escrito(s): mismo grupo → intra
// (bloqueante, D5); grupo distinto de equipo distinto → cross (bloqueante);
// grupo distinto del mismo equipo → same (warnings). intra se suma a cross
// en el resultado (ambos bloquean igual). excludeGroupID excluye del
// conjunto EXISTENTE un grupo entero (uso histórico: no es el mecanismo de
// self-exclusion — para eso está excludeDayIDs, que excluye filas puntuales
// por id, el único exclude que los call sites de escritura deben usar hoy
// para no perder la detección intra-grupo). Corre contra el db/tx que recibe
// (evita TOCTOU básico en escrituras transaccionales).
func (s *calendarService) findPresencialCollisions(
	ctx *gin.Context,
	db *gorm.DB,
	ownerID int64,
	excludeGroupID *int64,
	excludeDayIDs []int64,
	dates []time.Time,
	candidates []dbs.GroupAssignment,
) ([]calendar.PresencialConflict, []calendar.PresencialConflict, error) {
	rows, err := s.groupDao.FindByOwnerIDWithTeamName(ctx, ownerID)
	if err != nil {
		return nil, nil, fmt.Errorf("error al buscar grupos del owner: %w", err)
	}
	groupByID := make(map[int64]dbs.Group, len(rows))
	groupIDs := make([]int64, 0, len(rows))
	teamNameByID := make(map[int64]string, len(rows))
	for _, row := range rows {
		groupByID[row.ID] = dbs.Group{ID: row.ID, Name: row.Name, TeamID: row.TeamID}
		groupIDs = append(groupIDs, row.ID)
		if row.TeamName != "" {
			teamNameByID[row.TeamID] = row.TeamName
		}
	}

	existing, err := daos.NewGroupAssignmentDao(db).FindPresencialForGroupsInRange(ctx, groupIDs, dates)
	if err != nil {
		return nil, nil, fmt.Errorf("error al buscar días presenciales: %w", err)
	}

	excludedDaySet := make(map[int64]struct{}, len(excludeDayIDs))
	for _, id := range excludeDayIDs {
		excludedDaySet[id] = struct{}{}
	}
	existingFiltered := make([]dbs.GroupAssignment, 0, len(existing))
	for _, day := range existing {
		if _, skip := excludedDaySet[day.ID]; skip {
			continue
		}
		if excludeGroupID != nil && day.GroupID == *excludeGroupID {
			continue
		}
		existingFiltered = append(existingFiltered, day)
	}
	cross, same := classifyPresencialConflicts(existingFiltered, candidates, groupByID, teamNameByID)
	return cross, same, nil
}

// classifyPresencialConflicts clasifica en memoria (D3/D5) cada día
// colisionante del rango: equipo distinto del candidato que choca → cross
// (bloqueante), mismo equipo pero grupo distinto → same (warnings), **mismo
// grupo** (intra-grupo, D5 de asignaciones-multiples-por-dia) → también
// bloqueante, sumado a cross (no se suprime por el dedup: una fila del mismo
// grupo que choca con otra del mismo grupo es siempre un rechazo duro, nunca
// un warning). cross gana al dedup final. El chequeo mira is_presencial, NO
// kind — una charla presencial (`other`) colisiona con un entrenamiento
// presencial igual que entre dos trainings; `cancelled` nunca participa, ni
// como existente ni como candidato. No toca la DB: la reusan el guard (vía
// findPresencialCollisions) y la lectura batch de AdministeredCalendar, que
// le pasa como filas existentes y candidatos el mismo conjunto ya consultado.
func classifyPresencialConflicts(
	existing []dbs.GroupAssignment,
	candidates []dbs.GroupAssignment,
	groupByID map[int64]dbs.Group,
	teamNameByID map[int64]string,
) ([]calendar.PresencialConflict, []calendar.PresencialConflict) {
	var cross, same []calendar.PresencialConflict
	seen := make(map[string]struct{})
	for _, day := range existing {
		if day.Kind == string(constants.GroupCalendarDayKindCancelled) {
			continue
		}
		dayGroup, ok := groupByID[day.GroupID]
		if !ok {
			continue
		}
		dayFrom := presencialTimeHHMM(day.TimeFrom)
		dayTo := presencialTimeHHMM(day.TimeTo)
		for _, cand := range candidates {
			if !cand.IsPresencial || cand.Kind == string(constants.GroupCalendarDayKindCancelled) {
				continue
			}
			if !sameCalendarDate(cand.Date, day.Date) {
				continue
			}
			candGroup, ok := groupByID[cand.GroupID]
			if !ok {
				continue
			}
			candFrom := presencialTimeHHMM(cand.TimeFrom)
			candTo := presencialTimeHHMM(cand.TimeTo)
			if !presencialRangesOverlap(candFrom, candTo, dayFrom, dayTo) {
				continue
			}
			conflict := calendar.PresencialConflict{
				GroupID:            day.GroupID,
				GroupName:          dayGroup.Name,
				TeamID:             dayGroup.TeamID,
				TeamName:           teamNameByID[dayGroup.TeamID],
				Date:               day.Date.Format("2006-01-02"),
				PresencialTimeFrom: dayFrom,
				PresencialTimeTo:   dayTo,
			}
			// Clasificar ANTES de deduplicar: el mismo día colisionante puede
			// chocar con candidatos de equipos distintos, y un cross no debe
			// ser suprimido solo porque un candidato same-team pasó primero.
			// Mismo grupo → intra, forzado a bloqueante (D5): la restricción
			// es física (el cuerpo del corredor en un lugar a la vez), no
			// depende del equipo.
			classification := "same"
			if cand.GroupID == day.GroupID {
				classification = "intra"
			} else if candGroup.TeamID != dayGroup.TeamID {
				classification = "cross"
			}
			key := fmt.Sprintf("%d|%s|%s|%s|%s", conflict.GroupID, conflict.Date, conflict.PresencialTimeFrom, conflict.PresencialTimeTo, classification)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			if classification == "cross" || classification == "intra" {
				cross = append(cross, conflict)
			} else {
				same = append(same, conflict)
			}
		}
	}
	return cross, same
}

// presencialCandidates filtra las filas que quedan presenciales (D5: mira
// is_presencial, no kind — una charla presencial, other, dispara la
// detección igual que un training presencial): solo esas disparan la
// detección; un día que deja de ser presencial, se borra o se cancela nunca
// participa.
func presencialCandidates(rows []dbs.GroupAssignment) []dbs.GroupAssignment {
	candidates := make([]dbs.GroupAssignment, 0, len(rows))
	for _, r := range rows {
		if r.IsPresencial && r.Kind != string(constants.GroupCalendarDayKindCancelled) {
			candidates = append(candidates, r)
		}
	}
	return candidates
}

// groupPresencialByDate agrupa, por fecha (YYYY-MM-DD), las filas candidatas
// a colisión de lectura: presenciales y no canceladas (D5/Ruling E16.2 — mira
// is_presencial, no kind, igual que presencialCandidates). La usan
// AdministeredCalendar y MemberCalendar sobre el mismo conjunto de filas que
// ya trajeron de FindForGroupsInRange, sin query extra.
func groupPresencialByDate(days []dbs.GroupAssignment) map[string][]dbs.GroupAssignment {
	byDate := make(map[string][]dbs.GroupAssignment)
	for _, d := range days {
		if d.IsPresencial && d.Kind != string(constants.GroupCalendarDayKindCancelled) {
			key := d.Date.Format("2006-01-02")
			byDate[key] = append(byDate[key], d)
		}
	}
	return byDate
}

// collisionsByDayID calcula, en memoria y sin ninguna query, el
// presencial_collision de cada fila de `days` que colisiona con otra fila
// presencial de la misma fecha en el conjunto (design.md D8 /
// AdministeredCalendar, Ruling E16.1: replicado tal cual para MemberCalendar
// — misma lógica, el único cambio real entre los dos call sites es qué
// conjunto de grupos entró en `days` antes de llegar acá).
//
// Agrupa por fecha, ordena por horario para reproducir el orden de la query
// que reemplaza (date, presencial_time_from), corre
// classifyPresencialConflicts por fecha con ≥2 presenciales, dedupea
// colisionantes que aparecieron en cross y same a la vez, y recalcula por
// fila final si el conjunto de colisionantes la deja en "cross_team" (algún
// colisionante de otro equipo, gana sobre same) o "same_team" (todos del
// mismo equipo). groupByID/teamNameByID deben cubrir TODOS los group_id que
// aparecen en `days` — en MemberCalendar eso incluye grupos de equipos y
// dueños distintos, a diferencia de AdministeredCalendar donde todos
// comparten dueño.
func collisionsByDayID(days []dbs.GroupAssignment, groupByID map[int64]dbs.Group, teamNameByID map[int64]string) map[int64]*calendar.PresencialCollision {
	presencialByDate := groupPresencialByDate(days)
	for _, presencialDays := range presencialByDate {
		sort.Slice(presencialDays, func(i, j int) bool {
			return presencialTimeHHMM(presencialDays[i].TimeFrom) < presencialTimeHHMM(presencialDays[j].TimeFrom)
		})
	}
	collisionByDayID := make(map[int64]*calendar.PresencialCollision)
	for _, presencialDays := range presencialByDate {
		if len(presencialDays) < 2 {
			continue // sin otro día presencial esa fecha no hay colisión posible
		}
		cross, same := classifyPresencialConflicts(presencialDays, presencialDays, groupByID, teamNameByID)
		allConflicts := append(cross, same...)
		// Dedup: un colisionante puede aparecer en cross y same a la vez
		// (chocó con candidatos de equipos distintos); queda una fila por
		// grupo+horario y la clasificación se recalcula por día abajo.
		uniqueConflicts := make([]calendar.PresencialConflict, 0, len(allConflicts))
		seenConflict := make(map[string]struct{}, len(allConflicts))
		for _, c := range allConflicts {
			key := fmt.Sprintf("%d|%s|%s", c.GroupID, c.PresencialTimeFrom, c.PresencialTimeTo)
			if _, dup := seenConflict[key]; dup {
				continue
			}
			seenConflict[key] = struct{}{}
			uniqueConflicts = append(uniqueConflicts, c)
		}
		for _, d := range presencialDays {
			group := groupByID[d.GroupID]
			dayFrom := presencialTimeHHMM(d.TimeFrom)
			dayTo := presencialTimeHHMM(d.TimeTo)
			conflicts := make([]calendar.PresencialConflict, 0, len(uniqueConflicts))
			isCross := false
			for _, c := range uniqueConflicts {
				if c.GroupID == d.GroupID {
					continue
				}
				if !presencialRangesOverlap(dayFrom, dayTo, c.PresencialTimeFrom, c.PresencialTimeTo) {
					continue
				}
				conflicts = append(conflicts, c)
				if c.TeamID != group.TeamID {
					isCross = true
				}
			}
			if len(conflicts) == 0 {
				continue
			}
			collisionType := "same_team"
			if isCross {
				collisionType = "cross_team"
			}
			collisionByDayID[d.ID] = &calendar.PresencialCollision{
				Type:      collisionType,
				Conflicts: conflicts,
			}
		}
	}
	return collisionByDayID
}

// detectPresencialCollisions corre findPresencialCollisions solo si hay
// candidatos, derivando las fechas de ellos. Devuelve cross (bloqueantes) y
// same (warnings) ya clasificados.
func (s *calendarService) detectPresencialCollisions(
	ctx *gin.Context, db *gorm.DB, ownerID int64, excludeGroupID *int64, excludeDayIDs []int64, candidates []dbs.GroupAssignment,
) ([]calendar.PresencialConflict, []calendar.PresencialConflict, error) {
	if len(candidates) == 0 {
		return nil, nil, nil
	}
	dates := make([]time.Time, 0, len(candidates))
	for _, c := range candidates {
		dates = append(dates, c.Date)
	}
	return s.findPresencialCollisions(ctx, db, ownerID, excludeGroupID, excludeDayIDs, dates, candidates)
}

type calendarService struct {
	calendarDao     daos.GroupAssignmentDaoInterface
	groupDao        daos.GroupDaoInterface
	teamDao         daos.TeamDaoInterface
	groupUserDao    daos.GroupUserDaoInterface
	teamUserDao     daos.TeamUserDaoInterface
	trainingPlanDao daos.TrainingPlanDaoInterface
	planActivityDao daos.PlanActivityDaoInterface
	sessionDao      daos.SessionDaoInterface
	db              *gorm.DB
}

func NewCalendarService(
	calendarDao daos.GroupAssignmentDaoInterface,
	groupDao daos.GroupDaoInterface,
	teamDao daos.TeamDaoInterface,
	groupUserDao daos.GroupUserDaoInterface,
	teamUserDao daos.TeamUserDaoInterface,
	trainingPlanDao daos.TrainingPlanDaoInterface,
	planActivityDao daos.PlanActivityDaoInterface,
	sessionDao daos.SessionDaoInterface,
	db *gorm.DB,
) CalendarServiceInterface {
	return &calendarService{
		calendarDao: calendarDao, groupDao: groupDao, teamDao: teamDao, groupUserDao: groupUserDao,
		teamUserDao: teamUserDao, trainingPlanDao: trainingPlanDao, planActivityDao: planActivityDao, sessionDao: sessionDao, db: db,
	}
}

// isGroupOwner devuelve nil si callerID es el entrenador dueño del equipo del grupo.
func (s *calendarService) isGroupOwner(ctx *gin.Context, groupID, callerID int64) error {
	group, err := s.groupDao.FindWithTeamOwnerByID(ctx, groupID)
	if err != nil {
		return fmt.Errorf("error al buscar grupo")
	}
	if group == nil {
		return ErrCalendarGroupNotFound
	}
	if group.OwnerID == nil || *group.OwnerID != callerID {
		return ErrCalendarForbidden
	}
	return nil
}

// isGroupOwnerOrMember devuelve nil si callerID es el dueño o un miembro
// activo del grupo (lectura, spec §4).
func (s *calendarService) isGroupOwnerOrMember(ctx *gin.Context, groupID, callerID int64) error {
	if err := s.isGroupOwner(ctx, groupID, callerID); err == nil {
		return nil
	} else if !errors.Is(err, ErrCalendarForbidden) {
		return err
	}
	member, err := s.groupUserDao.FindByGroupAndUser(ctx, groupID, callerID)
	if err != nil {
		return fmt.Errorf("error al validar membresía")
	}
	if member == nil {
		return ErrCalendarForbidden
	}
	return nil
}

// isCalendarDayClosed applies the calendar's date/time rule to a stored day.
// It is a write guard now; it no longer decides whether catalog content must
// be cloned.
//
// Las fechas del calendario son fechas de pared argentinas, no instantes UTC.
// Por eso "hoy" se calcula en America/Argentina/Cordoba: un request entre las
// 21:00 y 23:59 de Argentina no puede tratar como pasado el día siguiente UTC.
// Todo el día de hoy es escribible hasta la medianoche argentina, incluso si
// el entrenamiento presencial ya empezó. La única excepción para fechas
// pasadas sigue siendo SEEDING_ENABLED (design.md D14).
func isCalendarDayClosed(day dbs.GroupAssignment, now time.Time) bool {
	today := gametime.DateOnly(now)
	dayDate := time.Date(day.Date.Year(), day.Date.Month(), day.Date.Day(), 0, 0, 0, 0, gametime.Location)
	if dayDate.Before(today) {
		return !config.SeedingEnabled()
	}
	return false
}

// logSeededPastWrite deja rastro de cada escritura que el flag de seeding dejó
// pasar sobre fechas pasadas: usuario, plan y fechas afectadas. Sin esto el flag
// es invisible en los logs y no hay forma de auditar qué tocó cada corrida del
// seed — que es justamente lo que un flag de este tipo necesita.
func logSeededPastWrite(ctx *gin.Context, callerID, groupID int64, dates []time.Time, planID *int64, now time.Time) {
	if !config.SeedingEnabled() {
		return
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	past := make([]string, 0, len(dates))
	for _, date := range dates {
		if date.Before(today) {
			past = append(past, date.Format("2006-01-02"))
		}
	}
	if len(past) == 0 {
		return
	}
	customlogger.Warn(ctx, "calendar write on past dates allowed by seeding",
		customlogger.Tag("caller_id", fmt.Sprintf("%d", callerID)),
		customlogger.Tag("group_id", fmt.Sprintf("%d", groupID)),
		customlogger.Tag("plan_id", planIDTag(planID)),
		customlogger.Tag("dates", strings.Join(past, ",")))
}

func planIDTag(planID *int64) string {
	if planID == nil {
		return ""
	}
	return fmt.Sprintf("%d", *planID)
}

func existingPlanID(day *dbs.GroupAssignment) *int64 {
	if day == nil {
		return nil
	}
	return day.SourcePlanID
}

// validateDayFields valida el request contra el kind actual del día.
// hasExistingInstance indica si el día ya tiene una SessionInstance propia:
// con training y session_id nil, la instancia existente se conserva (no es
// error); solo sin instancia previa se exige session_id.
func (s *calendarService) validateDayFields(req calendar.CalendarDayRequest, currentKind string, hasExistingInstance bool) error {
	if !constants.IsValidGroupCalendarDayKind(req.Kind) {
		return ErrCalendarInvalidKind
	}
	switch req.Kind {
	case string(constants.GroupCalendarDayKindOther):
		if req.OtherName == nil {
			return ErrCalendarFieldMismatch
		}
	case string(constants.GroupCalendarDayKindTraining):
		if req.SessionID == nil && !hasExistingInstance {
			return ErrCalendarFieldMismatch
		}
	case string(constants.GroupCalendarDayKindCancelled):
		if req.CancelledReason == nil {
			return ErrCalendarFieldMismatch
		}
		if currentKind != string(constants.GroupCalendarDayKindTraining) {
			return ErrCalendarInvalidCancelTransition
		}
	}
	// El horario (time_from/time_to) es independiente del kind y de
	// is_presencial: una asincrónica puede llevar ventana horaria igual que
	// una presencial, y una "other" presencial también la necesita. Lo único
	// que sigue atado es la otra dirección: is_presencial: true exige los
	// dos horarios Y la ubicación (más abajo). Por eso la ventana se valida
	// sola, antes de mirar is_presencial — half-especificada (solo desde o
	// solo hasta) es inválida para cualquier kind/presencial, porque un
	// endpoint del rango sin el otro no tiene ningún significado.
	if (req.TimeFrom == nil) != (req.TimeTo == nil) {
		return ErrCalendarFieldMismatch
	}
	if req.TimeFrom != nil && req.TimeTo != nil {
		from, err := time.Parse("15:04", *req.TimeFrom)
		if err != nil {
			return ErrCalendarInvalidTimeFormat
		}
		to, err := time.Parse("15:04", *req.TimeTo)
		if err != nil {
			return ErrCalendarInvalidTimeFormat
		}
		// to > from estricto: [from, to) semiabierto, mismos horarios se
		// rechazan (una ventana de duración cero no es una ventana).
		if !to.After(from) {
			return ErrCalendarInvalidTimeRange
		}
	}
	isPresencial := req.IsPresencial != nil && *req.IsPresencial
	if isPresencial && (req.TimeFrom == nil || req.TimeTo == nil || req.Location == nil) {
		return ErrCalendarFieldMismatch
	}
	return nil
}

func (s *calendarService) buildRow(ctx *gin.Context, groupID int64, date time.Time, req calendar.CalendarDayRequest) (*dbs.GroupAssignment, error) {
	row := &dbs.GroupAssignment{GroupID: groupID, Date: date, Kind: req.Kind}
	switch req.Kind {
	case string(constants.GroupCalendarDayKindOther):
		row.OtherName = req.OtherName
	case string(constants.GroupCalendarDayKindCancelled):
		row.CancelledReason = req.CancelledReason
	}
	// El horario se guarda si vino, sin importar is_presencial: una
	// asincrónica con ventana horaria la conserva igual que una presencial.
	// validateDayFields ya garantizó que los dos vienen juntos o ninguno.
	if req.TimeFrom != nil && req.TimeTo != nil {
		parsedFrom, err := time.Parse("15:04", *req.TimeFrom)
		if err != nil {
			return nil, fmt.Errorf("time_from debe tener formato HH:MM")
		}
		parsedTo, err := time.Parse("15:04", *req.TimeTo)
		if err != nil {
			return nil, fmt.Errorf("time_to debe tener formato HH:MM")
		}
		row.TimeFrom = &parsedFrom
		row.TimeTo = &parsedTo
	}
	if req.IsPresencial != nil && *req.IsPresencial {
		row.IsPresencial = true
		locationJSON, err := jsonMarshalLocation(req.Location)
		if err != nil {
			return nil, err
		}
		row.Location = locationJSON
	}
	return row, nil
}

// calendarRequestFromPlanActivity (antes calendarRequestFromPlanDay) traduce
// una fila de PlanActivity a un CalendarDayRequest para el stamp. Sin kind
// "rest": una plantilla sin actividades en un sequence_no no genera ninguna
// fila para ese slot (ver el loop que construye `idx`/`targetDates` en
// Stamp, que solo itera sobre filas de planDays — un slot vacío no aparece
// ahí, así que nunca llega a esta función ni produce contenido fantasma).
func calendarRequestFromPlanActivity(day dbs.PlanActivity) (calendar.CalendarDayRequest, error) {
	req := calendar.CalendarDayRequest{Kind: day.Kind, SessionID: day.SessionID, OtherName: day.OtherName}
	if day.DefaultPresencial {
		isPresencial := true
		req.IsPresencial = &isPresencial
		if day.DefaultTimeFrom != nil {
			from := day.DefaultTimeFrom.UTC().Format("15:04")
			req.TimeFrom = &from
		}
		if day.DefaultTimeTo != nil {
			to := day.DefaultTimeTo.UTC().Format("15:04")
			req.TimeTo = &to
		}
		if day.DefaultLocation != nil {
			location, err := jsonUnmarshalLocation(*day.DefaultLocation)
			if err != nil {
				return calendar.CalendarDayRequest{}, ErrCalendarFieldMismatch
			}
			req.Location = location
		}
	}
	return req, nil
}

// instantiateSession copies catalog content into the instance tables. The
// caller supplies the transaction so every row created for one calendar save
// participates in the same atomic operation.
func (s *calendarService) instantiateSession(ctx *gin.Context, tx *gorm.DB, sessionID int64) (*dbs.SessionInstance, error) {
	sessionDao := daos.NewSessionDao(tx)
	sessionExerciseDao := daos.NewSessionExerciseDao(tx)
	exerciseDao := daos.NewExerciseDao(tx)
	sessionInstanceDao := daos.NewSessionInstanceDao(tx)
	exerciseInstanceDao := daos.NewExerciseInstanceDao(tx)
	linkInstanceDao := daos.NewSessionExerciseInstanceDao(tx)

	catalogSession, err := sessionDao.FindByID(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("error al buscar sesión para instanciar: %w", err)
	}
	if catalogSession == nil {
		return nil, ErrCalendarSessionNotFound
	}
	catalogLinks, err := sessionExerciseDao.FindBySession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("error al buscar ejercicios para instanciar: %w", err)
	}

	result := &dbs.SessionInstance{
		Name: catalogSession.Name, Description: catalogSession.Description,
		SourceSessionID: &sessionID,
	}
	if err := sessionInstanceDao.Create(ctx, result); err != nil {
		return nil, fmt.Errorf("error al crear sesión instancia: %w", err)
	}
	for _, catalogLink := range catalogLinks {
		catalogExercise, err := exerciseDao.FindByID(ctx, catalogLink.ExerciseID)
		if err != nil {
			return nil, fmt.Errorf("error al buscar ejercicio para instanciar: %w", err)
		}
		if catalogExercise == nil {
			return nil, fmt.Errorf("%w: %d", ErrSessionExerciseNotFound, catalogLink.ExerciseID)
		}
		exerciseInstance := &dbs.ExerciseInstance{
			Name: catalogExercise.Name, Description: catalogExercise.Description, Kind: catalogExercise.Kind,
			Intensity: catalogExercise.Intensity, Minutes: catalogExercise.Minutes, DistanceM: catalogExercise.DistanceM,
			SpeedKph: catalogExercise.SpeedKph, MuscleGroup: catalogExercise.MuscleGroup, VideoURL: catalogExercise.VideoURL,
			SourceExerciseID: &catalogLink.ExerciseID,
		}
		if err := exerciseInstanceDao.Create(ctx, exerciseInstance); err != nil {
			return nil, fmt.Errorf("error al crear ejercicio instancia: %w", err)
		}
		linkInstance := &dbs.SessionExerciseInstance{
			SessionInstanceID: result.ID, ExerciseInstanceID: exerciseInstance.ID,
			Role: catalogLink.Role, RepeatCount: catalogLink.RepeatCount, RestMinutes: catalogLink.RestMinutes,
		}
		if err := linkInstanceDao.Create(ctx, linkInstance); err != nil {
			return nil, fmt.Errorf("error al crear vínculo de ejercicio instancia: %w", err)
		}
	}
	return result, nil
}

// instantiateSessionsBatch es la versión multi-día de instantiateSession
// (design.md D6): una consulta por tabla del catálogo y un INSERT por tabla
// de instancia, alineados por posición. Cada día trae su copia completa (no
// se deduplica); los nil del input corresponden a días que conservan su
// instancia y quedan nil en el output.
func (s *calendarService) instantiateSessionsBatch(ctx *gin.Context, tx *gorm.DB, sessionIDs []*int64) ([]*int64, error) {
	requestedByInput := make([]int, len(sessionIDs))
	requests := make([]int64, 0, len(sessionIDs))
	for i, id := range sessionIDs {
		requestedByInput[i] = -1
		if id != nil {
			requestedByInput[i] = len(requests)
			requests = append(requests, *id)
		}
	}
	out := make([]*int64, len(sessionIDs))
	if len(requests) == 0 {
		return out, nil
	}
	sessionDao := daos.NewSessionDao(tx)
	sessionExerciseDao := daos.NewSessionExerciseDao(tx)
	exerciseDao := daos.NewExerciseDao(tx)
	sessionInstanceDao := daos.NewSessionInstanceDao(tx)
	exerciseInstanceDao := daos.NewExerciseInstanceDao(tx)
	linkInstanceDao := daos.NewSessionExerciseInstanceDao(tx)

	catalogSessions, err := sessionDao.FindByIDs(ctx, requests)
	if err != nil {
		return nil, fmt.Errorf("error al buscar sesión para instanciar: %w", err)
	}
	sessionsByID := make(map[int64]*dbs.Session, len(catalogSessions))
	for i := range catalogSessions {
		sessionsByID[catalogSessions[i].ID] = &catalogSessions[i]
	}
	for _, sessionID := range requests {
		if _, ok := sessionsByID[sessionID]; !ok {
			return nil, ErrCalendarSessionNotFound
		}
	}
	catalogLinks, err := sessionExerciseDao.FindBySessions(ctx, requests)
	if err != nil {
		return nil, fmt.Errorf("error al buscar ejercicios para instanciar: %w", err)
	}
	linksBySession := make(map[int64][]dbs.SessionExercise, len(sessionsByID))
	for _, link := range catalogLinks {
		linksBySession[link.SessionID] = append(linksBySession[link.SessionID], link)
	}
	catalogExerciseIDs := make([]int64, 0, len(catalogLinks))
	seenExercises := make(map[int64]struct{}, len(catalogLinks))
	for _, link := range catalogLinks {
		if _, dup := seenExercises[link.ExerciseID]; !dup {
			seenExercises[link.ExerciseID] = struct{}{}
			catalogExerciseIDs = append(catalogExerciseIDs, link.ExerciseID)
		}
	}
	catalogExercises, err := exerciseDao.FindByIDs(ctx, catalogExerciseIDs)
	if err != nil {
		return nil, fmt.Errorf("error al buscar ejercicio para instanciar: %w", err)
	}
	exercisesByID := make(map[int64]*dbs.Exercise, len(catalogExercises))
	for i := range catalogExercises {
		exercisesByID[catalogExercises[i].ID] = &catalogExercises[i]
	}
	for _, sessionID := range requests {
		for _, link := range linksBySession[sessionID] {
			if _, ok := exercisesByID[link.ExerciseID]; !ok {
				return nil, fmt.Errorf("%w: %d", ErrSessionExerciseNotFound, link.ExerciseID)
			}
		}
	}

	instanceRows := make([]*dbs.SessionInstance, 0, len(requests))
	for _, sessionID := range requests {
		catalogSession := sessionsByID[sessionID]
		sourceID := sessionID
		instanceRows = append(instanceRows, &dbs.SessionInstance{
			Name: catalogSession.Name, Description: catalogSession.Description,
			SourceSessionID: &sourceID,
		})
	}
	if err := sessionInstanceDao.CreateBatch(ctx, instanceRows); err != nil {
		return nil, fmt.Errorf("error al crear sesión instancia: %w", err)
	}

	type linkSlot struct{ sessionIndex, linkIndex int }
	exerciseRows := make([]*dbs.ExerciseInstance, 0, len(catalogLinks)*len(requests))
	slots := make([]linkSlot, 0, len(catalogLinks)*len(requests))
	for sessionIndex, sessionID := range requests {
		for linkIndex, catalogLink := range linksBySession[sessionID] {
			catalogExercise := exercisesByID[catalogLink.ExerciseID]
			sourceID := catalogLink.ExerciseID
			exerciseRows = append(exerciseRows, &dbs.ExerciseInstance{
				Name: catalogExercise.Name, Description: catalogExercise.Description, Kind: catalogExercise.Kind,
				Intensity: catalogExercise.Intensity, Minutes: catalogExercise.Minutes, DistanceM: catalogExercise.DistanceM,
				SpeedKph: catalogExercise.SpeedKph, MuscleGroup: catalogExercise.MuscleGroup, VideoURL: catalogExercise.VideoURL,
				SourceExerciseID: &sourceID,
			})
			slots = append(slots, linkSlot{sessionIndex: sessionIndex, linkIndex: linkIndex})
		}
	}
	if err := exerciseInstanceDao.CreateBatch(ctx, exerciseRows); err != nil {
		return nil, fmt.Errorf("error al crear ejercicio instancia: %w", err)
	}

	linkRows := make([]*dbs.SessionExerciseInstance, 0, len(exerciseRows))
	for slotIndex, entry := range slots {
		catalogLink := linksBySession[requests[entry.sessionIndex]][entry.linkIndex]
		linkRows = append(linkRows, &dbs.SessionExerciseInstance{
			SessionInstanceID:  instanceRows[entry.sessionIndex].ID,
			ExerciseInstanceID: exerciseRows[slotIndex].ID,
			Role:               catalogLink.Role, RepeatCount: catalogLink.RepeatCount, RestMinutes: catalogLink.RestMinutes,
		})
	}
	if err := linkInstanceDao.CreateBatch(ctx, linkRows); err != nil {
		return nil, fmt.Errorf("error al crear vínculo de ejercicio instancia: %w", err)
	}

	for i := range sessionIDs {
		if requestedByInput[i] >= 0 {
			id := instanceRows[requestedByInput[i]].ID
			out[i] = &id
		}
	}
	return out, nil
}

func (s *calendarService) sessionInstanceResponse(ctx *gin.Context, database *gorm.DB, id *int64) (*instance.SessionInstanceResponse, error) {
	if id == nil {
		return nil, nil
	}
	if database == nil {
		// Unit tests that exercise calendar row mapping can use a nil DB for
		// rows whose instance detail is supplied only by the integration path.
		return nil, nil
	}
	sessionInstance, err := daos.NewSessionInstanceDao(database).FindByID(ctx, *id)
	if err != nil {
		return nil, err
	}
	if sessionInstance == nil {
		return nil, fmt.Errorf("sesión instancia %d no encontrada", *id)
	}
	return s.sessionInstanceResponseFromRow(ctx, database, sessionInstance)
}

// sessionInstanceResponseFromRow arma el detalle reutilizando una fila de
// instancia ya leída, para no duplicar el FindByID en SessionInstanceDetail.
func (s *calendarService) sessionInstanceResponseFromRow(ctx *gin.Context, database *gorm.DB, sessionInstance *dbs.SessionInstance) (*instance.SessionInstanceResponse, error) {
	if sessionInstance == nil {
		return nil, nil
	}
	linkDao := daos.NewSessionExerciseInstanceDao(database)
	exerciseDao := daos.NewExerciseInstanceDao(database)
	links, err := linkDao.FindBySessionInstance(ctx, sessionInstance.ID)
	if err != nil {
		return nil, err
	}
	exerciseIDs := make([]int64, len(links))
	for i, link := range links {
		exerciseIDs[i] = link.ExerciseInstanceID
	}
	exercises, err := exerciseDao.FindByIDs(ctx, exerciseIDs)
	if err != nil {
		return nil, err
	}
	response, err := instance.NewSessionResponse(*sessionInstance, links, exercises)
	if err != nil {
		return nil, err
	}
	return &response, nil
}

// SessionInstanceDetail devuelve el shape completo de una instancia a partir
// de solo su id (session-instance-detail D1/D3): 404 si no existe, 403 si el
// caller no tiene el vínculo dual de D2 (día del grupo propio/equipo propio,
// o feedback activo donde es atleta/reportante/owner).
func (s *calendarService) SessionInstanceDetail(ctx *gin.Context, id, callerID int64) (*instance.SessionInstanceResponse, error) {
	if s.db == nil {
		return nil, errors.New("no hay DB disponible")
	}
	dao := daos.NewSessionInstanceDao(s.db)
	sessionInstance, err := dao.FindByID(ctx, id)
	if err != nil {
		customlogger.Error(ctx, "error finding session instance for detail", err, customlogger.TagMethod("SessionInstanceDetail"))
		return nil, fmt.Errorf("error al buscar sesión instancia: %w", err)
	}
	if sessionInstance == nil {
		return nil, ErrCalendarInstanceNotFound
	}
	access, err := dao.HasInstanceAccess(ctx, id, callerID)
	if err != nil {
		customlogger.Error(ctx, "error checking session instance access", err, customlogger.TagMethod("SessionInstanceDetail"))
		return nil, fmt.Errorf("error al chequear acceso a sesión instancia: %w", err)
	}
	if !access {
		return nil, ErrCalendarForbidden
	}
	response, err := s.sessionInstanceResponseFromRow(ctx, s.db, sessionInstance)
	if err != nil {
		return nil, err
	}
	// Gap 26 D8: el detalle resuelve el estado presencial vía D6 (día por
	// instancia); los paths de calendario no lo setean (omitempty).
	day, err := s.calendarDao.FindBySessionInstanceID(ctx, id)
	if err != nil {
		customlogger.Error(ctx, "error finding presencial day for detail", err, customlogger.TagMethod("SessionInstanceDetail"))
		return nil, fmt.Errorf("error al buscar día presencial de la instancia: %w", err)
	}
	instance.ApplyPresencialState(response, day)
	return response, nil
}

// deleteSupersededInstance follows D10 and keeps an instance orphaned when
// feedback already points to either the session or one of its exercises.
func (s *calendarService) deleteSupersededInstance(ctx *gin.Context, tx *gorm.DB, id int64) error {
	if id == 0 {
		return nil
	}
	sessionInstanceDao := daos.NewSessionInstanceDao(tx)
	linkDao := daos.NewSessionExerciseInstanceDao(tx)
	exerciseDao := daos.NewExerciseInstanceDao(tx)
	hasFeedback, err := sessionInstanceDao.HasFeedback(ctx, id)
	if err != nil {
		return err
	}
	links, err := linkDao.FindBySessionInstance(ctx, id)
	if err != nil {
		return err
	}
	if hasFeedback {
		return nil
	}
	for _, link := range links {
		hasFeedback, err := exerciseDao.HasFeedback(ctx, link.ExerciseInstanceID)
		if err != nil {
			return err
		}
		if hasFeedback {
			return nil
		}
	}
	if err := linkDao.DeleteBySessionInstance(ctx, id); err != nil {
		return err
	}
	for _, link := range links {
		if err := exerciseDao.Delete(ctx, link.ExerciseInstanceID); err != nil {
			return err
		}
	}
	return sessionInstanceDao.Delete(ctx, id)
}

// deleteSupersededInstances es el lote de deleteSupersededInstance (design.md
// D6c) con semántica D10 por instancia idéntica: preservar si la sesión O
// cualquiera de sus ejercicios tiene feedback activo. Queries fijas: 1 de
// feedback por sesión, 1 de links de las no protegidas, 1 de feedback por
// ejercicio, y deletes con IN de links/ejercicios/sesiones de las realmente
// borrables (hijo→padre). Cualquier error sube y tumba la tx (rollback).
func (s *calendarService) deleteSupersededInstances(ctx *gin.Context, tx *gorm.DB, ids []int64) error {
	// Dedupe: dos días no comparten instancia (FindBySessionInstanceID espera
	// un único día por instancia), pero la entrada llega de loops por fecha.
	batchIDs := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			batchIDs = append(batchIDs, id)
		}
	}
	if len(batchIDs) == 0 {
		return nil
	}
	sessionInstanceDao := daos.NewSessionInstanceDao(tx)
	linkDao := daos.NewSessionExerciseInstanceDao(tx)
	exerciseDao := daos.NewExerciseInstanceDao(tx)

	sessionFeedback, err := sessionInstanceDao.HasFeedbackByIDs(ctx, batchIDs)
	if err != nil {
		return err
	}
	protected := make(map[int64]struct{}, len(sessionFeedback))
	for _, id := range sessionFeedback {
		protected[id] = struct{}{}
	}
	candidates := make([]int64, 0, len(batchIDs))
	for _, id := range batchIDs {
		if _, ok := protected[id]; !ok {
			candidates = append(candidates, id)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	links, err := linkDao.FindBySessionInstances(ctx, candidates)
	if err != nil {
		return err
	}
	exerciseIDs := make([]int64, 0, len(links))
	for _, link := range links {
		exerciseIDs = append(exerciseIDs, link.ExerciseInstanceID)
	}
	exerciseFeedback, err := exerciseDao.HasFeedbackByIDs(ctx, exerciseIDs)
	if err != nil {
		return err
	}
	// El feedback de un ejercicio protege su propia sesión (D10); los ids de
	// feedback son de otra tabla, no entran al set por id de sesión.
	protectedByExercise := make(map[int64]struct{}, len(exerciseFeedback))
	for _, id := range exerciseFeedback {
		protectedByExercise[id] = struct{}{}
	}
	for _, link := range links {
		if _, ok := protectedByExercise[link.ExerciseInstanceID]; ok {
			protected[link.SessionInstanceID] = struct{}{}
		}
	}
	deletable := make([]int64, 0, len(candidates))
	for _, id := range candidates {
		if _, ok := protected[id]; !ok {
			deletable = append(deletable, id)
		}
	}
	if len(deletable) == 0 {
		return nil
	}
	deleteExerciseIDs := make([]int64, 0, len(deletable))
	seenExercises := make(map[int64]struct{}, len(links))
	for _, link := range links {
		if _, ok := protected[link.SessionInstanceID]; ok {
			continue
		}
		if _, dup := seenExercises[link.ExerciseInstanceID]; !dup {
			seenExercises[link.ExerciseInstanceID] = struct{}{}
			deleteExerciseIDs = append(deleteExerciseIDs, link.ExerciseInstanceID)
		}
	}
	if err := linkDao.DeleteBySessionInstances(ctx, deletable); err != nil {
		return err
	}
	if err := exerciseDao.DeleteByIDs(ctx, deleteExerciseIDs); err != nil {
		return err
	}
	return sessionInstanceDao.DeleteByIDs(ctx, deletable)
}

func closedDayForRequest(existing *dbs.GroupAssignment, candidate *dbs.GroupAssignment, now time.Time) bool {
	if existing != nil {
		return isCalendarDayClosed(*existing, now)
	}
	return candidate != nil && isCalendarDayClosed(*candidate, now)
}

func (s *calendarService) GetRange(ctx *gin.Context, groupID, callerID int64, from, to time.Time) ([]calendar.CalendarDayResponse, error) {
	if err := s.isGroupOwnerOrMember(ctx, groupID, callerID); err != nil {
		return nil, err
	}
	days, err := s.calendarDao.FindByGroupAndRange(ctx, groupID, from, to)
	if err != nil {
		customlogger.Error(ctx, "error listing calendar range", err, customlogger.TagMethod("GetRange"))
		return nil, fmt.Errorf("error al listar calendario")
	}
	return s.toCalendarDayResponses(ctx, days)
}

// CreateAssignment agrega UNA asignación a la fecha de req.Date. No lee ni
// pisa lo que el día ya tenga: con N asignaciones por fecha, crear es siempre
// agregar (§8.1). Position sale de max(position)+1 del día (§7.4).
func (s *calendarService) CreateAssignment(ctx *gin.Context, groupID, callerID int64, req calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error) {
	if err := s.isGroupOwner(ctx, groupID, callerID); err != nil {
		return nil, err
	}
	if req.Date == nil || *req.Date == "" {
		return nil, ErrCalendarInvalidDate
	}
	date, err := time.Parse("2006-01-02", *req.Date)
	if err != nil {
		return nil, ErrCalendarInvalidDate
	}
	// Una asignación nueva no tiene kind previo ni instancia previa: cancelled
	// sigue siendo alcanzable solo editando una training (§8.2).
	if err := s.validateDayFields(req, "", false); err != nil {
		return nil, err
	}
	row, err := s.buildRow(ctx, groupID, date, req)
	if err != nil {
		return nil, err
	}
	if isCalendarDayClosed(*row, time.Now()) {
		return nil, newCalendarClosedDaysError([]string{date.Format("2006-01-02")})
	}
	logSeededPastWrite(ctx, callerID, groupID, []time.Time{date}, nil, time.Now())
	if s.db == nil {
		return s.createAssignmentMock(ctx, groupID, row)
	}
	var saved dbs.GroupAssignment
	var sameWarnings []calendar.PresencialConflict
	err = s.db.Transaction(func(tx *gorm.DB) error {
		txCalendarDao := daos.NewGroupAssignmentDao(tx)
		// D5: si la fila queda presencial (cualquier kind salvo cancelled —
		// el chequeo mira is_presencial, no kind), detectar colisiones antes
		// de escribir (el rollback hace all-or-nothing). force NO bypassa la
		// colisión cross ni la intra-grupo (design.md Non-Goals; spec: "sin
		// forma de forzar").
		if row.IsPresencial && row.Kind != string(constants.GroupCalendarDayKindCancelled) {
			// excludeGroupID: nil — una asignación NUEVA (CreateAssignment)
			// todavía no tiene fila propia en la DB, así que no hay nada que
			// auto-excluir por id; dejar el grupo afuera del conjunto
			// existente escondería exactamente la colisión intra-grupo (D5)
			// que esta fila puede tener contra otra presencial YA guardada
			// del mismo grupo.
			cross, same, derr := s.detectPresencialCollisions(ctx, tx, callerID, nil, nil, []dbs.GroupAssignment{*row})
			if derr != nil {
				return derr
			}
			if len(cross) > 0 {
				return newCalendarPresencialCollisionError(cross)
			}
			sameWarnings = same
		}
		sessionIDs := make([]*int64, 1)
		if req.Kind == string(constants.GroupCalendarDayKindTraining) {
			sessionIDs[0] = req.SessionID
		}
		newInstanceIDs, err := s.instantiateSessionsBatch(ctx, tx, sessionIDs)
		if err != nil {
			return err
		}
		if newInstanceIDs[0] != nil {
			row.SessionInstanceID = newInstanceIDs[0]
		}
		maxPosition, err := txCalendarDao.MaxPosition(ctx, groupID, date)
		if err != nil {
			return err
		}
		row.Position = maxPosition + 1
		if _, err := txCalendarDao.InsertMany(ctx, []*dbs.GroupAssignment{row}); err != nil {
			return err
		}
		saved = *row
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrCalendarDayClosed) || errors.Is(err, ErrCalendarSessionNotFound) || errors.Is(err, ErrSessionExerciseNotFound) || errors.Is(err, ErrCalendarPresencialCollision) || isCalendarValidationError(err) {
			return nil, err
		}
		customlogger.Error(ctx, "error creating calendar assignment", err, customlogger.TagMethod("CreateAssignment"))
		return nil, fmt.Errorf("error al guardar día de calendario")
	}
	response, err := s.toCalendarDayResponse(ctx, saved)
	if err != nil {
		return nil, err
	}
	if len(sameWarnings) > 0 {
		response.SameTeamWarnings = sameWarnings
	}
	return &response, nil
}

// createAssignmentMock es el camino sin DB real (tests con mocks): sin
// transacción y sin instanciar la sesión del catálogo, igual que hacía el
// camino de mocks del viejo UpsertDay.
func (s *calendarService) createAssignmentMock(ctx *gin.Context, groupID int64, row *dbs.GroupAssignment) (*calendar.CalendarDayResponse, error) {
	maxPosition, err := s.calendarDao.MaxPosition(ctx, groupID, row.Date)
	if err != nil {
		return nil, fmt.Errorf("error al guardar día de calendario")
	}
	row.Position = maxPosition + 1
	if _, err := s.calendarDao.InsertMany(ctx, []*dbs.GroupAssignment{row}); err != nil {
		return nil, fmt.Errorf("error al guardar día de calendario")
	}
	response, err := s.toCalendarDayResponse(ctx, *row)
	if err != nil {
		return nil, err
	}
	return &response, nil
}

// UpdateAssignment edita UNA asignación por su id. La fila se carga primero
// porque de ella salen las tres cosas que la ruta nueva ya no lleva: el grupo
// (para el guard de autorización), la fecha (el PUT no la mueve, §8.2) y el
// kind actual (de él depende si cancelled es una transición válida).
//
// 404 y 403 son distintos y no se filtran uno como el otro: un id que no
// existe nunca responde "no autorizado", y una asignación de otro dueño nunca
// responde "no encontrada".
func (s *calendarService) UpdateAssignment(ctx *gin.Context, assignmentID, callerID int64, req calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error) {
	existing, err := s.calendarDao.GetByID(ctx, assignmentID)
	if err != nil {
		customlogger.Error(ctx, "error finding calendar assignment", err, customlogger.TagMethod("UpdateAssignment"))
		return nil, fmt.Errorf("error al buscar asignación")
	}
	if existing == nil {
		return nil, ErrCalendarAssignmentNotFound
	}
	groupID := existing.GroupID
	if err := s.isGroupOwner(ctx, groupID, callerID); err != nil {
		return nil, err
	}
	date := existing.Date
	hasExistingInstance := existing.SessionInstanceID != nil
	if err := s.validateDayFields(req, existing.Kind, hasExistingInstance); err != nil {
		return nil, err
	}
	row, err := s.buildRow(ctx, groupID, date, req)
	if err != nil {
		return nil, err
	}
	row.ID = existing.ID
	row.Position = existing.Position
	row.SourcePlanID = existing.SourcePlanID
	// La respuesta se arma con la fila en memoria (no se relee): los
	// timestamps se copian/estampan a mano para no devolver un created_at en
	// cero, como pasaba con la rama de UPDATE del viejo Upsert.
	row.CreatedAt = existing.CreatedAt
	row.UpdatedAt = time.Now()
	// Cancelar un día cerrado sigue permitido (es la única escritura que el
	// guard deja pasar sobre una fecha pasada).
	if req.Kind != string(constants.GroupCalendarDayKindCancelled) && isCalendarDayClosed(*existing, time.Now()) {
		return nil, newCalendarClosedDaysError([]string{date.Format("2006-01-02")})
	}
	logSeededPastWrite(ctx, callerID, groupID, []time.Time{date}, existingPlanID(existing), time.Now())
	if s.db == nil {
		return s.updateAssignmentMock(ctx, existing, row, req)
	}
	var saved dbs.GroupAssignment
	var sameWarnings []calendar.PresencialConflict
	err = s.db.Transaction(func(tx *gorm.DB) error {
		txCalendarDao := daos.NewGroupAssignmentDao(tx)
		// D5 (PUT): la fila se excluye a sí misma de la detección por su ID
		// (self-exclusion: una asignación no colisiona con su propia fila —
		// Review Focus 1, si esto se rompe toda edición de una presencial
		// queda bloqueada). El chequeo mira is_presencial, no kind.
		if row.IsPresencial && row.Kind != string(constants.GroupCalendarDayKindCancelled) {
			// excludeGroupID: nil (ver findPresencialCollisions) — el grupo
			// propio tiene que seguir en el conjunto existente para que el
			// guard pueda detectar una colisión intra-grupo contra OTRA fila
			// del mismo grupo; la propia fila que se está editando se
			// excluye por su id (excludeDayIDs), no por grupo entero.
			cross, same, derr := s.detectPresencialCollisions(ctx, tx, callerID, nil, []int64{existing.ID}, []dbs.GroupAssignment{*row})
			if derr != nil {
				return derr
			}
			if len(cross) > 0 {
				return newCalendarPresencialCollisionError(cross)
			}
			sameWarnings = same
		}
		preservada := false
		sessionIDs := make([]*int64, 1)
		if req.Kind == string(constants.GroupCalendarDayKindTraining) {
			if req.SessionID == nil {
				// KEEP_CURRENT_SESSION (Gap 7): sin session_id la instancia
				// actual se conserva sin reinstanciar.
				row.SessionInstanceID = existing.SessionInstanceID
				preservada = true
			} else {
				sessionIDs[0] = req.SessionID
			}
		} else if req.Kind == string(constants.GroupCalendarDayKindCancelled) {
			row.SessionInstanceID = existing.SessionInstanceID
		}
		newInstanceIDs, err := s.instantiateSessionsBatch(ctx, tx, sessionIDs)
		if err != nil {
			return err
		}
		if newInstanceIDs[0] != nil {
			row.SessionInstanceID = newInstanceIDs[0]
		}
		if err := txCalendarDao.UpdateByID(ctx, row); err != nil {
			return err
		}
		superseded := make([]int64, 0, 1)
		if existing.SessionInstanceID != nil && !preservada && req.Kind != string(constants.GroupCalendarDayKindCancelled) {
			superseded = append(superseded, *existing.SessionInstanceID)
		}
		if err := s.deleteSupersededInstances(ctx, tx, superseded); err != nil {
			return err
		}
		saved = *row
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrCalendarDayClosed) || errors.Is(err, ErrCalendarSessionNotFound) || errors.Is(err, ErrSessionExerciseNotFound) || errors.Is(err, ErrCalendarPresencialCollision) || isCalendarValidationError(err) {
			return nil, err
		}
		customlogger.Error(ctx, "error updating calendar assignment", err, customlogger.TagMethod("UpdateAssignment"))
		return nil, fmt.Errorf("error al guardar día de calendario")
	}
	response, err := s.toCalendarDayResponse(ctx, saved)
	if err != nil {
		return nil, err
	}
	if len(sameWarnings) > 0 {
		response.SameTeamWarnings = sameWarnings
	}
	return &response, nil
}

// updateAssignmentMock es el camino sin DB real: conserva la instancia
// existente cuando corresponde y escribe sin transacción.
func (s *calendarService) updateAssignmentMock(ctx *gin.Context, existing, row *dbs.GroupAssignment, req calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error) {
	if req.Kind == string(constants.GroupCalendarDayKindCancelled) ||
		(req.Kind == string(constants.GroupCalendarDayKindTraining) && req.SessionID == nil) {
		row.SessionInstanceID = existing.SessionInstanceID
	}
	if err := s.calendarDao.UpdateByID(ctx, row); err != nil {
		return nil, fmt.Errorf("error al guardar día de calendario")
	}
	response, err := s.toCalendarDayResponse(ctx, *row)
	if err != nil {
		return nil, err
	}
	return &response, nil
}

// DeleteAssignment borra UNA asignación por su id: las otras del mismo día
// quedan intactas. Mismo criterio de 404 vs 403 que UpdateAssignment.
func (s *calendarService) DeleteAssignment(ctx *gin.Context, assignmentID, callerID int64) error {
	existing, err := s.calendarDao.GetByID(ctx, assignmentID)
	if err != nil {
		customlogger.Error(ctx, "error finding calendar assignment", err, customlogger.TagMethod("DeleteAssignment"))
		return fmt.Errorf("error al buscar asignación")
	}
	if existing == nil {
		return ErrCalendarAssignmentNotFound
	}
	if err := s.isGroupOwner(ctx, existing.GroupID, callerID); err != nil {
		return err
	}
	if isCalendarDayClosed(*existing, time.Now()) {
		return newCalendarClosedDaysError([]string{existing.Date.Format("2006-01-02")})
	}
	if s.db == nil {
		if err := s.calendarDao.DeleteByID(ctx, existing.ID); err != nil {
			return fmt.Errorf("error al borrar día de calendario")
		}
		return nil
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		txCalendarDao := daos.NewGroupAssignmentDao(tx)
		if err := txCalendarDao.DeleteByID(ctx, existing.ID); err != nil {
			return err
		}
		superseded := make([]int64, 0, 1)
		if existing.SessionInstanceID != nil {
			superseded = append(superseded, *existing.SessionInstanceID)
		}
		return s.deleteSupersededInstances(ctx, tx, superseded)
	})
	if err != nil {
		customlogger.Error(ctx, "error deleting calendar assignment", err, customlogger.TagMethod("DeleteAssignment"))
		return fmt.Errorf("error al borrar día de calendario")
	}
	return nil
}

// ClearDay vacía la fecha completa: hereda el cuerpo del viejo DeleteDay (que
// ya borraba por (group_id, date), o sea todas las filas de la fecha), con una
// diferencia — las instancias superadas se juntan de TODAS las asignaciones
// del día, no solo de la primera, porque ahora puede haber N.
func (s *calendarService) ClearDay(ctx *gin.Context, groupID, callerID int64, date time.Time) error {
	if err := s.isGroupOwner(ctx, groupID, callerID); err != nil {
		return err
	}
	existing, err := s.calendarDao.FindByGroupAndDate(ctx, groupID, date)
	if err != nil {
		return fmt.Errorf("error al buscar día de calendario")
	}
	if existing == nil {
		if s.db == nil {
			if err := s.calendarDao.Delete(ctx, groupID, date); err != nil {
				return fmt.Errorf("error al borrar día de calendario")
			}
		}
		return nil
	}
	if isCalendarDayClosed(*existing, time.Now()) {
		return newCalendarClosedDaysError([]string{date.Format("2006-01-02")})
	}
	if s.db == nil {
		if err := s.calendarDao.Delete(ctx, groupID, date); err != nil {
			return fmt.Errorf("error al borrar día de calendario")
		}
		return nil
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		txCalendarDao := daos.NewGroupAssignmentDao(tx)
		txExisting, err := txCalendarDao.FindByGroupAndRange(ctx, groupID, date, date)
		if err != nil {
			return err
		}
		if len(txExisting) == 0 {
			return nil
		}
		if isCalendarDayClosed(txExisting[0], time.Now()) {
			return newCalendarClosedDaysError([]string{date.Format("2006-01-02")})
		}
		if err := txCalendarDao.Delete(ctx, groupID, date); err != nil {
			return err
		}
		superseded := make([]int64, 0, len(txExisting))
		for _, row := range txExisting {
			if row.SessionInstanceID != nil {
				superseded = append(superseded, *row.SessionInstanceID)
			}
		}
		return s.deleteSupersededInstances(ctx, tx, superseded)
	})
	if err != nil {
		if errors.Is(err, ErrCalendarDayClosed) {
			return err
		}
		customlogger.Error(ctx, "error clearing calendar day", err, customlogger.TagMethod("ClearDay"))
		return fmt.Errorf("error al borrar día de calendario")
	}
	return nil
}

func (s *calendarService) toCalendarDayResponse(ctx *gin.Context, d dbs.GroupAssignment) (calendar.CalendarDayResponse, error) {
	inst, err := s.sessionInstanceResponse(ctx, s.db, d.SessionInstanceID)
	if err != nil {
		return calendar.CalendarDayResponse{}, err
	}
	return buildDayResponse(d, inst), nil
}

// buildDayResponse arma el shape de CalendarDayResponse sin tocar la DB: el
// mapping embebido de la fila es exactamente el de siempre; el detalle de
// instancia llega ya resuelto (nil cuando el día no tiene instancia o la DB
// no está disponible).
func buildDayResponse(d dbs.GroupAssignment, inst *instance.SessionInstanceResponse) calendar.CalendarDayResponse {
	resp := calendar.CalendarDayResponse{
		ID: d.ID, GroupID: d.GroupID, Date: d.Date.Format("2006-01-02"), Kind: d.Kind,
		Position:  d.Position,
		OtherName: d.OtherName, CancelledReason: d.CancelledReason,
		IsPresencial: d.IsPresencial, SourcePlanID: d.SourcePlanID, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
	if d.TimeFrom != nil {
		formatted := d.TimeFrom.UTC().Format("15:04")
		resp.TimeFrom = &formatted
	}
	if d.TimeTo != nil {
		formatted := d.TimeTo.UTC().Format("15:04")
		resp.TimeTo = &formatted
	}
	if d.Location != nil {
		loc, err := jsonUnmarshalLocation(*d.Location)
		if err == nil {
			resp.Location = loc
		}
	}
	resp.SessionInstance = inst
	return resp
}

// toCalendarDayResponses arma las respuestas de un rango/lista de días con
// un solo batch de instancias (2 queries) en vez de una por día; el path
// por fila (toCalendarDayResponse) queda intacto para callers de fila única.
func (s *calendarService) toCalendarDayResponses(ctx *gin.Context, days []dbs.GroupAssignment) ([]calendar.CalendarDayResponse, error) {
	responses := make([]calendar.CalendarDayResponse, len(days))
	if len(days) == 0 {
		return responses, nil
	}
	if s.db == nil {
		// Camino de mocks: igual que sessionInstanceResponse por fila, el
		// detalle sale nil sin tocar la DB (tests existentes fijan esto).
		for i, d := range days {
			responses[i] = buildDayResponse(d, nil)
		}
		return responses, nil
	}
	ids := make([]int64, 0, len(days))
	seen := make(map[int64]struct{}, len(days))
	for _, d := range days {
		if d.SessionInstanceID != nil {
			if _, dup := seen[*d.SessionInstanceID]; !dup {
				seen[*d.SessionInstanceID] = struct{}{}
				ids = append(ids, *d.SessionInstanceID)
			}
		}
	}
	byID, err := s.sessionInstanceResponsesByIds(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, d := range days {
		if d.SessionInstanceID == nil {
			responses[i] = buildDayResponse(d, nil)
			continue
		}
		inst, ok := byID[*d.SessionInstanceID]
		if !ok {
			return nil, fmt.Errorf("sesión instancia %d no encontrada", *d.SessionInstanceID)
		}
		responses[i] = buildDayResponse(d, inst)
	}
	return responses, nil
}

// sessionInstanceResponsesByIds carga instancias y links+ejercicios (una
// consulta cada uno) y arma las mismas respuestas que sessionInstanceResponse
// por fila, reutilizando un único índice de ejercicios por colección.
func (s *calendarService) sessionInstanceResponsesByIds(ctx *gin.Context, ids []int64) (map[int64]*instance.SessionInstanceResponse, error) {
	if len(ids) == 0 {
		return map[int64]*instance.SessionInstanceResponse{}, nil
	}
	sessionDao := daos.NewSessionInstanceDao(s.db)
	linkDao := daos.NewSessionExerciseInstanceDao(s.db)
	sessions, err := sessionDao.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	joined, err := linkDao.FindWithExercisesBySessionInstances(ctx, ids)
	if err != nil {
		return nil, err
	}
	exercisesByID := make(map[int64]dbs.ExerciseInstance, len(joined))
	linksByInstance := make(map[int64][]dbs.SessionExerciseInstance, len(sessions))
	for _, row := range joined {
		if row.Exercise != nil {
			exercisesByID[row.Exercise.ID] = *row.Exercise
		}
		linksByInstance[row.Link.SessionInstanceID] = append(linksByInstance[row.Link.SessionInstanceID], row.Link)
	}
	result := make(map[int64]*instance.SessionInstanceResponse, len(sessions))
	for i := range sessions {
		response, err := instance.NewSessionResponseWithIndex(sessions[i], linksByInstance[sessions[i].ID], exercisesByID)
		if err != nil {
			return nil, err
		}
		result[sessions[i].ID] = &response
	}
	return result, nil
}

func jsonMarshalLocation(loc *trainingplan.Location) (*string, error) {
	b, err := json.Marshal(loc)
	if err != nil {
		return nil, fmt.Errorf("error al serializar ubicación")
	}
	s := string(b)
	return &s, nil
}

func jsonUnmarshalLocation(s string) (*trainingplan.Location, error) {
	var loc trainingplan.Location
	if err := json.Unmarshal([]byte(s), &loc); err != nil {
		return nil, err
	}
	return &loc, nil
}

// parseStampExcludeDates convierte exclude_dates en un set por fecha
// ("YYYY-MM-DD" exacto). Cualquier elemento con otro formato aborta con
// ErrCalendarInvalidDate antes de que Stamp toque nada.
func parseStampExcludeDates(dates []string) (map[string]bool, error) {
	set := make(map[string]bool, len(dates))
	for _, d := range dates {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return nil, ErrCalendarInvalidDate
		}
		set[d] = true
	}
	return set, nil
}

func (s *calendarService) Stamp(ctx *gin.Context, groupID, callerID int64, req calendar.StampRequest) (calendar.CalendarMutationResponse, error) {
	if err := s.isGroupOwner(ctx, groupID, callerID); err != nil {
		return calendar.CalendarMutationResponse{}, err
	}
	plan, err := s.trainingPlanDao.FindByID(ctx, req.PlanID)
	if err != nil {
		return calendar.CalendarMutationResponse{}, fmt.Errorf("error al buscar plan")
	}
	if plan == nil {
		return calendar.CalendarMutationResponse{}, ErrCalendarPlanNotFound
	}
	if plan.OwnerID != callerID {
		return calendar.CalendarMutationResponse{}, ErrCalendarPlanForbidden
	}
	planDays, err := s.planActivityDao.FindByPlan(ctx, req.PlanID)
	if err != nil {
		return calendar.CalendarMutationResponse{}, fmt.Errorf("error al buscar días del plan")
	}
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return calendar.CalendarMutationResponse{}, fmt.Errorf("start_date debe tener formato YYYY-MM-DD")
	}
	excluded, err := parseStampExcludeDates(req.ExcludeDates)
	if err != nil {
		return calendar.CalendarMutationResponse{}, err
	}

	if len(planDays) == 0 {
		return calendar.CalendarMutationResponse{}, fmt.Errorf("el plan no tiene días")
	}
	// Subconjunto a estampar: días del plan cuyas fechas objetivo no están
	// en exclude_dates. Todo lo que sigue (guards, escritura, respuesta)
	// opera solo sobre este subconjunto; las fechas excluidas no se tocan.
	idx := make([]int, 0, len(planDays))
	targetDates := make([]time.Time, 0, len(planDays))
	for i, pd := range planDays {
		date := startDate.AddDate(0, 0, pd.SequenceNo-1)
		if excluded[date.Format("2006-01-02")] {
			continue
		}
		idx = append(idx, i)
		targetDates = append(targetDates, date)
	}
	if len(idx) == 0 {
		return calendar.CalendarMutationResponse{Days: []calendar.CalendarDayResponse{}}, nil
	}
	for _, planDay := range idx {
		planReq, err := calendarRequestFromPlanActivity(planDays[planDay])
		if err != nil {
			return calendar.CalendarMutationResponse{}, err
		}
		if err := s.validateDayFields(planReq, "", false); err != nil {
			return calendar.CalendarMutationResponse{}, err
		}
	}
	if s.db == nil {
		minDate, maxDate := targetDates[0], targetDates[0]
		for _, date := range targetDates[1:] {
			if date.Before(minDate) {
				minDate = date
			}
			if date.After(maxDate) {
				maxDate = date
			}
		}
		existing, err := s.calendarDao.FindByGroupAndRange(ctx, groupID, minDate, maxDate)
		if err != nil {
			return calendar.CalendarMutationResponse{}, fmt.Errorf("error al validar conflictos")
		}
		occupied := make(map[string]bool, len(existing))
		for _, day := range existing {
			occupied[day.Date.Format("2006-01-02")] = true
		}
		conflicts := make([]string, 0)
		for _, date := range targetDates {
			if occupied[date.Format("2006-01-02")] {
				conflicts = append(conflicts, date.Format("2006-01-02"))
			}
		}
		if !req.Force && len(conflicts) > 0 {
			return calendar.CalendarMutationResponse{}, &calendarStampConflictError{dates: conflicts}
		}
		return calendar.CalendarMutationResponse{}, fmt.Errorf("no hay DB disponible para estampar plan")
	}
	rows := make([]dbs.GroupAssignment, len(idx))
	var sameWarnings []calendar.PresencialConflict
	err = s.db.Transaction(func(tx *gorm.DB) error {
		txCalendarDao := daos.NewGroupAssignmentDao(tx)
		// D7: 1 lectura para todas las fechas del lote; los guards de abajo
		// se evalúan en memoria con el mismo orden y mensajes que la lectura
		// por fecha.
		existingDays, err := txCalendarDao.FindByGroupAndDates(ctx, groupID, targetDates)
		if err != nil {
			return err
		}
		existingByDate := make(map[string]*dbs.GroupAssignment, len(targetDates))
		for i := range existingDays {
			existingByDate[existingDays[i].Date.Format("2006-01-02")] = &existingDays[i]
		}
		for j, date := range targetDates {
			i := idx[j]
			existing := existingByDate[date.Format("2006-01-02")]
			planReq, err := calendarRequestFromPlanActivity(planDays[i])
			if err != nil {
				return err
			}
			currentKind := ""
			if existing != nil {
				currentKind = existing.Kind
			}
			if err := s.validateDayFields(planReq, currentKind, false); err != nil {
				return err
			}
			row := dbs.GroupAssignment{
				GroupID: groupID, Date: date, Kind: planDays[i].Kind, OtherName: planDays[i].OtherName,
				IsPresencial: planDays[i].DefaultPresencial, TimeFrom: planDays[i].DefaultTimeFrom,
				TimeTo: planDays[i].DefaultTimeTo, Location: planDays[i].DefaultLocation,
				SourcePlanID: &req.PlanID, Position: planDays[i].Position,
			}
			rows[j] = row
		}

		// E17.8: dedupe preservando el primer orden de aparición. rows tiene
		// una fila por ACTIVIDAD del plan, no por fecha — un sequence_no con
		// N actividades genera N filas de la misma fecha, así que sin dedupe
		// la misma fecha aparecería repetida N veces en closed/conflicts (ej.
		// un 409 listando "2026-12-01, 2026-12-01, 2026-12-01" para un día con
		// 3 actividades).
		closed := make([]string, 0)
		closedSeen := make(map[string]bool, len(rows))
		conflicts := make([]string, 0)
		conflictsSeen := make(map[string]bool, len(rows))
		for i, row := range rows {
			dateStr := row.Date.Format("2006-01-02")
			existing := existingByDate[dateStr]
			if closedDayForRequest(existing, &row, time.Now()) && !closedSeen[dateStr] {
				closedSeen[dateStr] = true
				closed = append(closed, dateStr)
			}
			if existing != nil && !conflictsSeen[dateStr] {
				conflictsSeen[dateStr] = true
				conflicts = append(conflicts, targetDates[i].Format("2006-01-02"))
			}
		}
		if len(closed) > 0 {
			return newCalendarClosedDaysError(closed)
		}
		logSeededPastWrite(ctx, callerID, groupID, targetDates, &req.PlanID, time.Now())
		if !req.Force && len(conflicts) > 0 {
			return &calendarStampConflictError{dates: conflicts}
		}
		// D5 (stamp): después del 409 de conflictos existente, detectar
		// colisiones solo sobre los días que quedan presenciales (cualquier
		// kind salvo cancelled). All-or-nothing: cualquier cross o intra
		// rechaza el lote completo (rollback) y force NO lo bypassa
		// (design.md Non-Goals; spec "sin forma de forzar"). Same-team sigue
		// y viaja como warnings. excludeGroupID: nil (igual que
		// Create/Update) para no esconder la colisión intra-grupo.
		//
		// excludeDayIDs (E17.9): la detección de colisión corre ANTES del
		// DeleteByDates de más abajo. Sin exclusión, re-estampar el MISMO
		// plan sobre las MISMAS fechas con force (un caso real: ajustar un
		// día del plan y volver a estampar encima) chocaría contra
		// exactamente las filas que force está a punto de borrar y
		// reemplazar — un 409 contra algo que la propia operación autoriza a
		// sobreescribir. Con force, se excluyen los ids de existingDays (las
		// filas de las fechas objetivo que van a desaparecer); sin force, no
		// hay nada que excluir porque esa rama ya devolvió el 409 de
		// conflicto más arriba antes de llegar aquí.
		var excludeDayIDs []int64
		if req.Force {
			excludeDayIDs = make([]int64, 0, len(existingDays))
			for i := range existingDays {
				excludeDayIDs = append(excludeDayIDs, existingDays[i].ID)
			}
		}
		cross, same, derr := s.detectPresencialCollisions(ctx, tx, callerID, nil, excludeDayIDs, presencialCandidates(rows))
		if derr != nil {
			return derr
		}
		if len(cross) > 0 {
			return newCalendarPresencialCollisionError(cross)
		}
		sameWarnings = same

		// D6 (stamp): instanciación batch — 1 query por tabla del catálogo y
		// 1 INSERT por tabla de instancia para todo el lote, alineado por
		// posición al orden de rows.
		sessionIDs := make([]*int64, len(rows))
		for i := range rows {
			if planDays[idx[i]].Kind == string(constants.GroupCalendarDayKindTraining) {
				sessionIDs[i] = planDays[idx[i]].SessionID
			}
		}
		newInstanceIDs, err := s.instantiateSessionsBatch(ctx, tx, sessionIDs)
		if err != nil {
			return err
		}
		for i := range rows {
			if newInstanceIDs[i] != nil {
				rows[i].SessionInstanceID = newInstanceIDs[i]
			}
		}
		rowPointers := make([]*dbs.GroupAssignment, len(rows))
		for i := range rows {
			rowPointers[i] = &rows[i]
		}
		// El viejo UpsertMany pisaba la fila de cada fecha con ON CONFLICT
		// (group_id, date); sin ese unique el reemplazo es explícito. Se borran
		// las asignaciones que ya ocupaban esas fechas — exactamente las que
		// dispararon el 409 de conflicto y que force autoriza a sobrescribir —
		// y después se inserta el lote del plan. InsertMany completa
		// id/created_at/updated_at sobre las mismas filas de `rows`.
		superseded := make([]int64, 0, len(existingDays))
		for i := range existingDays {
			if existingDays[i].SessionInstanceID != nil {
				superseded = append(superseded, *existingDays[i].SessionInstanceID)
			}
		}
		// Un solo DELETE por el lote entero (no uno por fila): el write path
		// tiene que seguir siendo constante en cantidad de queries, sin término
		// lineal por fecha (D7). Sobre fechas sin contenido no afecta ninguna
		// fila, así que se manda siempre.
		if err := txCalendarDao.DeleteByDates(ctx, groupID, targetDates); err != nil {
			return err
		}
		if _, err := txCalendarDao.InsertMany(ctx, rowPointers); err != nil {
			return err
		}
		// D6c: un solo borrado batch de las instancias superadas de todo el lote.
		if err := s.deleteSupersededInstances(ctx, tx, superseded); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrCalendarDayClosed) || errors.Is(err, ErrCalendarStampConflict) || errors.Is(err, ErrCalendarPresencialCollision) || isCalendarValidationError(err) {
			return calendar.CalendarMutationResponse{}, err
		}
		customlogger.Error(ctx, "error stamping calendar day", err, customlogger.TagMethod("Stamp"))
		return calendar.CalendarMutationResponse{}, fmt.Errorf("error al estampar plan")
	}
	responses, err := s.toCalendarDayResponses(ctx, rows)
	if err != nil {
		return calendar.CalendarMutationResponse{}, err
	}
	return calendar.CalendarMutationResponse{Days: responses, SameTeamWarnings: sameWarnings}, nil
}
func (s *calendarService) Bulk(ctx *gin.Context, groupID, callerID int64, req calendar.BulkRequest) (calendar.CalendarMutationResponse, error) {
	if err := s.isGroupOwner(ctx, groupID, callerID); err != nil {
		return calendar.CalendarMutationResponse{}, err
	}
	dayReq := calendar.CalendarDayRequest{
		Kind: req.Kind, SessionID: req.SessionID, OtherName: req.OtherName,
		IsPresencial: req.IsPresencial, TimeFrom: req.PresencialTimeFrom, TimeTo: req.PresencialTimeTo, Location: req.PresencialLocation,
	}
	parsedDates := make([]time.Time, len(req.Dates))
	for i, dateStr := range req.Dates {
		date, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			return calendar.CalendarMutationResponse{}, fmt.Errorf("fecha inválida en dates: %s", dateStr)
		}
		parsedDates[i] = date
	}
	// Dedupe por fecha, última ocurrencia gana: es la misma semántica que tenía
	// el viejo ON CONFLICT (group_id, date) DO UPDATE antes de que ese unique se
	// dropeara. Sin esto, mandar la misma fecha dos veces en `dates` (doble
	// click, bug de un date-picker multi-select) escribiría dos asignaciones
	// silenciosamente en vez de la única fila que el caller casi seguro quiso.
	// El contenido del body (dayReq) es el mismo para todas las fechas del
	// lote, así que "última ocurrencia gana" solo importa para decidir
	// cuántas filas salen, no qué contenido llevan.
	seen := make(map[string]int, len(parsedDates))
	dates := make([]time.Time, 0, len(parsedDates))
	for _, date := range parsedDates {
		key := date.Format("2006-01-02")
		if idx, ok := seen[key]; ok {
			dates[idx] = date
			continue
		}
		seen[key] = len(dates)
		dates = append(dates, date)
	}
	// §8.3: bulk es ADITIVO — agrega una asignación a cada fecha listada sin
	// tocar lo que ya había. Reemplazar es bulk-clear + bulk, dos acciones
	// explícitas que el frontend ya puede encadenar. Por eso un candidato
	// training sin session_id NUNCA hereda la instancia de una fila
	// existente (E17.4): la candidata es una fila NUEVA y la existente queda
	// en pie, así que copiar session_instance_id dejaría dos filas
	// compartiendo una instancia — un hazard de datos real, no cosmético.
	// Cada fecha sin session_id entra siempre a la lista de 422
	// (newCalendarTrainingWithoutInstanceError), tenga o no contenido previo.
	// kind cancelled tampoco es alcanzable por bulk (E17.5): cancelar es por
	// id (PUT de una asignación puntual), y un bulk aditivo que agrega una
	// cancelada sin antecedente no tiene sentido — se rechaza siempre con
	// ErrCalendarInvalidCancelTransition, ya no solo cuando la fecha está
	// vacía.
	if s.db == nil {
		if dayReq.Kind == string(constants.GroupCalendarDayKindCancelled) {
			return calendar.CalendarMutationResponse{}, ErrCalendarInvalidCancelTransition
		}
		existing := make([]*dbs.GroupAssignment, len(dates))
		rows := make([]*dbs.GroupAssignment, len(dates))
		missing := make([]string, 0)
		for i, date := range dates {
			var err error
			existing[i], err = s.calendarDao.FindByGroupAndDate(ctx, groupID, date)
			if err != nil {
				return calendar.CalendarMutationResponse{}, err
			}
			if dayReq.Kind == string(constants.GroupCalendarDayKindTraining) && dayReq.SessionID == nil {
				missing = append(missing, date.Format("2006-01-02"))
				continue
			}
			if err := s.validateDayFields(dayReq, "", false); err != nil {
				return calendar.CalendarMutationResponse{}, err
			}
			rows[i], err = s.buildRow(ctx, groupID, date, dayReq)
			if err != nil {
				return calendar.CalendarMutationResponse{}, err
			}
		}
		if len(missing) > 0 {
			return calendar.CalendarMutationResponse{}, newCalendarTrainingWithoutInstanceError(missing)
		}
		closed := make([]string, 0)
		for i, date := range dates {
			if closedDayForRequest(existing[i], rows[i], time.Now()) {
				closed = append(closed, date.Format("2006-01-02"))
			}
		}
		if len(closed) > 0 {
			return calendar.CalendarMutationResponse{}, newCalendarClosedDaysError(closed)
		}
		responses := make([]calendar.CalendarDayResponse, 0, len(rows))
		for _, row := range rows {
			// Aditivo: se agrega la fila nueva, sin borrar nada de lo que la
			// fecha ya tenía (§8.3) — a diferencia del viejo reemplazo
			// explícito por (group_id, date).
			if _, err := s.calendarDao.InsertMany(ctx, []*dbs.GroupAssignment{row}); err != nil {
				return calendar.CalendarMutationResponse{}, err
			}
			response, err := s.toCalendarDayResponse(ctx, *row)
			if err != nil {
				return calendar.CalendarMutationResponse{}, err
			}
			responses = append(responses, response)
		}
		return calendar.CalendarMutationResponse{Days: responses}, nil
	}
	rows := make([]dbs.GroupAssignment, len(dates))
	var sameWarnings []calendar.PresencialConflict
	err := s.db.Transaction(func(tx *gorm.DB) error {
		txCalendarDao := daos.NewGroupAssignmentDao(tx)
		// E17.5: cancelled nunca es alcanzable por bulk — cancelar es por id
		// (PUT puntual de una asignación), y un bulk aditivo que agregara una
		// cancelada no tendría antecedente del que colgar. Se rechaza siempre,
		// no solo cuando la fecha está vacía (antes del cambio a aditivo, el
		// único camino a cancelled en bulk era reemplazar una fila existente).
		if dayReq.Kind == string(constants.GroupCalendarDayKindCancelled) {
			return ErrCalendarInvalidCancelTransition
		}
		// D7/E17.6: 1 lectura para todas las fechas del lote, que además sirve
		// para calcular la position de cada fila nueva (max(position) del día
		// + 1, 2, ... en memoria) sin una query extra por fecha (D7: el write
		// path no suma un término lineal). Los guards de abajo se evalúan
		// sobre el mismo fetch, en memoria.
		existingDays, err := txCalendarDao.FindByGroupAndDates(ctx, groupID, dates)
		if err != nil {
			return err
		}
		existingByDate := make(map[string][]dbs.GroupAssignment, len(dates))
		for i := range existingDays {
			key := existingDays[i].Date.Format("2006-01-02")
			existingByDate[key] = append(existingByDate[key], existingDays[i])
		}
		// existingOne es "alguna fila existente de esa fecha" (para el guard
		// de día cerrado, que solo necesita una referencia — §9 del diseño,
		// el cierre es de la fecha, no se deriva de N filas).
		existingOne := make([]*dbs.GroupAssignment, len(dates))
		maxPositionByDate := make(map[string]int, len(dates))
		for i, date := range dates {
			key := date.Format("2006-01-02")
			sameDate := existingByDate[key]
			if len(sameDate) > 0 {
				existingOne[i] = &sameDate[0]
			}
			max := 0
			for _, row := range sameDate {
				if row.Position > max {
					max = row.Position
				}
			}
			maxPositionByDate[key] = max
		}
		// E17.4: bulk es aditivo — cada candidata es una fila NUEVA, la(s)
		// existente(s) quedan en pie. Un training sin session_id ya no tiene
		// "la fila existente" de la cual heredar sin crear dos filas
		// compartiendo una instancia (hazard de datos): entra siempre a la
		// lista de 422, tenga o no contenido previo esa fecha.
		missing := make([]string, 0)
		for i, date := range dates {
			if dayReq.Kind == string(constants.GroupCalendarDayKindTraining) && dayReq.SessionID == nil {
				missing = append(missing, date.Format("2006-01-02"))
				continue
			}
			if err := s.validateDayFields(dayReq, "", false); err != nil {
				return err
			}
			builtRow, err := s.buildRow(ctx, groupID, date, dayReq)
			if err != nil {
				return err
			}
			key := date.Format("2006-01-02")
			maxPositionByDate[key]++
			builtRow.Position = maxPositionByDate[key]
			rows[i] = *builtRow
		}
		if len(missing) > 0 {
			return newCalendarTrainingWithoutInstanceError(missing)
		}
		closed := make([]string, 0)
		for i := range rows {
			if closedDayForRequest(existingOne[i], &rows[i], time.Now()) {
				closed = append(closed, dates[i].Format("2006-01-02"))
			}
		}
		if len(closed) > 0 {
			return newCalendarClosedDaysError(closed)
		}
		// D5 (bulk): validación previa junto con la de día cerrado,
		// all-or-nothing — CUALQUIER cross o intra en cualquier fecha
		// rechaza el lote completo con la lista completa de conflictos
		// (rollback, nada escrito) y force NO lo bypassa. Same-team se
		// agrega como warnings. excludeGroupID: nil para no esconder la
		// colisión intra-grupo. excludeDayIDs: nil, y ahora por una razón
		// distinta de la de antes (E17.9) — con bulk aditivo, lo que ya
		// ocupaba la fecha NO se borra, así que una fila existente del mismo
		// grupo que se superpone en horario con la candidata es una colisión
		// intra-grupo genuina (dos asignaciones presenciales del mismo grupo,
		// mismo horario, conviviendo) y D5 tiene que rechazarla igual que
		// rechazaría crearla una por una con CreateAssignment. No hay fila
		// propia que auto-excluir: la candidata es siempre nueva, nunca una
		// edición de una fila existente (ese caso es UpdateAssignment, que sí
		// usa excludeDayIDs).
		cross, same, derr := s.detectPresencialCollisions(ctx, tx, callerID, nil, nil, presencialCandidates(rows))
		if derr != nil {
			return derr
		}
		if len(cross) > 0 {
			return newCalendarPresencialCollisionError(cross)
		}
		sameWarnings = same

		// D6 (bulk, aditivo): instanciación batch para el lote entero. Sin
		// kind cancelled y sin herencia de instancia (E17.4), todo training
		// del lote lleva su propio session_id y su propia instancia nueva —
		// nada que preservar.
		sessionIDs := make([]*int64, len(rows))
		for i := range rows {
			if dayReq.Kind == string(constants.GroupCalendarDayKindTraining) {
				sessionIDs[i] = dayReq.SessionID
			}
		}
		newInstanceIDs, err := s.instantiateSessionsBatch(ctx, tx, sessionIDs)
		if err != nil {
			return err
		}
		for i := range rows {
			if newInstanceIDs[i] != nil {
				rows[i].SessionInstanceID = newInstanceIDs[i]
			}
		}
		rowPointers := make([]*dbs.GroupAssignment, len(rows))
		for i := range rows {
			rowPointers[i] = &rows[i]
		}
		// Aditivo (§8.3): se inserta el lote nuevo sin tocar lo que la fecha
		// ya tenía — a diferencia del stamp (que sí borra y reemplaza), bulk
		// ya no hace ningún DeleteByDates. InsertMany completa
		// id/created_at/updated_at sobre las mismas filas de `rows`.
		if _, err := txCalendarDao.InsertMany(ctx, rowPointers); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrCalendarDayClosed) || errors.Is(err, ErrCalendarPresencialCollision) || isCalendarValidationError(err) {
			return calendar.CalendarMutationResponse{}, err
		}
		customlogger.Error(ctx, "error bulk-upserting calendar day", err, customlogger.TagMethod("Bulk"))
		return calendar.CalendarMutationResponse{}, fmt.Errorf("error al aplicar bulk")
	}
	responses, err := s.toCalendarDayResponses(ctx, rows)
	if err != nil {
		return calendar.CalendarMutationResponse{}, err
	}
	return calendar.CalendarMutationResponse{Days: responses, SameTeamWarnings: sameWarnings}, nil
}

func (s *calendarService) BulkClear(ctx *gin.Context, groupID, callerID int64, req calendar.BulkClearRequest) error {
	if err := s.isGroupOwner(ctx, groupID, callerID); err != nil {
		return err
	}
	dates := make([]time.Time, 0, len(req.Dates))
	for _, dateStr := range req.Dates {
		date, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			return fmt.Errorf("fecha inválida en dates: %s", dateStr)
		}
		dates = append(dates, date)
	}
	if s.db == nil {
		closed := make([]string, 0)
		for _, date := range dates {
			day, err := s.calendarDao.FindByGroupAndDate(ctx, groupID, date)
			if err != nil {
				return err
			}
			if day != nil && isCalendarDayClosed(*day, time.Now()) {
				closed = append(closed, date.Format("2006-01-02"))
			}
		}
		if len(closed) > 0 {
			return newCalendarClosedDaysError(closed)
		}
		return s.calendarDao.DeleteByDates(ctx, groupID, dates)
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		txCalendarDao := daos.NewGroupAssignmentDao(tx)
		// D7: 1 lectura para todas las fechas; las cerradas se evalúan en
		// memoria en el MISMO orden/criterio que el loop por fecha de antes
		// (por fechas del input → el 422 lista las cerradas como hoy).
		existing, err := txCalendarDao.FindByGroupAndDates(ctx, groupID, dates)
		if err != nil {
			return err
		}
		dayByDate := make(map[string]*dbs.GroupAssignment, len(existing))
		for i := range existing {
			dayByDate[existing[i].Date.Format("2006-01-02")] = &existing[i]
		}
		closed := make([]string, 0)
		for _, date := range dates {
			if day := dayByDate[date.Format("2006-01-02")]; day != nil && isCalendarDayClosed(*day, time.Now()) {
				closed = append(closed, date.Format("2006-01-02"))
			}
		}
		if len(closed) > 0 {
			return newCalendarClosedDaysError(closed)
		}
		if err := txCalendarDao.DeleteByDates(ctx, groupID, dates); err != nil {
			return err
		}
		superseded := make([]int64, 0, len(existing))
		for _, date := range dates {
			if day := dayByDate[date.Format("2006-01-02")]; day != nil && day.SessionInstanceID != nil {
				superseded = append(superseded, *day.SessionInstanceID)
			}
		}
		return s.deleteSupersededInstances(ctx, tx, superseded)
	})
	if err != nil {
		if errors.Is(err, ErrCalendarDayClosed) {
			return err
		}
		customlogger.Error(ctx, "error bulk-clearing calendar days", err, customlogger.TagMethod("BulkClear"))
		return fmt.Errorf("error al limpiar fechas")
	}
	return nil
}

func (s *calendarService) Shift(ctx *gin.Context, groupID, callerID int64, req calendar.ShiftRequest) (calendar.CalendarMutationResponse, error) {
	if err := s.isGroupOwner(ctx, groupID, callerID); err != nil {
		return calendar.CalendarMutationResponse{}, err
	}
	fromDate, err := time.Parse("2006-01-02", req.FromDate)
	if err != nil {
		return calendar.CalendarMutationResponse{}, fmt.Errorf("from_date debe tener formato YYYY-MM-DD")
	}
	if req.Days <= 0 {
		return calendar.CalendarMutationResponse{}, fmt.Errorf("days debe ser un entero positivo")
	}
	farFuture := time.Date(9999, 12, 31, 0, 0, 0, 0, fromDate.Location())
	if s.db == nil {
		affected, err := s.calendarDao.FindByGroupAndRange(ctx, groupID, fromDate, farFuture)
		if err != nil {
			return calendar.CalendarMutationResponse{}, fmt.Errorf("error al buscar filas a correr")
		}
		closed := make([]string, 0)
		for _, a := range affected {
			if isCalendarDayClosed(a, time.Now()) {
				closed = append(closed, a.Date.Format("2006-01-02"))
			}
		}
		if len(closed) > 0 {
			return calendar.CalendarMutationResponse{}, newCalendarClosedDaysError(closed)
		}
		return calendar.CalendarMutationResponse{}, fmt.Errorf("no hay DB disponible para correr fechas")
	}
	var affected []dbs.GroupAssignment
	var sameWarnings []calendar.PresencialConflict
	err = s.db.Transaction(func(tx *gorm.DB) error {
		txCalendarDao := daos.NewGroupAssignmentDao(tx)
		var err error
		affected, err = txCalendarDao.FindByGroupAndRange(ctx, groupID, fromDate, farFuture)
		if err != nil {
			return err
		}
		closed := make([]string, 0)
		for _, a := range affected {
			if isCalendarDayClosed(a, time.Now()) {
				closed = append(closed, a.Date.Format("2006-01-02"))
			}
		}
		if len(closed) > 0 {
			return newCalendarClosedDaysError(closed)
		}
		// D5 (shift): evaluar las fechas NUEVAS de las filas presenciales
		// movidas, excluyendo las filas movidas por su ID para que una fila no
		// colisione consigo misma en su fecha destino. Cross → rollback (Shift
		// es atómico); force NO aplica. Same-team → warnings.
		movedIDs := make([]int64, 0, len(affected))
		candidates := make([]dbs.GroupAssignment, 0, len(affected))
		for _, a := range affected {
			movedIDs = append(movedIDs, a.ID)
			if a.Kind == string(constants.GroupCalendarDayKindTraining) && a.IsPresencial {
				candidates = append(candidates, dbs.GroupAssignment{
					GroupID: groupID, Date: a.Date.AddDate(0, 0, req.Days), Kind: a.Kind,
					IsPresencial: a.IsPresencial, TimeFrom: a.TimeFrom, TimeTo: a.TimeTo,
				})
			}
		}
		cross, same, derr := s.detectPresencialCollisions(ctx, tx, callerID, nil, movedIDs, candidates)
		if derr != nil {
			return derr
		}
		if len(cross) > 0 {
			return newCalendarPresencialCollisionError(cross)
		}
		sameWarnings = same
		// Ya no hay guard de "fecha destino ocupada" ni mapeo del "duplicate
		// key" a ErrCalendarShiftCollision: las dos piezas existían solo por el
		// unique (group_id, date), que se dropeó al permitir N asignaciones por
		// fecha. Dos asignaciones en la misma fecha son ahora un estado
		// legítimo, así que un destino ocupado no es un conflicto que haya que
		// rechazar — y el error de Postgres que se interceptaba no puede
		// ocurrir. El corrimiento va en un único UPDATE ... FROM (VALUES ...)
		// que matchea por old_date contra la imagen previa de la tabla, así que
		// el orden en que se arman los shifts no afecta el resultado (el DAO ya
		// no necesita las dos pasadas de estacionamiento ni, por lo tanto,
		// ningún orden particular de filas).
		shifts := make([]daos.GroupAssignmentShift, len(affected))
		for i, a := range affected {
			shifts[i] = daos.GroupAssignmentShift{OldDate: a.Date, NewDate: a.Date.AddDate(0, 0, req.Days)}
		}
		if err := txCalendarDao.UpdateDatesForShiftBatch(ctx, groupID, shifts); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrCalendarDayClosed) || errors.Is(err, ErrCalendarShiftCollision) || errors.Is(err, ErrCalendarPresencialCollision) {
			return calendar.CalendarMutationResponse{}, err
		}
		customlogger.Error(ctx, "error shifting calendar day", err, customlogger.TagMethod("Shift"))
		return calendar.CalendarMutationResponse{}, fmt.Errorf("error al correr fechas")
	}
	for i := range affected {
		affected[i].Date = affected[i].Date.AddDate(0, 0, req.Days)
	}
	responses, err := s.toCalendarDayResponses(ctx, affected)
	if err != nil {
		return calendar.CalendarMutationResponse{}, err
	}
	return calendar.CalendarMutationResponse{Days: responses, SameTeamWarnings: sameWarnings}, nil
}

// NextSession resuelve los banners del home (design.md D6, spec "Banners del
// home"): la próxima sesión cancelled y la próxima training del usuario, cada
// una entre todos sus grupos con membresía activa, con el filtro "hoy cuenta"
// de isCalendarDayClosed. Siempre devuelve respuesta poblable (controller ya
// nunca responde 204).
func (s *calendarService) NextSession(ctx *gin.Context, userID int64) (*calendar.NextSessionResponse, error) {
	memberships, err := s.groupUserDao.FindByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("error al buscar grupos del usuario")
	}
	groupIDs := make([]int64, len(memberships))
	for i, m := range memberships {
		groupIDs[i] = m.GroupID
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	nowHHMM := now.Format("15:04")

	days, err := s.calendarDao.FindNextForGroupsByKinds(ctx, groupIDs, []string{
		string(constants.GroupCalendarDayKindCancelled),
		string(constants.GroupCalendarDayKindTraining),
	}, today, nowHHMM)
	if err != nil {
		customlogger.Error(ctx, "error finding next banner days", err, customlogger.TagMethod("NextSession"))
		return nil, fmt.Errorf("error al buscar próxima sesión")
	}
	groupNames, err := s.groupNamesByIDs(ctx, distinctGroupIDsFromDays(days))
	if err != nil {
		return nil, err
	}
	sessionNames := s.sessionNamesByInstanceIDs(ctx, days)
	resp := &calendar.NextSessionResponse{}
	for i := range days {
		day := days[i]
		switch day.Kind {
		case string(constants.GroupCalendarDayKindCancelled):
			if resp.NextCancelled == nil {
				resp.NextCancelled = s.bannerItem(day, groupNames, sessionNames)
			}
		case string(constants.GroupCalendarDayKindTraining):
			if resp.NextTraining == nil {
				resp.NextTraining = s.trainingBannerItem(day, groupNames, sessionNames)
			}
		}
	}
	return resp, nil
}

// sessionNamesByInstanceIDs resuelve en batch los nombres de las instancias
// de los días de banner; un error de lectura deja los nombres nil sin romper
// la respuesta (misma tolerancia que el lookup por fila anterior).
func (s *calendarService) sessionNamesByInstanceIDs(ctx *gin.Context, days []dbs.GroupAssignment) map[int64]string {
	names := make(map[int64]string, len(days))
	if s.db == nil {
		return names
	}
	ids := make([]int64, 0, len(days))
	seen := make(map[int64]struct{}, len(days))
	for _, day := range days {
		if day.SessionInstanceID == nil {
			continue
		}
		if _, dup := seen[*day.SessionInstanceID]; dup {
			continue
		}
		seen[*day.SessionInstanceID] = struct{}{}
		ids = append(ids, *day.SessionInstanceID)
	}
	if len(ids) == 0 {
		return names
	}
	instances, err := daos.NewSessionInstanceDao(s.db).FindByIDs(ctx, ids)
	if err != nil {
		customlogger.Error(ctx, "error finding session instances for banner", err, customlogger.TagMethod("NextSession"))
		return names
	}
	for _, inst := range instances {
		names[inst.ID] = inst.Name
	}
	return names
}

// NextPresencialSession resuelve el banner del entrenador (design.md D7, spec
// "Banner del home — next-presencial-session del entrenador"): la próxima
// sesión training+presencial entre TODOS los grupos que administra el caller
// (owner de sus equipos), sin importar el equipo, con el filtro "hoy cuenta"
// de isCalendarDayClosed. Devuelve nil si no hay ninguna (controller → 204).
func (s *calendarService) NextPresencialSession(ctx *gin.Context, userID int64) (*calendar.NextPresencialSessionResponse, error) {
	groups, err := s.groupDao.FindByOwnerID(ctx, userID)
	if err != nil {
		customlogger.Error(ctx, "error finding administered groups", err, customlogger.TagMethod("NextPresencialSession"))
		return nil, fmt.Errorf("error al buscar grupos administrados")
	}
	if len(groups) == 0 {
		return nil, nil
	}
	groupIDs := make([]int64, len(groups))
	for i, g := range groups {
		groupIDs[i] = g.ID
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	nowHHMM := now.Format("15:04")

	day, err := s.calendarDao.FindNextPresencialForGroups(ctx, groupIDs, today, nowHHMM)
	if err != nil {
		customlogger.Error(ctx, "error finding next presencial day", err, customlogger.TagMethod("NextPresencialSession"))
		return nil, fmt.Errorf("error al buscar próxima sesión presencial")
	}
	if day == nil {
		return nil, nil
	}

	groupByID := make(map[int64]dbs.Group, len(groups))
	for _, g := range groups {
		groupByID[g.ID] = g
	}
	group, found := groupByID[day.GroupID]
	var teamIDs []int64
	if found {
		teamIDs = []int64{group.TeamID}
	}
	teams, err := s.teamDao.FindNamesByIDs(ctx, teamIDs)
	if err != nil {
		customlogger.Error(ctx, "error finding teams for banner", err, customlogger.TagMethod("NextPresencialSession"))
		return nil, fmt.Errorf("error al buscar equipos del entrenador")
	}
	teamNameByID := make(map[int64]string, len(teams))
	for _, t := range teams {
		teamNameByID[t.ID] = t.Name
	}

	resp := &calendar.NextPresencialSessionResponse{
		GroupID:   group.ID,
		GroupName: group.Name,
		TeamID:    group.TeamID,
		TeamName:  teamNameByID[group.TeamID],
		Date:      day.Date.Format("2006-01-02"),
	}
	if day.SessionInstanceID != nil && s.db != nil {
		sessionDao := daos.NewSessionInstanceDao(s.db)
		instance, err := sessionDao.FindByID(ctx, *day.SessionInstanceID)
		if err != nil {
			customlogger.Error(ctx, "error finding session instance for banner", err, customlogger.TagMethod("NextPresencialSession"))
		} else if instance != nil {
			name := instance.Name
			resp.SessionName = &name
		}
	}
	if day.TimeFrom != nil {
		formatted := day.TimeFrom.UTC().Format("15:04")
		resp.PresencialTimeFrom = &formatted
	}
	if day.TimeTo != nil {
		formatted := day.TimeTo.UTC().Format("15:04")
		resp.PresencialTimeTo = &formatted
	}
	if day.Location != nil {
		loc, err := jsonUnmarshalLocation(*day.Location)
		if err == nil {
			resp.PresencialLocation = loc
		}
	}
	return resp, nil
}

// distinctGroupIDsFromDays devuelve, en orden de aparición, los group_id
// distintos de los días resueltos — limita el lookup de nombres a lo que
// realmente se devuelve.
func distinctGroupIDsFromDays(days []dbs.GroupAssignment) []int64 {
	ids := make([]int64, 0, len(days))
	seen := make(map[int64]struct{}, len(days))
	for _, day := range days {
		if _, dup := seen[day.GroupID]; dup {
			continue
		}
		seen[day.GroupID] = struct{}{}
		ids = append(ids, day.GroupID)
	}
	return ids
}

// groupNamesByIDs resuelve los nombres de los grupos indicados en batch
// (una query de groups + una de teams para los teams de los grupos que vienen
// sin name poblado en el row), evitando N+1 por banner.
func (s *calendarService) groupNamesByIDs(ctx *gin.Context, groupIDs []int64) (map[int64]string, error) {
	names := make(map[int64]string, len(groupIDs))
	if len(groupIDs) == 0 {
		return names, nil
	}
	groups, err := s.groupDao.FindWithTeamNameByIDs(ctx, groupIDs)
	if err != nil {
		customlogger.Error(ctx, "error finding groups for banner", err, customlogger.TagMethod("NextSession"))
		return nil, fmt.Errorf("error al buscar grupos del usuario")
	}
	for _, g := range groups {
		if g.Name != "" {
			names[g.ID] = g.Name
			continue
		}
		names[g.ID] = g.TeamName
	}
	return names, nil
}

// bannerItem arma el shape común del banner. session_name sale de la
// instancia congelada (nil si la instancia falta — no rompe).
func (s *calendarService) bannerItem(day dbs.GroupAssignment, groupNames, sessionNames map[int64]string) *calendar.NextSessionBannerItem {
	item := &calendar.NextSessionBannerItem{
		GroupID:   day.GroupID,
		GroupName: groupNames[day.GroupID],
		Date:      day.Date.Format("2006-01-02"),
	}
	if day.SessionInstanceID != nil {
		if name, ok := sessionNames[*day.SessionInstanceID]; ok {
			item.SessionName = &name
		}
	}
	return item
}

// trainingBannerItem agrega los datos presenciales al banner común.
func (s *calendarService) trainingBannerItem(day dbs.GroupAssignment, groupNames, sessionNames map[int64]string) *calendar.NextTrainingBannerItem {
	item := &calendar.NextTrainingBannerItem{
		NextSessionBannerItem: *s.bannerItem(day, groupNames, sessionNames),
		IsPresencial:          day.IsPresencial,
	}
	if day.IsPresencial {
		if day.TimeFrom != nil {
			formatted := day.TimeFrom.UTC().Format("15:04")
			item.PresencialTimeFrom = &formatted
		}
		if day.TimeTo != nil {
			formatted := day.TimeTo.UTC().Format("15:04")
			item.PresencialTimeTo = &formatted
		}
		if day.Location != nil {
			loc, err := jsonUnmarshalLocation(*day.Location)
			if err == nil {
				item.PresencialLocation = loc
			}
		}
	}
	return item
}

// MemberCalendar resuelve el calendario agregado del corredor (design.md D8,
// spec "Calendario agregado del corredor"): los días de calendario de TODOS
// los grupos con membresía activa del usuario en el rango, ordenados por
// fecha, con group_name/team_name resueltos server-side en una sola consulta
// con JOIN groups→teams (sin N+1).
//
// Task 16 (asignaciones-multiples-por-dia, spec §9.3): suma
// presencial_collision sobre el mismo conjunto de filas, en memoria, igual
// que AdministeredCalendar (collisionsByDayID) — sin ninguna query extra. La
// diferencia real con AdministeredCalendar es el insumo: acá los grupos
// pueden pertenecer a equipos de DUEÑOS DISTINTOS (el corredor es miembro,
// no dueño), así que la colisión puede cruzar entrenadores que no se ven
// entre sí. Es un aviso de LECTURA — nunca bloquea el 200 de este endpoint.
func (s *calendarService) MemberCalendar(ctx *gin.Context, userID int64, from, to time.Time) ([]calendar.AggregateCalendarDayResponse, error) {
	memberships, err := s.groupUserDao.FindByUserID(ctx, userID)
	if err != nil {
		customlogger.Error(ctx, "error finding memberships for member-calendar", err, customlogger.TagMethod("MemberCalendar"))
		return nil, fmt.Errorf("error al buscar grupos del usuario")
	}
	if len(memberships) == 0 {
		return []calendar.AggregateCalendarDayResponse{}, nil
	}
	groupIDs := make([]int64, len(memberships))
	for i, m := range memberships {
		groupIDs[i] = m.GroupID
	}

	days, err := s.calendarDao.FindForGroupsInRange(ctx, groupIDs, from, to)
	if err != nil {
		customlogger.Error(ctx, "error listing aggregated calendar days", err, customlogger.TagMethod("MemberCalendar"))
		return nil, fmt.Errorf("error al listar calendario")
	}
	if len(days) == 0 {
		return []calendar.AggregateCalendarDayResponse{}, nil
	}

	groups, err := s.groupDao.FindWithTeamNameByIDs(ctx, distinctGroupIDsFromDays(days))
	if err != nil {
		customlogger.Error(ctx, "error finding groups for member-calendar", err, customlogger.TagMethod("MemberCalendar"))
		return nil, fmt.Errorf("error al buscar grupos del usuario")
	}
	// groupByIDWithTeamName mantiene el shape original (lookup de
	// group_name/team_name para el merge de abajo); groupByID/teamNameByID
	// son la MISMA información reempaquetada en las dos maps que pide
	// collisionsByDayID (dbs.Group + nombre de equipo por team_id) — sin
	// ninguna query adicional, solo una adaptación en memoria de lo que
	// FindWithTeamNameByIDs ya trajo (Ruling E16.1: el único dato distinto
	// de AdministeredCalendar es qué grupos entraron en `groupIDs` más
	// arriba — acá los del usuario MIEMBRO, no los que administra, y esos
	// grupos pueden pertenecer a equipos de dueños distintos).
	groupByIDWithTeamName := make(map[int64]daos.GroupWithTeamName, len(groups))
	groupByID := make(map[int64]dbs.Group, len(groups))
	teamNameByID := make(map[int64]string, len(groups))
	for _, g := range groups {
		groupByIDWithTeamName[g.ID] = g
		groupByID[g.ID] = dbs.Group{ID: g.ID, Name: g.Name, TeamID: g.TeamID}
		teamNameByID[g.TeamID] = g.TeamName
	}

	// Colisión cross-equipo entre grupos del corredor (spec §9.3: aviso de
	// LECTURA, nunca bloqueante) — misma lógica en memoria que
	// AdministeredCalendar, cero queries extra.
	collisionByDayID := collisionsByDayID(days, groupByID, teamNameByID)

	// La DAO ordena por fecha; el merge multi-grupo conserva ese orden (los
	// días de la misma fecha quedan adyacentes, agrupados por grupo). Los
	// items van con los campos de CalendarDayResponse + nombres embebidos
	// planos; el session_instance embebido sale del batch de
	// toCalendarDayResponses (mismo shape que toCalendarDayResponse).
	bases, err := s.toCalendarDayResponses(ctx, days)
	if err != nil {
		return nil, err
	}
	responses := make([]calendar.AggregateCalendarDayResponse, len(days))
	for i, base := range bases {
		d := days[i]
		group := groupByIDWithTeamName[d.GroupID]
		responses[i] = calendar.AggregateCalendarDayResponse{
			CalendarDayResponse: base,
			GroupID:             group.ID,
			GroupName:           group.Name,
			TeamID:              group.TeamID,
			TeamName:            group.TeamName,
			PresencialCollision: collisionByDayID[d.ID],
		}
	}
	return responses, nil
}

// AdministeredCalendar resuelve el calendario agregado del entrenador
// (design.md D8, spec "Calendario agregado del entrenador con marcado de
// colisiones"): mismo shape que member-calendar pero sobre los grupos que
// administra (owner de los equipos), y cada día presencial del resultado se
// cruza contra los demás días presenciales administrados de la misma fecha:
// si superpone, trae presencial_collision {type, conflicts} (cross_team gana
// sobre same_team; conflicts lista todos los colisionantes). La detección es
// de LECTURA sobre datos actuales: también marca colisiones viejas guardadas
// antes del guard de escritura.
func (s *calendarService) AdministeredCalendar(ctx *gin.Context, userID int64, from, to time.Time) ([]calendar.AggregateCalendarDayResponse, error) {
	groups, err := s.groupDao.FindByOwnerIDWithTeamName(ctx, userID)
	if err != nil {
		customlogger.Error(ctx, "error finding administered groups", err, customlogger.TagMethod("AdministeredCalendar"))
		return nil, fmt.Errorf("error al buscar grupos administrados")
	}
	if len(groups) == 0 {
		return []calendar.AggregateCalendarDayResponse{}, nil
	}
	groupIDs := make([]int64, len(groups))
	groupByID := make(map[int64]dbs.Group, len(groups))
	teamNameByID := make(map[int64]string, len(groups))
	for i, g := range groups {
		groupIDs[i] = g.ID
		groupByID[g.ID] = dbs.Group{ID: g.ID, Name: g.Name, TeamID: g.TeamID}
		teamNameByID[g.TeamID] = g.TeamName
	}

	days, err := s.calendarDao.FindForGroupsInRange(ctx, groupIDs, from, to)
	if err != nil {
		customlogger.Error(ctx, "error listing aggregated calendar days", err, customlogger.TagMethod("AdministeredCalendar"))
		return nil, fmt.Errorf("error al listar calendario")
	}
	if len(days) == 0 {
		return []calendar.AggregateCalendarDayResponse{}, nil
	}

	// Detección de colisiones en lote (design.md D8), en memoria sobre las
	// filas ya consultadas — cero queries extra (ver collisionsByDayID).
	collisionByDayID := collisionsByDayID(days, groupByID, teamNameByID)

	// Mismo merge que member-calendar: la DAO ordena por fecha; el item lleva
	// los campos de CalendarDayResponse + nombres embebidos planos, y el
	// presencial_collision solo cuando el día colisiona.
	bases, err := s.toCalendarDayResponses(ctx, days)
	if err != nil {
		return nil, err
	}
	responses := make([]calendar.AggregateCalendarDayResponse, len(days))
	for i, base := range bases {
		d := days[i]
		group := groupByID[d.GroupID]
		responses[i] = calendar.AggregateCalendarDayResponse{
			CalendarDayResponse: base,
			GroupID:             group.ID,
			GroupName:           group.Name,
			TeamID:              group.TeamID,
			TeamName:            teamNameByID[group.TeamID],
			PresencialCollision: collisionByDayID[d.ID],
		}
	}
	return responses, nil
}

func (s *calendarService) CalendarSummary(ctx *gin.Context, userID int64) ([]calendar.CalendarSummaryItem, error) {
	rows, err := s.groupUserDao.FindActiveWithGroupByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("error al buscar grupos del usuario")
	}
	items := make([]calendar.CalendarSummaryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, calendar.CalendarSummaryItem{GroupID: row.GroupID, GroupName: row.GroupName})
	}
	return items, nil
}
