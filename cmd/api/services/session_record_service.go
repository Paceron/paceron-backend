package services

import (
	"errors"
	"fmt"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/runnersession"

	"github.com/gin-gonic/gin"
)

// SessionRecordResult es lo que quedó guardado, más lo que el controller necesita
// para los hooks que ya corren al crear y al terminar.
type SessionRecordResult struct {
	RunnerSession   *dbs.RunnerSession
	StateCreated    bool
	CalendarDay     *dbs.GroupAssignment
	CalendarOwnerID *int64
	Saved           *daos.SessionRecordResult
	SetsSent        int
	PointsSent      int
}

// SessionRecordServiceInterface guarda de una vez una sesión que el corredor ya
// terminó en su teléfono.
type SessionRecordServiceInterface interface {
	// Record aplica las mismas reglas que crear el estado, subir cada serie con sus
	// puntos y cerrar. Es idempotente: si se corta a la mitad, repetir el mismo
	// pedido completa lo que falte sin duplicar.
	Record(ctx *gin.Context, authUserID, sessionInstanceID int64, req runnersession.RecordSessionRequest) (*SessionRecordResult, error)
}

type sessionRecordService struct {
	*runnerSessionService
	recordDao daos.SessionRecordDAOInterface
}

func NewSessionRecordService(runnerSessionDao daos.RunnerSessionDAOInterface, sessionInstanceDao daos.SessionInstanceDaoInterface, recordDao daos.SessionRecordDAOInterface, presencial PresencialSessionServiceInterface, competitionDAO daos.CompetitionDAOInterface) SessionRecordServiceInterface {
	return &sessionRecordService{
		runnerSessionService: &runnerSessionService{
			runnerSessionDao:   runnerSessionDao,
			sessionInstanceDao: sessionInstanceDao,
			presencial:         presencial,
			competitionDAO:     competitionDAO,
		},
		recordDao: recordDao,
	}
}

func (s *sessionRecordService) Record(ctx *gin.Context, authUserID, sessionInstanceID int64, req runnersession.RecordSessionRequest) (*SessionRecordResult, error) {
	if req.Status != runnersession.RunnerSessionStatusFinished && req.Status != runnersession.RunnerSessionStatusInterrupted {
		return nil, fmt.Errorf("%w: status solo admite 'finished' o 'interrupted'", ErrRunnerSessionInvalid)
	}
	if req.StartDate.IsZero() {
		return nil, fmt.Errorf("%w: start_date es obligatorio", ErrRunnerSessionInvalid)
	}
	sets, pointCount, err := toRecordSets(sessionInstanceID, authUserID, req)
	if err != nil {
		return nil, err
	}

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

	if len(sets) > 0 {
		exercises, teamID, err := s.recordDao.ExercisesAndTeam(ctx, sessionInstanceID)
		if err != nil {
			return nil, err
		}
		for i := range sets {
			if !exercises[sets[i].Feedback.AssignedExerciseID] {
				return nil, fmt.Errorf("%w: exercise_instance_id no pertenece a la sesión asignada", ErrRunnerSessionInvalid)
			}
			sets[i].Feedback.TeamID = teamID
			sets[i].Feedback.AthleteUserID = athleteUserID
		}
	}

	result := &SessionRecordResult{SetsSent: len(sets), PointsSent: pointCount}
	// Primero se busca: si el corredor ya había empezado, el gate presencial y la
	// competencia se validaron en ese momento.
	current, err := s.runnerSessionDao.GetBySessionAndAthlete(ctx, sessionInstanceID, athleteUserID)
	if errors.Is(err, daos.ErrRunnerSessionNotFound) {
		current, result.CalendarDay, result.CalendarOwnerID, result.StateCreated, err = s.createState(ctx, authUserID, sessionInstanceID, athleteUserID, req.StartDate, req.CompetitionID)
	}
	if err != nil {
		return nil, err
	}

	if result.Saved, err = s.recordDao.SaveSets(ctx, sets); err != nil {
		return nil, err
	}
	if result.RunnerSession, err = s.applyStatus(ctx, current, sessionInstanceID, athleteUserID, req.Status); err != nil {
		return nil, err
	}
	return result, nil
}

// toRecordSets valida las series y sus puntos con las reglas de POST
// /workout-feedback y POST /points, antes de escribir nada.
func toRecordSets(sessionInstanceID, ownerUserID int64, req runnersession.RecordSessionRequest) ([]daos.SessionRecordSet, int, error) {
	invalid := func(format string, args ...any) ([]daos.SessionRecordSet, int, error) {
		return nil, 0, fmt.Errorf("%w: "+format, append([]any{ErrRunnerSessionInvalid}, args...)...)
	}
	if req.ReportSource == "" {
		return invalid("report_source es obligatorio")
	}
	if len(req.Sets) > runnersession.MaxRecordSets {
		return invalid("sets no puede superar %d series", runnersession.MaxRecordSets)
	}
	sessionDate, err := parseSessionDate(req.SessionDate)
	if err != nil {
		return invalid("%v", err)
	}

	sets := make([]daos.SessionRecordSet, 0, len(req.Sets))
	pointCount := 0
	for i := range req.Sets {
		in := &req.Sets[i]
		if in.ExerciseInstanceID <= 0 {
			return invalid("exercise_instance_id debe ser mayor a 0")
		}
		if in.SetNumber < 0 {
			return invalid("set_number debe ser mayor o igual a 0")
		}
		if err := validateMetrics(validateMetricsInput{
			DurationMs:       in.DurationMs,
			ActiveDurationMs: in.ActiveDurationMs,
			DistanceMeters:   in.DistanceMeters,
			StartedAt:        in.StartedAt,
			EndedAt:          in.EndedAt,
		}); err != nil {
			return nil, 0, err
		}
		pointCount += len(in.Points)
		if pointCount > runnersession.MaxRecordPoints {
			return invalid("la sesión no puede superar %d puntos", runnersession.MaxRecordPoints)
		}
		points := make([]dbs.WorkoutFeedbackPoint, 0, len(in.Points))
		for _, p := range in.Points {
			if p.Order < 0 {
				return invalid("order debe ser mayor o igual a 0")
			}
			if p.Latitude < -90 || p.Latitude > 90 {
				return invalid("latitude debe estar entre -90 y 90")
			}
			if p.Longitude < -180 || p.Longitude > 180 {
				return invalid("longitude debe estar entre -180 y 180")
			}
			if p.RecordedAt.IsZero() {
				return invalid("recorded_at es obligatorio")
			}
			points = append(points, dbs.WorkoutFeedbackPoint{
				SessionInstanceID:  sessionInstanceID,
				ExerciseInstanceID: in.ExerciseInstanceID,
				Order:              p.Order,
				Latitude:           p.Latitude,
				Longitude:          p.Longitude,
				RecordedAt:         p.RecordedAt,
			})
		}
		sets = append(sets, daos.SessionRecordSet{
			Points: points,
			Feedback: dbs.WorkoutFeedback{
				AssignedSessionID:   sessionInstanceID,
				AssignedExerciseID:  in.ExerciseInstanceID,
				FeedbackOwnerUserID: ownerUserID,
				ReportSource:        req.ReportSource,
				SessionDate:         sessionDate,
				SetNumber:           in.SetNumber,
				StartedAt:           in.StartedAt,
				EndedAt:             in.EndedAt,
				DurationMs:          in.DurationMs,
				ActiveDurationMs:    in.ActiveDurationMs,
				DistanceMeters:      in.DistanceMeters,
				CompletionStatus:    in.CompletionStatus,
				MediaURLs:           textArray(nil),
			},
		})
	}
	return sets, pointCount, nil
}
