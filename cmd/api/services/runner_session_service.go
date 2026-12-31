package services

import (
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/competition"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/runnersession"
	"simple-arq-golang/cmd/api/utils/gametime"
)

// Errores de negocio del módulo de estado de sesión del corredor. El controller
// los mapea a 400/403/404 vía errors.Is.
var (
	ErrRunnerSessionInvalid    = errors.New("datos inválidos")
	ErrRunnerSessionForbidden  = errors.New("no tenés permisos para operar sobre este estado de sesión")
	ErrSessionInstanceNotFound = errors.New("sesión asignada no encontrada")
)

// RunnerSessionServiceInterface define las operaciones de negocio del estado de
// sesión del corredor (runner_session). El atleta es siempre el auth salvo que
// un entrenador autorizado (owner de un equipo al que pertenezca ese atleta) lo
// indique explícitamente; la creación es idempotente.
type RunnerSessionServiceInterface interface {
	// Create crea el estado en wip (start_date provista por el cliente) o, si
	// ya existía la fila (idempotencia), devuelve la actual. created es true
	// solo si se creó. calendarDay y calendarDayOwnerID son el día y el owner
	// resueltos por el gate presencial (nil si no hay gate, día inexistente o
	// no presencial): el controller los pasa al hook de apertura para evitar
	// repetir la lectura combinada (D3).
	Create(ctx *gin.Context, authUserID, sessionInstanceID int64, req runnersession.CreateRunnerSessionRequest) (*dbs.RunnerSession, *dbs.GroupAssignment, *int64, bool, error)
	// Finish aplica la transición de status pedida (finished|interrupted) con
	// end_date = now() del servidor. Idempotente si la fila ya está en el
	// status destino; finished→interrupted es rechazada (400).
	Finish(ctx *gin.Context, authUserID, sessionInstanceID int64, req runnersession.RunnerStatusRequest) (*dbs.RunnerSession, error)
	// Get devuelve el estado actual (404 si no existe la fila).
	Get(ctx *gin.Context, authUserID, sessionInstanceID int64, athleteUserID *int64) (*dbs.RunnerSession, error)
}

type runnerSessionService struct {
	runnerSessionDao daos.RunnerSessionDAOInterface
	// sessionInstanceDao valida el acceso del atleta efectivo a la instancia
	// (misma regla dual que feedback/calendario). Obligatorio en producción:
	// sin él Create/Finish/Get fallan cerrado.
	sessionInstanceDao daos.SessionInstanceDaoInterface
	// presencial es opcional (nil en tests = sin gate ni hooks calendario):
	// el gate D9 del día presencial corre dentro de Create para respetar el
	// orden 404 instancia → 403 atleta ajeno → 409 del gate.
	presencial PresencialSessionServiceInterface
	// competitionDAO es opcional (nil en tests viejos): valida la marca de
	// competencia del intento (E4.1) antes del write.
	competitionDAO daos.CompetitionDAOInterface
}

// NewRunnerSessionServiceWithAccess crea el service con el DAO de instancias
// que aplica el guard de acceso. Es la ruta de producción.
func NewRunnerSessionServiceWithAccess(runnerSessionDao daos.RunnerSessionDAOInterface, sessionInstanceDao daos.SessionInstanceDaoInterface, presencial PresencialSessionServiceInterface, competitionDAO ...daos.CompetitionDAOInterface) RunnerSessionServiceInterface {
	svc := &runnerSessionService{
		runnerSessionDao:   runnerSessionDao,
		sessionInstanceDao: sessionInstanceDao,
		presencial:         presencial,
	}
	if len(competitionDAO) > 0 && competitionDAO[0] != nil {
		svc.competitionDAO = competitionDAO[0]
	}
	return svc
}

// NewRunnerSessionService conserva el constructor histórico sin DAO de
// instancias: Create/Finish/Get fallan cerrado (error explícito) porque el
// guard de acceso no se puede validar. No usar en producción.
func NewRunnerSessionService(runnerSessionDao daos.RunnerSessionDAOInterface, presencial PresencialSessionServiceInterface, competitionDAO ...daos.CompetitionDAOInterface) RunnerSessionServiceInterface {
	return NewRunnerSessionServiceWithAccess(runnerSessionDao, nil, presencial, competitionDAO...)
}

// errInstanceAccessUnavailable señala un service mal cableado: sin DAO no se
// puede comprobar el acceso y el guard falla cerrado (500 en el controller).
var errInstanceAccessUnavailable = errors.New("no se puede validar el acceso a la sesión: sessionInstanceDao no configurado")

// requireInstanceAccessForCaller valida al atleta efectivo y, cuando el caller
// es un coach, también al caller: un entrenador solo opera sobre un atleta en
// una instancia a la que él mismo tiene acceso. Ambos se resuelven en una sola
// consulta batch (D4); el caso self no duplica el usuario.
func (s *runnerSessionService) requireInstanceAccessForCaller(ctx *gin.Context, sessionInstanceID, authUserID, athleteUserID int64) error {
	if s.sessionInstanceDao == nil {
		return errInstanceAccessUnavailable
	}
	userIDs := []int64{athleteUserID}
	if authUserID != athleteUserID {
		userIDs = append(userIDs, authUserID)
	}
	access, err := s.sessionInstanceDao.HasInstanceAccessBatch(ctx, sessionInstanceID, userIDs)
	if err != nil {
		return err
	}
	if !access[athleteUserID] {
		return ErrRunnerSessionForbidden
	}
	if authUserID != athleteUserID && !access[authUserID] {
		return ErrRunnerSessionForbidden
	}
	return nil
}

// validateCompetitionIntent aplica las reglas del intento tagueado (D9): la
// competencia debe existir, estar active, el caller ser participante, el
// instante actual estar dentro del rango activo y respetar el anclaje de
// instancia en los dos sentidos (una route solo taguea sobre su propia
// instancia sintética; una instancia sintética solo acepta a su dueña, lo que
// también bloquea el mixeo de tipos). Cualquier falla es 400.
func (s *runnerSessionService) validateCompetitionIntent(ctx *gin.Context, sessionInstanceID, authUserID int64, competitionID *int64) error {
	if s.competitionDAO == nil {
		return fmt.Errorf("%w: competition_id no se puede resolver en este ámbito", ErrRunnerSessionInvalid)
	}
	comp, err := s.competitionDAO.FindByID(ctx, *competitionID)
	if err != nil {
		if errors.Is(err, daos.ErrCompetitionNotFound) {
			return fmt.Errorf("%w: la competencia indicada no existe", ErrRunnerSessionInvalid)
		}
		return fmt.Errorf("error al validar la competencia del intento")
	}
	if comp.Status != competition.StatusActive {
		return fmt.Errorf("%w: la competencia no está activa", ErrRunnerSessionInvalid)
	}
	isParticipant, err := s.competitionDAO.IsParticipant(ctx, comp.ID, authUserID)
	if err != nil {
		return fmt.Errorf("error al validar la competencia del intento")
	}
	if !isParticipant {
		return fmt.Errorf("%w: no sos participante de la competencia", ErrRunnerSessionInvalid)
	}
	now := gametime.Now()
	if now.Before(comp.StartAt) {
		return fmt.Errorf("%w: la competencia todavía no empezó", ErrRunnerSessionInvalid)
	}
	if comp.EndAt != nil && now.After(*comp.EndAt) {
		return fmt.Errorf("%w: la competencia ya terminó", ErrRunnerSessionInvalid)
	}
	if comp.Type == competition.TypeRoute {
		// Route SIEMPRE tiene instancia sintética (D1); el nil-check es
		// defensivo. Anchor distinto = instancia de otra competencia.
		if comp.RouteSessionInstanceID == nil || sessionInstanceID != *comp.RouteSessionInstanceID {
			return fmt.Errorf("%w: la competencia indicada no corresponde a esta sesión", ErrRunnerSessionInvalid)
		}
	}
	// Anclaje inverso: si la instancia pedida es la sintética de una route
	// (dueña en DB), solo la dueña puede taguearse sobre ella — cubre el
	// mixeo de tipos (comp metric/ajena sobre instancia de route). Sin el
	// intento tagueado no se pasa por acá, y una instancia regular de
	// calendario no ancla a ninguna.
	anchor, err := s.competitionDAO.FindByRouteSessionInstance(ctx, sessionInstanceID)
	if err != nil && !errors.Is(err, daos.ErrCompetitionNotFound) {
		return fmt.Errorf("error al validar la competencia del intento")
	}
	if anchor != nil && anchor.ID != comp.ID {
		return fmt.Errorf("%w: la competencia indicada no corresponde a esta sesión", ErrRunnerSessionInvalid)
	}
	return nil
}

// Create valida la sesión, resuelve el atleta y crea el estado en wip de forma
// idempotente: si la fila ya existía devuelve la actual (created=false), sin
// pisar start_date ni bajar de finished a wip. Devuelve además el día y el
// owner resueltos por el gate presencial (nil si no se cargaron) para que el
// hook de apertura no repita la lectura combinada (D3).
func (s *runnerSessionService) Create(ctx *gin.Context, authUserID, sessionInstanceID int64, req runnersession.CreateRunnerSessionRequest) (*dbs.RunnerSession, *dbs.GroupAssignment, *int64, bool, error) {
	exists, err := s.runnerSessionDao.SessionInstanceExists(ctx, sessionInstanceID)
	if err != nil {
		return nil, nil, nil, false, err
	}
	if !exists {
		return nil, nil, nil, false, ErrSessionInstanceNotFound
	}
	if req.StartDate.IsZero() {
		return nil, nil, nil, false, fmt.Errorf("%w: start_date es obligatorio", ErrRunnerSessionInvalid)
	}

	athleteUserID, err := s.resolveAthlete(ctx, authUserID, req.AthleteUserID)
	if err != nil {
		return nil, nil, nil, false, err
	}

	// Acceso del atleta efectivo (y del caller coach si aplica) a la
	// instancia, después del 403 de resolveAthlete y antes del gate/WRITE.
	if err := s.requireInstanceAccessForCaller(ctx, sessionInstanceID, authUserID, athleteUserID); err != nil {
		return nil, nil, nil, false, err
	}

	return s.createState(ctx, authUserID, sessionInstanceID, athleteUserID, req.StartDate, req.CompetitionID)
}

// createState corre el gate presencial y la validación de competencia y crea la
// fila en wip. Los accesos ya están resueltos por el caller.
func (s *runnerSessionService) createState(ctx *gin.Context, authUserID, sessionInstanceID, athleteUserID int64, startDate time.Time, competitionID *int64) (*dbs.RunnerSession, *dbs.GroupAssignment, *int64, bool, error) {
	// Gate presencial D9: después de resolveAthlete (403 precede al 409) y
	// antes del write — un día cerrado/sin abrir no acepta entrada del
	// corredor. Owner exento (CheckAthleteEntry lo resuelve). El día y su
	// owner viajan hacia arriba: el hook de apertura del controller los
	// reutiliza sin otra lectura combinada (D3).
	var calendarDay *dbs.GroupAssignment
	var calendarDayOwnerID *int64
	if s.presencial != nil {
		var err error
		calendarDay, calendarDayOwnerID, err = s.presencial.CheckAthleteEntry(ctx, sessionInstanceID, authUserID)
		if err != nil {
			return nil, nil, nil, false, err
		}
	}

	// Marca de competencia (E4.1): validar ANTES del write; sin el campo el
	// flujo es byte-idéntico al de siempre.
	if competitionID != nil {
		if err := s.validateCompetitionIntent(ctx, sessionInstanceID, athleteUserID, competitionID); err != nil {
			return nil, nil, nil, false, err
		}
	}

	rs := &dbs.RunnerSession{
		SessionInstanceID: sessionInstanceID,
		AthleteUserID:     athleteUserID,
		Status:            runnersession.RunnerSessionStatusWip,
		StartDate:         startDate,
		CompetitionID:     competitionID,
	}
	created, err := s.runnerSessionDao.Create(ctx, rs)
	if err != nil {
		return nil, nil, nil, false, err
	}
	if !created {
		current, err := s.runnerSessionDao.GetBySessionAndAthlete(ctx, sessionInstanceID, athleteUserID)
		if err != nil {
			return nil, nil, nil, false, err
		}
		return current, calendarDay, calendarDayOwnerID, false, nil
	}
	return rs, calendarDay, calendarDayOwnerID, true, nil
}

// Finish aplica la transición de status pedida (finished|interrupted) con
// end_date seteada por el servidor. Idempotente: pedir el status que ya tiene
// la fila la devuelve sin cambios. finished→interrupted es ilegal (400) y una
// fila finished jamás cambia. Sin fila → ErrRunnerSessionNotFound (404).
//
// Legales: wip→finished, wip→interrupted, interrupted→finished (re-setea
// end_date = now, momento del finish explícito).
func (s *runnerSessionService) Finish(ctx *gin.Context, authUserID, sessionInstanceID int64, req runnersession.RunnerStatusRequest) (*dbs.RunnerSession, error) {
	if req.Status != runnersession.RunnerSessionStatusFinished && req.Status != runnersession.RunnerSessionStatusInterrupted {
		return nil, fmt.Errorf("%w: status solo admite 'finished' o 'interrupted'", ErrRunnerSessionInvalid)
	}

	// Instancia inexistente = 404 antes del guard de acceso (403).
	exists, err := s.runnerSessionDao.SessionInstanceExists(ctx, sessionInstanceID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrSessionInstanceNotFound
	}

	athleteUserID, err := s.resolveAthlete(ctx, authUserID, req.AthleteUserID)
	if err != nil {
		return nil, err
	}

	if err := s.requireInstanceAccessForCaller(ctx, sessionInstanceID, authUserID, athleteUserID); err != nil {
		return nil, err
	}

	current, err := s.runnerSessionDao.GetBySessionAndAthlete(ctx, sessionInstanceID, athleteUserID)
	if err != nil {
		return nil, err
	}
	return s.applyStatus(ctx, current, sessionInstanceID, athleteUserID, req.Status)
}

// applyStatus aplica la transición sobre la fila ya leída.
func (s *runnerSessionService) applyStatus(ctx *gin.Context, current *dbs.RunnerSession, sessionInstanceID, athleteUserID int64, status string) (*dbs.RunnerSession, error) {
	if current.Status == status {
		return current, nil
	}
	if current.Status == runnersession.RunnerSessionStatusFinished {
		return nil, fmt.Errorf("%w: no se puede interrumpir una sesión ya finalizada", ErrRunnerSessionInvalid)
	}

	now := time.Now()
	updated, err := s.runnerSessionDao.UpdateStatus(ctx, current.ID, status, []string{runnersession.RunnerSessionStatusWip, runnersession.RunnerSessionStatusInterrupted}, now)
	if err != nil {
		return nil, err
	}
	if updated != nil {
		return updated, nil
	}
	// El guard SQL no matcheó (carrera con otra transición): conservar la
	// relectura de antes solo para ese caso.
	return s.runnerSessionDao.GetBySessionAndAthlete(ctx, sessionInstanceID, athleteUserID)
}

// Get devuelve el estado actual de la sesión para el atleta resuelto (self por
// default). Sin fila → 404.
func (s *runnerSessionService) Get(ctx *gin.Context, authUserID, sessionInstanceID int64, athleteUserID *int64) (*dbs.RunnerSession, error) {
	// Instancia inexistente = 404 antes del guard de acceso (403).
	exists, err := s.runnerSessionDao.SessionInstanceExists(ctx, sessionInstanceID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrSessionInstanceNotFound
	}
	target, err := s.resolveAthlete(ctx, authUserID, athleteUserID)
	if err != nil {
		return nil, err
	}
	if err := s.requireInstanceAccessForCaller(ctx, sessionInstanceID, authUserID, target); err != nil {
		return nil, err
	}
	return s.runnerSessionDao.GetBySessionAndAthlete(ctx, sessionInstanceID, target)
}

// resolveAthlete aplica la matriz: sin athlete_user_id el atleta es el auth;
// si viene ajeno, el auth debe ser owner de un equipo al que pertenezca ese
// atleta (misma lógica que el módulo de feedback).
func (s *runnerSessionService) resolveAthlete(ctx *gin.Context, authUserID int64, athleteUserID *int64) (int64, error) {
	if athleteUserID == nil || *athleteUserID == authUserID {
		return authUserID, nil
	}
	if *athleteUserID <= 0 {
		return 0, fmt.Errorf("%w: athlete_user_id debe ser un número entero mayor a 0", ErrRunnerSessionInvalid)
	}
	inOwnedTeam, err := s.runnerSessionDao.ExistsUserInTeamOwnedBy(ctx, *athleteUserID, authUserID)
	if err != nil {
		return 0, err
	}
	if !inOwnedTeam {
		return 0, ErrRunnerSessionForbidden
	}
	return *athleteUserID, nil
}
