package services

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/runnersession"
)

const (
	participantsInstanceID = int64(123)
	participantsGroupID    = int64(67)
	participantsTeamID     = int64(45)
	participantsOwnerID    = int64(900)
	participantsTrainerID  = int64(901)
	participantsRunnerID   = int64(902)
	participantsOutsiderID = int64(903)
)

// mockParticipantsTeamMembershipDao implementa TeamMembershipDAOInterface para
// el servicio batch; solo EffectiveTeamRole tiene comportamiento relevante.
type mockParticipantsTeamMembershipDao struct {
	effectiveTeamRoleFn func(ctx *gin.Context, teamID, userID int64) (string, bool, error)
}

func (m *mockParticipantsTeamMembershipDao) TeamExists(ctx *gin.Context, teamID int64) (bool, error) {
	return true, nil
}

func (m *mockParticipantsTeamMembershipDao) IsTeamOwner(ctx *gin.Context, teamID, userID int64) (bool, error) {
	return false, nil
}

func (m *mockParticipantsTeamMembershipDao) ExistsUserInTeamOwnedBy(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) {
	return false, nil
}

func (m *mockParticipantsTeamMembershipDao) GetTeamUserRole(ctx *gin.Context, teamID, userID int64) (string, error) {
	return "", nil
}

func (m *mockParticipantsTeamMembershipDao) EffectiveTeamRole(ctx *gin.Context, teamID, userID int64) (string, bool, error) {
	if m.effectiveTeamRoleFn != nil {
		return m.effectiveTeamRoleFn(ctx, teamID, userID)
	}
	return "", true, nil
}

// participantsStatusReads cuenta las lecturas batch que ejecuta el servicio,
// para demostrar que el costo no crece con el tamaño del roster.
type participantsStatusReads struct {
	assignment    int
	role          int
	roster        int
	runnerSession int
	feedback      int
}

type participantsStatusFixture struct {
	assignment *dbs.GroupAssignment
	teamID     *int64
	roster     []dbs.GroupUser
	sessions   []dbs.RunnerSession
	feedback   []daos.WorkoutFeedbackMinimal
	role       string
	teamExists bool
}

func defaultParticipantsFixture() participantsStatusFixture {
	teamID := participantsTeamID
	return participantsStatusFixture{
		assignment: &dbs.GroupAssignment{ID: 10, GroupID: participantsGroupID},
		teamID:     &teamID,
		role:       "entrenador",
		teamExists: true,
	}
}

func newParticipantsStatusService(f participantsStatusFixture, reads *participantsStatusReads) SessionParticipantsStatusServiceInterface {
	return NewSessionParticipantsStatusService(
		&mockGroupCalendarDao{
			findWithTeamFn: func(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error) {
				reads.assignment++
				return f.assignment, f.teamID, nil
			},
		},
		&mockGroupUserDao{
			findByGroupIDFn: func(ctx *gin.Context, groupID int64) ([]dbs.GroupUser, error) {
				reads.roster++
				return f.roster, nil
			},
		},
		&mockParticipantsTeamMembershipDao{
			effectiveTeamRoleFn: func(ctx *gin.Context, teamID, userID int64) (string, bool, error) {
				reads.role++
				return f.role, f.teamExists, nil
			},
		},
		&mockRunnerSessionDao{
			findBySessionInstanceIDFn: func(ctx *gin.Context, sessionInstanceID int64) ([]dbs.RunnerSession, error) {
				reads.runnerSession++
				return f.sessions, nil
			},
		},
		&mockWorkoutFeedbackDao{
			findMinimalBySessionFn: func(ctx *gin.Context, sessionInstanceID int64) ([]daos.WorkoutFeedbackMinimal, error) {
				reads.feedback++
				return f.feedback, nil
			},
		},
	)
}

func rosterEntry(groupID, userID int64) dbs.GroupUser {
	return dbs.GroupUser{ID: userID, GroupID: groupID, UserID: userID, DateStart: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
}

func TestSessionParticipantsStatusService_OwnerGetsParticipants(t *testing.T) {
	f := defaultParticipantsFixture()
	reads := &participantsStatusReads{}
	f.roster = []dbs.GroupUser{rosterEntry(participantsGroupID, 1001)}
	f.sessions = []dbs.RunnerSession{{
		ID:                9001,
		SessionInstanceID: participantsInstanceID,
		AthleteUserID:     1001,
		Status:            "wip",
		StartDate:         time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC),
	}}
	svc := newParticipantsStatusService(f, reads)

	data, err := svc.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)

	require.NoError(t, err)
	require.NotNil(t, data)
	assert.Equal(t, participantsInstanceID, data.SessionInstanceID)
	assert.Equal(t, participantsTeamID, data.TeamID)
	assert.Equal(t, participantsGroupID, data.GroupID)
	require.Len(t, data.Participants, 1)
	assert.Equal(t, int64(1001), data.Participants[0].AthleteUserID)
	require.NotNil(t, data.Participants[0].RunnerSession)
	assert.Equal(t, "wip", data.Participants[0].RunnerSession.Status)
	assert.Equal(t, int64(9001), data.Participants[0].RunnerSession.ID)
}

func TestSessionParticipantsStatusService_TrainerGetsParticipants(t *testing.T) {
	f := defaultParticipantsFixture()
	f.roster = []dbs.GroupUser{rosterEntry(participantsGroupID, 1001)}
	svc := newParticipantsStatusService(f, &participantsStatusReads{})

	data, err := svc.GetParticipantsStatus(nil, participantsTrainerID, participantsInstanceID)

	require.NoError(t, err)
	require.NotNil(t, data)
	assert.Len(t, data.Participants, 1)
}

func TestSessionParticipantsStatusService_RunnerForbidden(t *testing.T) {
	f := defaultParticipantsFixture()
	f.role = "corredor"
	reads := &participantsStatusReads{}
	svc := newParticipantsStatusService(f, reads)

	data, err := svc.GetParticipantsStatus(nil, participantsRunnerID, participantsInstanceID)

	require.ErrorIs(t, err, ErrParticipantsForbidden)
	assert.Nil(t, data)
	assert.Zero(t, reads.roster, "no se lee el roster sin autorización")
	assert.Zero(t, reads.runnerSession)
	assert.Zero(t, reads.feedback)
}

func TestSessionParticipantsStatusService_OutsiderForbidden(t *testing.T) {
	f := defaultParticipantsFixture()
	f.role = ""
	svc := newParticipantsStatusService(f, &participantsStatusReads{})

	data, err := svc.GetParticipantsStatus(nil, participantsOutsiderID, participantsInstanceID)

	require.ErrorIs(t, err, ErrParticipantsForbidden)
	assert.Nil(t, data)
}

func TestSessionParticipantsStatusService_NoAssignmentNotFound(t *testing.T) {
	f := defaultParticipantsFixture()
	f.assignment = nil
	f.teamID = nil
	svc := newParticipantsStatusService(f, &participantsStatusReads{})

	data, err := svc.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)

	require.ErrorIs(t, err, ErrParticipantsNotFound)
	assert.Nil(t, data)
}

func TestSessionParticipantsStatusService_InactiveTeamNotFound(t *testing.T) {
	f := defaultParticipantsFixture()
	f.teamID = nil
	svc := newParticipantsStatusService(f, &participantsStatusReads{})

	data, err := svc.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)

	require.ErrorIs(t, err, ErrParticipantsNotFound)
	assert.Nil(t, data)
}

func TestSessionParticipantsStatusService_AthleteWithoutRunnerSession(t *testing.T) {
	f := defaultParticipantsFixture()
	f.roster = []dbs.GroupUser{
		rosterEntry(participantsGroupID, 1001),
		rosterEntry(participantsGroupID, 1002),
	}
	f.sessions = []dbs.RunnerSession{{
		ID:                9001,
		SessionInstanceID: participantsInstanceID,
		AthleteUserID:     1001,
		Status:            "finished",
		StartDate:         time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC),
	}}
	svc := newParticipantsStatusService(f, &participantsStatusReads{})

	data, err := svc.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)

	require.NoError(t, err)
	require.Len(t, data.Participants, 2)
	assert.Equal(t, int64(1001), data.Participants[0].AthleteUserID)
	require.NotNil(t, data.Participants[0].RunnerSession)
	assert.Nil(t, data.Participants[1].RunnerSession, "sin fila runner_session el contrato es null")
	assert.Equal(t, int64(1002), data.Participants[1].AthleteUserID)

	raw, marshalErr := json.Marshal(runnersession.ParticipantsStatusResponse{Data: *data})
	require.NoError(t, marshalErr)
	assert.Contains(t, string(raw), `"competition_id":null`, "competition_id viaja null explícito")
	assert.Contains(t, string(raw), `"runner_session":null`, "atleta sin fila viaja null explícito")
}

func TestSessionParticipantsStatusService_EmptyArraysSerializeAsEmpty(t *testing.T) {
	f := defaultParticipantsFixture()
	svc := newParticipantsStatusService(f, &participantsStatusReads{})

	data, err := svc.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)

	require.NoError(t, err)
	require.NotNil(t, data)
	require.NotNil(t, data.Participants)
	require.NotNil(t, data.Feedback)

	raw, marshalErr := json.Marshal(runnersession.ParticipantsStatusResponse{Data: *data})
	require.NoError(t, marshalErr)
	assert.Contains(t, string(raw), `"participants":[]`)
	assert.Contains(t, string(raw), `"feedback":[]`)
}

func TestSessionParticipantsStatusService_DeduplicatesAndOrdersRoster(t *testing.T) {
	f := defaultParticipantsFixture()
	f.roster = []dbs.GroupUser{
		rosterEntry(participantsGroupID, 1003),
		rosterEntry(participantsGroupID, 1001),
		rosterEntry(participantsGroupID, 1003), // duplicado del mismo user
		rosterEntry(participantsGroupID, 1002),
	}
	svc := newParticipantsStatusService(f, &participantsStatusReads{})

	data, err := svc.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)

	require.NoError(t, err)
	require.Len(t, data.Participants, 3, "un elemento por user_id único")
	assert.Equal(t, int64(1001), data.Participants[0].AthleteUserID)
	assert.Equal(t, int64(1002), data.Participants[1].AthleteUserID)
	assert.Equal(t, int64(1003), data.Participants[2].AthleteUserID)
}

func TestSessionParticipantsStatusService_OrdersFeedbackAndFiltersFormerMembers(t *testing.T) {
	f := defaultParticipantsFixture()
	f.roster = []dbs.GroupUser{
		rosterEntry(participantsGroupID, 1001),
		rosterEntry(participantsGroupID, 1002),
	}
	second := "completed"
	updated := time.Date(2026, 11, 30, 18, 5, 0, 0, time.UTC)
	f.feedback = []daos.WorkoutFeedbackMinimal{
		{ID: 12, AssignedSessionID: participantsInstanceID, AssignedExerciseID: 55, AthleteUserID: 1002, SetNumber: 1, CompletionStatus: &second, UpdatedAt: updated},
		{ID: 11, AssignedSessionID: participantsInstanceID, AssignedExerciseID: 55, AthleteUserID: 1001, SetNumber: 2, CompletionStatus: &second, UpdatedAt: updated},
		{ID: 10, AssignedSessionID: participantsInstanceID, AssignedExerciseID: 55, AthleteUserID: 1001, SetNumber: 1, CompletionStatus: &second, UpdatedAt: updated},
		{ID: 99, AssignedSessionID: participantsInstanceID, AssignedExerciseID: 54, AthleteUserID: 9999, SetNumber: 1, CompletionStatus: &second, UpdatedAt: updated},
	}
	svc := newParticipantsStatusService(f, &participantsStatusReads{})

	data, err := svc.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)

	require.NoError(t, err)
	require.Len(t, data.Feedback, 3, "el feedback de ex-miembros queda fuera")
	assert.Equal(t, int64(1001), data.Feedback[0].AthleteUserID)
	assert.Equal(t, 1, data.Feedback[0].SetNumber)
	assert.Equal(t, int64(1001), data.Feedback[1].AthleteUserID)
	assert.Equal(t, 2, data.Feedback[1].SetNumber)
	assert.Equal(t, int64(1002), data.Feedback[2].AthleteUserID)
}

func TestSessionParticipantsStatusService_ConstantReadsBetweenOneAndFiftyAthletes(t *testing.T) {
	build := func(athletes int) (*participantsStatusReads, SessionParticipantsStatusServiceInterface) {
		f := defaultParticipantsFixture()
		f.roster = make([]dbs.GroupUser, 0, athletes)
		for i := 0; i < athletes; i++ {
			f.roster = append(f.roster, rosterEntry(participantsGroupID, int64(1000+i)))
			f.sessions = append(f.sessions, dbs.RunnerSession{
				ID:                int64(9000 + i),
				SessionInstanceID: participantsInstanceID,
				AthleteUserID:     int64(1000 + i),
				Status:            "wip",
				StartDate:         time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC),
			})
		}
		reads := &participantsStatusReads{}
		return reads, newParticipantsStatusService(f, reads)
	}

	smallReads, small := build(1)
	largeReads, large := build(50)

	smallData, err := small.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)
	require.NoError(t, err)
	largeData, err := large.GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)
	require.NoError(t, err)

	require.Len(t, smallData.Participants, 1)
	require.Len(t, largeData.Participants, 50)
	assert.Equal(t, *smallReads, *largeReads, "el número de lecturas no depende del tamaño del roster")
	assert.Equal(t, participantsStatusReads{assignment: 1, role: 1, roster: 1, runnerSession: 1, feedback: 1}, *largeReads)
}

func TestSessionParticipantsStatusService_PropagatesReadErrors(t *testing.T) {
	boom := errors.New("db caída")
	teamID := participantsTeamID
	assignment := &dbs.GroupAssignment{ID: 10, GroupID: participantsGroupID}
	cases := []struct {
		name  string
		build func(reads *participantsStatusReads) SessionParticipantsStatusServiceInterface
	}{
		{"assignment", func(reads *participantsStatusReads) SessionParticipantsStatusServiceInterface {
			return NewSessionParticipantsStatusService(
				&mockGroupCalendarDao{findWithTeamFn: func(*gin.Context, int64) (*dbs.GroupAssignment, *int64, error) {
					return nil, nil, boom
				}},
				&mockGroupUserDao{}, &mockParticipantsTeamMembershipDao{},
				&mockRunnerSessionDao{}, &mockWorkoutFeedbackDao{},
			)
		}},
		{"role", func(reads *participantsStatusReads) SessionParticipantsStatusServiceInterface {
			return NewSessionParticipantsStatusService(
				&mockGroupCalendarDao{findWithTeamFn: func(*gin.Context, int64) (*dbs.GroupAssignment, *int64, error) {
					return assignment, &teamID, nil
				}},
				&mockGroupUserDao{},
				&mockParticipantsTeamMembershipDao{effectiveTeamRoleFn: func(*gin.Context, int64, int64) (string, bool, error) {
					return "", false, boom
				}},
				&mockRunnerSessionDao{}, &mockWorkoutFeedbackDao{},
			)
		}},
		{"roster", func(reads *participantsStatusReads) SessionParticipantsStatusServiceInterface {
			return NewSessionParticipantsStatusService(
				&mockGroupCalendarDao{findWithTeamFn: func(*gin.Context, int64) (*dbs.GroupAssignment, *int64, error) {
					return assignment, &teamID, nil
				}},
				&mockGroupUserDao{findByGroupIDFn: func(*gin.Context, int64) ([]dbs.GroupUser, error) {
					return nil, boom
				}},
				&mockParticipantsTeamMembershipDao{effectiveTeamRoleFn: func(*gin.Context, int64, int64) (string, bool, error) {
					return "entrenador", true, nil
				}},
				&mockRunnerSessionDao{}, &mockWorkoutFeedbackDao{},
			)
		}},
		{"runner_session", func(reads *participantsStatusReads) SessionParticipantsStatusServiceInterface {
			return NewSessionParticipantsStatusService(
				&mockGroupCalendarDao{findWithTeamFn: func(*gin.Context, int64) (*dbs.GroupAssignment, *int64, error) {
					return assignment, &teamID, nil
				}},
				&mockGroupUserDao{},
				&mockParticipantsTeamMembershipDao{effectiveTeamRoleFn: func(*gin.Context, int64, int64) (string, bool, error) {
					return "entrenador", true, nil
				}},
				&mockRunnerSessionDao{findBySessionInstanceIDFn: func(*gin.Context, int64) ([]dbs.RunnerSession, error) {
					return nil, boom
				}},
				&mockWorkoutFeedbackDao{},
			)
		}},
		{"feedback", func(reads *participantsStatusReads) SessionParticipantsStatusServiceInterface {
			return NewSessionParticipantsStatusService(
				&mockGroupCalendarDao{findWithTeamFn: func(*gin.Context, int64) (*dbs.GroupAssignment, *int64, error) {
					return assignment, &teamID, nil
				}},
				&mockGroupUserDao{},
				&mockParticipantsTeamMembershipDao{effectiveTeamRoleFn: func(*gin.Context, int64, int64) (string, bool, error) {
					return "entrenador", true, nil
				}},
				&mockRunnerSessionDao{},
				&mockWorkoutFeedbackDao{findMinimalBySessionFn: func(*gin.Context, int64) ([]daos.WorkoutFeedbackMinimal, error) {
					return nil, boom
				}},
			)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := tc.build(&participantsStatusReads{}).GetParticipantsStatus(nil, participantsOwnerID, participantsInstanceID)
			require.ErrorIs(t, err, boom)
			assert.Nil(t, data)
		})
	}
}
