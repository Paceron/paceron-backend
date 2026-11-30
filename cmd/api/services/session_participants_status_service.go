package services

import (
	"errors"
	"sort"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/runnersession"
)

// Errores de negocio del estado batch de participantes. El controller los mapea
// a 403/404 vía errors.Is.
var (
	ErrParticipantsNotFound  = errors.New("sesión de participantes no encontrada")
	ErrParticipantsForbidden = errors.New("no tenés permisos para consultar los participantes de esta sesión")
)

// SessionParticipantsStatusServiceInterface expone el estado batch de los
// participantes de una sesión en vivo para owner/entrenador del equipo.
type SessionParticipantsStatusServiceInterface interface {
	// GetParticipantsStatus resuelve en un número constante de lecturas el
	// estado de cada miembro activo del grupo de la asignación y el feedback
	// mínimo de la sesión.
	GetParticipantsStatus(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error)
}

type sessionParticipantsStatusService struct {
	groupAssignmentDao daos.GroupAssignmentDaoInterface
	groupUserDao       daos.GroupUserDaoInterface
	teamMembershipDao  daos.TeamMembershipDAOInterface
	runnerSessionDao   daos.RunnerSessionDAOInterface
	workoutFeedbackDao daos.WorkoutFeedbackDAOInterface
}

// NewSessionParticipantsStatusService crea el servicio con sus cinco lecturas
// batch (asignación+equipo, rol, roster, runner_session y feedback).
func NewSessionParticipantsStatusService(
	groupAssignmentDao daos.GroupAssignmentDaoInterface,
	groupUserDao daos.GroupUserDaoInterface,
	teamMembershipDao daos.TeamMembershipDAOInterface,
	runnerSessionDao daos.RunnerSessionDAOInterface,
	workoutFeedbackDao daos.WorkoutFeedbackDAOInterface,
) SessionParticipantsStatusServiceInterface {
	return &sessionParticipantsStatusService{
		groupAssignmentDao: groupAssignmentDao,
		groupUserDao:       groupUserDao,
		teamMembershipDao:  teamMembershipDao,
		runnerSessionDao:   runnerSessionDao,
		workoutFeedbackDao: workoutFeedbackDao,
	}
}

// GetParticipantsStatus implementa el contrato batch: la sesión se resuelve por
// su asignación de calendario (404 si no hay día, grupo o equipo activo) y la
// autorización usa el rol efectivo del equipo — no la matriz individual del
// corredor.
func (s *sessionParticipantsStatusService) GetParticipantsStatus(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error) {
	day, teamID, err := s.groupAssignmentDao.FindWithTeamBySessionInstanceID(ctx, sessionInstanceID)
	if err != nil {
		return nil, err
	}
	if day == nil || teamID == nil {
		return nil, ErrParticipantsNotFound
	}

	// EffectiveTeamRole no filtra team_users.status (paridad con el acceso
	// existente): una membresía inactive no borrada conserva el rol.
	role, teamExists, err := s.teamMembershipDao.EffectiveTeamRole(ctx, *teamID, authUserID)
	if err != nil {
		return nil, err
	}
	if !teamExists {
		return nil, ErrParticipantsNotFound
	}
	if role != string(constants.TeamUserRoleEntrenador) {
		return nil, ErrParticipantsForbidden
	}

	roster, err := s.groupUserDao.FindByGroupID(ctx, day.GroupID)
	if err != nil {
		return nil, err
	}
	athleteIDs := make([]int64, 0, len(roster))
	inRoster := make(map[int64]struct{}, len(roster))
	for _, member := range roster {
		if _, seen := inRoster[member.UserID]; seen {
			continue
		}
		inRoster[member.UserID] = struct{}{}
		athleteIDs = append(athleteIDs, member.UserID)
	}
	sort.Slice(athleteIDs, func(i, j int) bool { return athleteIDs[i] < athleteIDs[j] })

	sessions, err := s.runnerSessionDao.FindBySessionInstanceID(ctx, sessionInstanceID)
	if err != nil {
		return nil, err
	}
	sessionByAthlete := make(map[int64]*runnersession.ParticipantRunnerSession, len(sessions))
	for i := range sessions {
		rs := sessions[i]
		sessionByAthlete[rs.AthleteUserID] = runnerSessionResponse(&rs)
	}

	feedbackRows, err := s.workoutFeedbackDao.FindMinimalBySession(ctx, sessionInstanceID)
	if err != nil {
		return nil, err
	}
	feedback := make([]runnersession.ParticipantFeedback, 0, len(feedbackRows))
	for _, row := range feedbackRows {
		if _, ok := inRoster[row.AthleteUserID]; !ok {
			continue
		}
		feedback = append(feedback, runnersession.ParticipantFeedback{
			ID:                 row.ID,
			AssignedSessionID:  row.AssignedSessionID,
			AssignedExerciseID: row.AssignedExerciseID,
			AthleteUserID:      row.AthleteUserID,
			SetNumber:          row.SetNumber,
			CompletionStatus:   row.CompletionStatus,
			UpdatedAt:          row.UpdatedAt,
			EndedAt:            row.EndedAt,
		})
	}
	// Orden determinista del contrato, independiente del orden del DAO.
	sort.SliceStable(feedback, func(i, j int) bool {
		a, b := feedback[i], feedback[j]
		if a.AthleteUserID != b.AthleteUserID {
			return a.AthleteUserID < b.AthleteUserID
		}
		if a.AssignedExerciseID != b.AssignedExerciseID {
			return a.AssignedExerciseID < b.AssignedExerciseID
		}
		if a.SetNumber != b.SetNumber {
			return a.SetNumber < b.SetNumber
		}
		return a.ID < b.ID
	})

	participants := make([]runnersession.ParticipantStatus, 0, len(athleteIDs))
	for _, athleteID := range athleteIDs {
		participants = append(participants, runnersession.ParticipantStatus{
			AthleteUserID: athleteID,
			RunnerSession: sessionByAthlete[athleteID],
		})
	}

	return &runnersession.ParticipantsStatusData{
		SessionInstanceID: sessionInstanceID,
		TeamID:            *teamID,
		GroupID:           day.GroupID,
		Participants:      participants,
		Feedback:          feedback,
	}, nil
}

// runnerSessionResponse arma el shape participante de runner_session. No usa
// RunnerSessionResponse para que competition_id viaje como null explícito.
func runnerSessionResponse(rs *dbs.RunnerSession) *runnersession.ParticipantRunnerSession {
	return &runnersession.ParticipantRunnerSession{
		ID:                rs.ID,
		SessionInstanceID: rs.SessionInstanceID,
		AthleteUserID:     rs.AthleteUserID,
		Status:            rs.Status,
		StartDate:         rs.StartDate,
		EndDate:           rs.EndDate,
		CompetitionID:     rs.CompetitionID,
	}
}
