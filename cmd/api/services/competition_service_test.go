package services

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/competition"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/utils/gametime"
	"simple-arq-golang/cmd/api/utils/routematch"
)

// Tests del service de competencias (E4.1, D9) con DAO mockeado: guards,
// validaciones 400/403, transiciones y shape.

type mockCompetitionDAO struct {
	isOwnerFn              func(teamID, userID int64) (bool, error)
	isMemberFn             func(teamID, userID int64) (bool, error)
	teamOwnerFn            func(teamID int64) (int64, error)
	countMembersFn         func(teamID int64, userIDs []int64) (int64, error)
	groupBelongsToFn       func(groupID, teamID int64) (bool, error)
	createFn               func(comp *dbs.Competition, participantIDs []int64) error
	createWithInstFn       func(comp *dbs.Competition, participantIDs []int64) error
	findByIDFn             func(id int64) (*dbs.Competition, error)
	findByRouteInstFn      func(instanceID int64) (*dbs.Competition, error)
	listParticipantsFn     func(ids []int64) ([]dbs.CompetitionParticipant, error)
	listByTeamFn           func(teamID int64, status *string, groupID *int64) ([]dbs.Competition, error)
	isParticipantFn        func(competitionID, userID int64) (bool, error)
	existsAttemptFn        func(competitionID, userID int64) (bool, error)
	createAttemptSessionFn func(comp *dbs.Competition, athleteUserID int64) (*dbs.RunnerSession, error)
	approveFn              func(competitionID, approvedBy int64) (bool, error)
	rejectFn               func(competitionID int64, reason *string) (bool, error)
	finishFn               func(competitionID int64, finishedAt time.Time, winners []int64, stamps []dbs.GamificationStamp, unseen []dbs.GamificationUnseen) (bool, error)
	deleteFn               func(competitionID int64) (bool, error)
	hasUnseenFn            func(userID, teamID int64) (bool, error)
	aggregateWindowFn      func(participantIDs []int64, startAt, endAt time.Time) ([]dbs.CompetitionMetricAgg, error)
	attemptSessionsFn      func(competitionID int64) ([]dbs.RunnerSession, error)
	attemptPointsFn        func(instanceIDs, athleteIDs []int64) ([]dbs.CompetitionAttemptPoint, error)
	listAttemptsFn         func(competitionID, athleteUserID int64) ([]dbs.RunnerSession, error)
	sumDistanceFn          func(instanceIDs []int64, athleteUserID int64) ([]dbs.CompetitionInstanceDistanceAgg, error)
	countAttemptsFn        func(competitionIDs []int64, athleteUserID int64) (map[int64]int64, error)

	createCalls, deleteCalls, approveCalls, rejectCalls, finishCalls int
	createWithInstCalls, existsAttemptCalls                          int
	countAttemptsCalls                                               int
	createAttemptSessionCalls                                        int
	findByRouteInstCalls                                             int
	lastFinishWinners                                                []int64
	lastFinishUnseenCount, lastFinishStampsCount                     int
}

func (m *mockCompetitionDAO) IsTeamOwner(ctx *gin.Context, teamID, userID int64) (bool, error) {
	if m.isOwnerFn != nil {
		return m.isOwnerFn(teamID, userID)
	}
	return false, nil
}

func (m *mockCompetitionDAO) TeamOwnerID(ctx *gin.Context, teamID int64) (int64, error) {
	if m.teamOwnerFn != nil {
		return m.teamOwnerFn(teamID)
	}
	return 0, nil
}

func (m *mockCompetitionDAO) IsTeamGroupMember(ctx *gin.Context, teamID, userID int64) (bool, error) {
	if m.isMemberFn != nil {
		return m.isMemberFn(teamID, userID)
	}
	return false, nil
}

func (m *mockCompetitionDAO) CountTeamGroupMembers(ctx *gin.Context, teamID int64, userIDs []int64) (int64, error) {
	if m.countMembersFn != nil {
		return m.countMembersFn(teamID, userIDs)
	}
	return 0, nil
}

func (m *mockCompetitionDAO) GroupBelongsToTeam(ctx *gin.Context, groupID, teamID int64) (bool, error) {
	if m.groupBelongsToFn != nil {
		return m.groupBelongsToFn(groupID, teamID)
	}
	return false, nil
}

func (m *mockCompetitionDAO) Create(ctx *gin.Context, comp *dbs.Competition, participantIDs []int64) error {
	m.createCalls++
	if m.createFn != nil {
		return m.createFn(comp, participantIDs)
	}
	return nil
}

// CreateWithInstance: fn propio si lo define el test, si no delega en Create
// (los tests históricos del create route siguen viendo el mismo createFn).
func (m *mockCompetitionDAO) CreateWithInstance(ctx *gin.Context, comp *dbs.Competition, participantIDs []int64) error {
	m.createWithInstCalls++
	if m.createWithInstFn != nil {
		return m.createWithInstFn(comp, participantIDs)
	}
	return m.Create(ctx, comp, participantIDs)
}

func (m *mockCompetitionDAO) ExistsAttemptByCompetitionAndAthlete(ctx *gin.Context, competitionID, userID int64) (bool, error) {
	m.existsAttemptCalls++
	if m.existsAttemptFn != nil {
		return m.existsAttemptFn(competitionID, userID)
	}
	return false, nil
}

func (m *mockCompetitionDAO) CreateAttemptSession(ctx *gin.Context, comp *dbs.Competition, athleteUserID int64) (*dbs.RunnerSession, error) {
	m.createAttemptSessionCalls++
	if m.createAttemptSessionFn != nil {
		return m.createAttemptSessionFn(comp, athleteUserID)
	}
	return nil, nil
}

func (m *mockCompetitionDAO) FindByID(ctx *gin.Context, id int64) (*dbs.Competition, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id)
	}
	return nil, daos.ErrCompetitionNotFound
}

func (m *mockCompetitionDAO) FindByRouteSessionInstance(ctx *gin.Context, sessionInstanceID int64) (*dbs.Competition, error) {
	m.findByRouteInstCalls++
	if m.findByRouteInstFn != nil {
		return m.findByRouteInstFn(sessionInstanceID)
	}
	return nil, daos.ErrCompetitionNotFound
}

func (m *mockCompetitionDAO) ListParticipantsByCompetitionIDs(ctx *gin.Context, ids []int64) ([]dbs.CompetitionParticipant, error) {
	if m.listParticipantsFn != nil {
		return m.listParticipantsFn(ids)
	}
	return nil, nil
}

func (m *mockCompetitionDAO) ListWinnersByCompetitionIDs(ctx *gin.Context, ids []int64) ([]dbs.CompetitionWinner, error) {
	return nil, nil
}

func (m *mockCompetitionDAO) ListByTeam(ctx *gin.Context, teamID int64, status *string, groupID *int64) ([]dbs.Competition, error) {
	if m.listByTeamFn != nil {
		return m.listByTeamFn(teamID, status, groupID)
	}
	return nil, nil
}

func (m *mockCompetitionDAO) IsParticipant(ctx *gin.Context, competitionID, userID int64) (bool, error) {
	if m.isParticipantFn != nil {
		return m.isParticipantFn(competitionID, userID)
	}
	return false, nil
}

func (m *mockCompetitionDAO) Approve(ctx *gin.Context, competitionID, approvedBy int64) (bool, error) {
	m.approveCalls++
	if m.approveFn != nil {
		return m.approveFn(competitionID, approvedBy)
	}
	return true, nil
}

func (m *mockCompetitionDAO) Reject(ctx *gin.Context, competitionID int64, reason *string) (bool, error) {
	m.rejectCalls++
	if m.rejectFn != nil {
		return m.rejectFn(competitionID, reason)
	}
	return true, nil
}

func (m *mockCompetitionDAO) Finish(ctx *gin.Context, competitionID int64, finishedAt time.Time, winners []int64, stamps []dbs.GamificationStamp, unseen []dbs.GamificationUnseen) (bool, error) {
	m.finishCalls++
	m.lastFinishWinners = winners
	m.lastFinishUnseenCount = len(unseen)
	m.lastFinishStampsCount = len(stamps)
	if m.finishFn != nil {
		return m.finishFn(competitionID, finishedAt, winners, stamps, unseen)
	}
	return true, nil
}

func (m *mockCompetitionDAO) Delete(ctx *gin.Context, competitionID int64) (bool, error) {
	m.deleteCalls++
	if m.deleteFn != nil {
		return m.deleteFn(competitionID)
	}
	return true, nil
}

func (m *mockCompetitionDAO) HasUnseenTeam(ctx *gin.Context, userID, teamID int64) (bool, error) {
	if m.hasUnseenFn != nil {
		return m.hasUnseenFn(userID, teamID)
	}
	return false, nil
}

func (m *mockCompetitionDAO) AggregateFeedbackWindow(ctx *gin.Context, teamID int64, participantIDs []int64, startAt, endAt time.Time) ([]dbs.CompetitionMetricAgg, error) {
	if m.aggregateWindowFn != nil {
		return m.aggregateWindowFn(participantIDs, startAt, endAt)
	}
	return nil, nil
}

func (m *mockCompetitionDAO) ListAttemptSessions(ctx *gin.Context, competitionID int64) ([]dbs.RunnerSession, error) {
	if m.attemptSessionsFn != nil {
		return m.attemptSessionsFn(competitionID)
	}
	return nil, nil
}

func (m *mockCompetitionDAO) ListAttemptPoints(ctx *gin.Context, instanceIDs, athleteIDs []int64) ([]dbs.CompetitionAttemptPoint, error) {
	if m.attemptPointsFn != nil {
		return m.attemptPointsFn(instanceIDs, athleteIDs)
	}
	return nil, nil
}

func (m *mockCompetitionDAO) ListAttemptsByCompetitionAndAthlete(ctx *gin.Context, competitionID, athleteUserID int64) ([]dbs.RunnerSession, error) {
	if m.listAttemptsFn != nil {
		return m.listAttemptsFn(competitionID, athleteUserID)
	}
	return nil, nil
}

func (m *mockCompetitionDAO) SumFeedbackDistanceByInstances(ctx *gin.Context, instanceIDs []int64, athleteUserID int64) ([]dbs.CompetitionInstanceDistanceAgg, error) {
	if m.sumDistanceFn != nil {
		return m.sumDistanceFn(instanceIDs, athleteUserID)
	}
	return nil, nil
}

func (m *mockCompetitionDAO) CountAttemptsByCompetitionAndAthlete(ctx *gin.Context, competitionIDs []int64, athleteUserID int64) (map[int64]int64, error) {
	m.countAttemptsCalls++
	if m.countAttemptsFn != nil {
		return m.countAttemptsFn(competitionIDs, athleteUserID)
	}
	// Default: caller no participante en ninguna (null/false en las respuestas).
	return map[int64]int64{}, nil
}

func newCompetitionServiceForTest(dao *mockCompetitionDAO) CompetitionServiceInterface {
	return NewCompetitionService(dao, nil, nil)
}

func validMetricCreateReq() competition.CreateCompetitionRequest {
	metric := "distance"
	end := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	return competition.CreateCompetitionRequest{
		Type:           competition.TypeMetric,
		Metric:         &metric,
		StartAt:        time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		EndAt:          &end,
		ParticipantIDs: []int64{11, 12},
	}
}

func routeCreateReq() competition.CreateCompetitionRequest {
	radius := 50.0
	return competition.CreateCompetitionRequest{
		Type:                   competition.TypeRoute,
		RouteGeoJSON:           strPtr("{\"type\":\"LineString\",\"coordinates\":[[0,0]]}"),
		AcceptanceRadiusMeters: &radius,
		StartAt:                time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		ParticipantIDs:         []int64{11, 12},
	}
}

func fptr(v float64) *float64 { return &v }

func TestCompetitionService_CreateValidaciones(t *testing.T) {
	svc := newCompetitionServiceForTest(&mockCompetitionDAO{
		teamOwnerFn:    func(teamID int64) (int64, error) { return 1, nil },
		countMembersFn: func(teamID int64, userIDs []int64) (int64, error) { return int64(len(userIDs)), nil },
	})

	cases := []struct {
		name string
		req  competition.CreateCompetitionRequest
	}{
		{"type inválido", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			req.Type = "otros"
			return req
		}()},
		{"metric sin metric", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			req.Metric = nil
			return req
		}()},
		{"metric fuera de whitelist", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			m := "jump"
			req.Metric = &m
			return req
		}()},
		{"end_at <= start_at", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			req.EndAt = &req.StartAt
			return req
		}()},
		{"metric sin end_at", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			req.EndAt = nil
			return req
		}()},
		{"metric con campos de route", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			req.RouteGeoJSON = strPtr("{}")
			return req
		}()},
		{"route sin geojson", competition.CreateCompetitionRequest{
			Type:                   competition.TypeRoute,
			StartAt:                time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
			AcceptanceRadiusMeters: fptr(50.0),
			ParticipantIDs:         []int64{11, 12},
		}},
		{"route con radius <= 0", func() competition.CreateCompetitionRequest {
			req := routeCreateReq()
			req.AcceptanceRadiusMeters = fptr(0)
			return req
		}()},
		{"route con metric", func() competition.CreateCompetitionRequest {
			req := routeCreateReq()
			m := "distance"
			req.Metric = &m
			return req
		}()},
		{"1 solo participante", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			req.ParticipantIDs = []int64{11}
			return req
		}()},
		{"participantes con duplicados", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			req.ParticipantIDs = []int64{11, 11}
			return req
		}()},
	}
	for _, tc := range cases {
		_, err := svc.Create(nil, 1, 10, tc.req)
		require.ErrorIs(t, err, ErrCompetitionInvalid, tc.name)
	}
}

func TestCompetitionService_GuardsDeCreate(t *testing.T) {
	// Caller fuera del team: 403 y DAO de escritura sin tocar.
	var calls int
	dao := &mockCompetitionDAO{
		isMemberFn: func(teamID, userID int64) (bool, error) { calls++; return false, nil },
	}
	svc := newCompetitionServiceForTest(dao)
	_, err := svc.Create(nil, 99, 10, validMetricCreateReq())
	require.ErrorIs(t, err, ErrCompetitionForbidden)
	assert.Equal(t, 1, calls)
	assert.Zero(t, dao.createCalls)

	// Owner: status active, role trainer y sin poder incluyéndose.
	var capturedStatus, capturedRole string
	var capturedParticipants []int64
	ownerDao := func(fn func(comp *dbs.Competition, participantIDs []int64) error) *mockCompetitionDAO {
		return &mockCompetitionDAO{
			teamOwnerFn: func(teamID int64) (int64, error) { return 1, nil },
			countMembersFn: func(teamID int64, userIDs []int64) (int64, error) {
				return int64(len(userIDs)), nil
			},
			createFn: fn,
		}
	}
	dao = ownerDao(func(comp *dbs.Competition, participantIDs []int64) error {
		capturedStatus = comp.Status
		capturedRole = comp.CreatedByRole
		capturedParticipants = participantIDs
		return nil
	})
	svc = newCompetitionServiceForTest(dao)

	// El trainer entre los participantes es 400.
	req := validMetricCreateReq()
	req.ParticipantIDs = []int64{1, 12}
	_, err = svc.Create(nil, 1, 10, req)
	require.ErrorIs(t, err, ErrCompetitionInvalid)
	assert.Zero(t, dao.createCalls)

	// Participante ajeno al team es 400.
	dao = ownerDao(func(comp *dbs.Competition, participantIDs []int64) error { return nil })
	dao.countMembersFn = func(teamID int64, userIDs []int64) (int64, error) {
		return 1, nil // solo 1 de 2 es miembro
	}
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Create(nil, 1, 10, validMetricCreateReq())
	require.ErrorIs(t, err, ErrCompetitionInvalid)

	// group_id de otro team es 400.
	dao = ownerDao(func(comp *dbs.Competition, participantIDs []int64) error { return nil })
	dao.groupBelongsToFn = func(groupID, teamID int64) (bool, error) { return false, nil }
	svc = newCompetitionServiceForTest(dao)
	req = validMetricCreateReq()
	req.GroupID = ptrInt64(5)
	_, err = svc.Create(nil, 1, 10, req)
	require.ErrorIs(t, err, ErrCompetitionInvalid)

	// Owner válido.
	dao = ownerDao(func(comp *dbs.Competition, participantIDs []int64) error {
		capturedStatus = comp.Status
		capturedRole = comp.CreatedByRole
		capturedParticipants = participantIDs
		return nil
	})
	svc = newCompetitionServiceForTest(dao)
	resp, err := svc.Create(nil, 1, 10, validMetricCreateReq())
	require.NoError(t, err)
	assert.Equal(t, competition.StatusActive, capturedStatus)
	assert.Equal(t, competition.CreatorRoleTrainer, capturedRole)
	assert.Equal(t, []int64{11, 12}, capturedParticipants)
	assert.Equal(t, competition.StatusActive, resp.Status)

	// Corredor miembro: pending_approval + role runner; el owner del team
	// (con filas group_users simuladas vía countMembersFn) queda excluido
	// de participants SIEMPRE, no solo cuando el caller es el owner (F5).
	runnerDao := &mockCompetitionDAO{
		teamOwnerFn: func(teamID int64) (int64, error) { return 1, nil },
		isMemberFn:  func(teamID, userID int64) (bool, error) { return true, nil },
		countMembersFn: func(teamID int64, userIDs []int64) (int64, error) {
			return int64(len(userIDs)), nil
		},
	}
	svc = newCompetitionServiceForTest(runnerDao)
	resp, err = svc.Create(nil, 77, 10, validMetricCreateReq())
	require.NoError(t, err)
	assert.Equal(t, competition.StatusPendingApproval, resp.Status)
	assert.Equal(t, competition.CreatorRoleRunner, resp.CreatedByRole)

	createCallsAntes := runnerDao.createCalls
	reqIncluyeOwner := validMetricCreateReq()
	reqIncluyeOwner.ParticipantIDs = []int64{1, 12}
	_, err = svc.Create(nil, 77, 10, reqIncluyeOwner)
	require.ErrorIs(t, err, ErrCompetitionInvalid)
	assert.Contains(t, err.Error(), "el entrenador no compite")
	assert.Equal(t, createCallsAntes, runnerDao.createCalls)
}

func ptrInt64(v int64) *int64 { return &v }

func TestCompetitionService_Moderacion(t *testing.T) {
	moderationDao := func(status string) *mockCompetitionDAO {
		var dao *mockCompetitionDAO
		dao = &mockCompetitionDAO{
			findByIDFn: func(id int64) (*dbs.Competition, error) {
				statusNow := status
				if dao.approveCalls > 0 {
					statusNow = competition.StatusActive
				}
				if dao.rejectCalls > 0 {
					statusNow = competition.StatusRejected
				}
				approvedBy := int64(1)
				if dao.approveCalls == 0 {
					approvedBy = 0
				}
				return &dbs.Competition{
					ID: id, TeamID: 10, Status: statusNow,
					CreatedByUserID: 77, CreatedByRole: competition.CreatorRoleRunner,
					ApprovedByUserID: func() *int64 {
						if approvedBy > 0 {
							return &approvedBy
						}
						return nil
					}(),
				}, nil
			},
		}
		return dao
	}

	// Caller fuera del team: 403 y sin tocar la transición.
	dao := moderationDao(competition.StatusPendingApproval)
	dao.isOwnerFn = func(teamID, userID int64) (bool, error) { return false, nil }
	svc := newCompetitionServiceForTest(dao)
	_, err := svc.Approve(nil, 99, 5)
	require.ErrorIs(t, err, ErrCompetitionForbidden)
	assert.Zero(t, dao.approveCalls)
	assert.Zero(t, dao.rejectCalls)

	// Owner sobre pending: approve feliz.
	dao = moderationDao(competition.StatusPendingApproval)
	dao.isOwnerFn = func(teamID, userID int64) (bool, error) { return true, nil }
	svc = newCompetitionServiceForTest(dao)
	resp, err := svc.Approve(nil, 1, 5)
	require.NoError(t, err)
	assert.Equal(t, competition.StatusActive, resp.Status)
	assert.Equal(t, 1, dao.approveCalls)

	// Approve ya no es posible desde active.
	dao = moderationDao(competition.StatusActive)
	dao.isOwnerFn = func(teamID, userID int64) (bool, error) { return true, nil }
	dao.approveFn = func(competitionID, approvedBy int64) (bool, error) { return false, nil }
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Approve(nil, 1, 5)
	require.ErrorIs(t, err, ErrCompetitionConflict)

	// Reject con reason persistida.
	dao = moderationDao(competition.StatusPendingApproval)
	dao.isOwnerFn = func(teamID, userID int64) (bool, error) { return true, nil }
	var capturedReason *string
	dao.rejectFn = func(competitionID int64, reason *string) (bool, error) {
		capturedReason = reason
		return true, nil
	}
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Reject(nil, 1, 5, strPtr("demasiado ambicioso"))
	require.NoError(t, err)
	require.NotNil(t, capturedReason)
	assert.Equal(t, "demasiado ambicioso", *capturedReason)

	// Reject sin reason: nil llega al DAO intacto.
	dao = moderationDao(competition.StatusPendingApproval)
	dao.isOwnerFn = func(teamID, userID int64) (bool, error) { return true, nil }
	dao.rejectFn = func(competitionID int64, reason *string) (bool, error) {
		capturedReason = reason
		return true, nil
	}
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Reject(nil, 1, 5, nil)
	require.NoError(t, err)
	assert.Nil(t, capturedReason)
}

func TestCompetitionService_Cancel(t *testing.T) {
	cancelDao := func(status string, creatorRole string) *mockCompetitionDAO {
		return &mockCompetitionDAO{
			findByIDFn: func(id int64) (*dbs.Competition, error) {
				return &dbs.Competition{
					ID: id, TeamID: 10, Status: status,
					CreatedByUserID: 77, CreatedByRole: creatorRole,
				}, nil
			},
		}
	}

	// Creador corredor sobre pending: borra.
	dao := cancelDao(competition.StatusPendingApproval, competition.CreatorRoleRunner)
	svc := newCompetitionServiceForTest(dao)
	_, err := svc.Cancel(nil, 77, 5)
	require.NoError(t, err)
	assert.Equal(t, 1, dao.deleteCalls)

	// El owner NO puede cancelar la propuesta del corredor (spec).
	dao = cancelDao(competition.StatusPendingApproval, competition.CreatorRoleRunner)
	dao.isOwnerFn = func(teamID, userID int64) (bool, error) { return true, nil }
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Cancel(nil, 1, 5)
	require.ErrorIs(t, err, ErrCompetitionForbidden)
	assert.Zero(t, dao.deleteCalls)

	// El corredor creador no puede cancelar algo que ya no está en pending.
	dao = cancelDao(competition.StatusActive, competition.CreatorRoleRunner)
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Cancel(nil, 77, 5)
	require.ErrorIs(t, err, ErrCompetitionConflict)
	assert.Zero(t, dao.deleteCalls)

	// El trainer creador tampoco: la cancelación es del corredor.
	dao = cancelDao(competition.StatusPendingApproval, competition.CreatorRoleTrainer)
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Cancel(nil, 77, 5)
	require.ErrorIs(t, err, ErrCompetitionForbidden)

	// Carrera cancel-vs-approve (F1): entre el FindByID y el Delete el owner
	// aprobó — el guard de status del DAO ve 0 filas y el service lo mapea al
	// mismo 400 que Approve usa para transiciones inválidas.
	dao = cancelDao(competition.StatusPendingApproval, competition.CreatorRoleRunner)
	dao.deleteFn = func(competitionID int64) (bool, error) { return false, nil }
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Cancel(nil, 77, 5)
	require.ErrorIs(t, err, ErrCompetitionConflict)
	assert.Equal(t, 1, dao.deleteCalls)

	// Competencia ajena.
	dao = cancelDao(competition.StatusPendingApproval, competition.CreatorRoleRunner)
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.Cancel(nil, 42, 5)
	require.ErrorIs(t, err, ErrCompetitionForbidden)
}

func TestCompetitionService_Listado(t *testing.T) {
	calls := 0
	dao := &mockCompetitionDAO{
		isMemberFn: func(teamID, userID int64) (bool, error) { calls++; return false, nil },
	}
	svc := newCompetitionServiceForTest(dao)
	_, err := svc.ListByTeam(nil, 99, 10, "", nil)
	require.ErrorIs(t, err, ErrCompetitionForbidden)
	assert.Equal(t, 1, calls, "un solo guard al fallar")

	// Status fuera de whitelist → 400 sin tocar el DAO de listado.
	dao = &mockCompetitionDAO{}
	svc = newCompetitionServiceForTest(dao)
	_, err = svc.ListByTeam(nil, 99, 10, "invalido", nil)
	require.ErrorIs(t, err, ErrCompetitionInvalid)

	// Feliz con filtros y unseen embebido.
	var capturedStatus *string
	dao = &mockCompetitionDAO{
		isMemberFn:  func(teamID, userID int64) (bool, error) { return true, nil },
		hasUnseenFn: func(userID, teamID int64) (bool, error) { return true, nil },
		listByTeamFn: func(teamID int64, status *string, groupID *int64) ([]dbs.Competition, error) {
			capturedStatus = status
			metric := "distance"
			return []dbs.Competition{{
				ID: 5, TeamID: 10, Type: competition.TypeMetric, Metric: &metric,
				Status:  competition.StatusActive,
				StartAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
			}}, nil
		},
	}
	svc = newCompetitionServiceForTest(dao)
	resp, err := svc.ListByTeam(nil, 3, 10, competition.StatusActive, nil)
	require.NoError(t, err)
	require.NotNil(t, capturedStatus)
	assert.Equal(t, competition.StatusActive, *capturedStatus)
	require.Len(t, resp.Data, 1)
	assert.Equal(t, "distance", *resp.Data[0].Metric)
	assert.Equal(t, []int64{}, resp.Data[0].Participants, "batch vacío de participants = slice vacío")
	assert.Equal(t, []int64{}, resp.Data[0].WinnerUserIDs)
	assert.True(t, resp.HasUnseen)
	assert.Empty(t, resp.Data[0].Progress, "sin progress en el listado")
}

func TestCompetitionService_GetDetalleProgreso(t *testing.T) {
	// Reloj fijo para la ventana [start_at, end_at o now].
	origNow := gametime.Now
	t.Cleanup(func() { gametime.Now = origNow })
	gametime.Now = func() time.Time { return time.Date(2026, 10, 8, 12, 0, 0, 0, gametime.Location) }

	comp := &dbs.Competition{
		ID: 5, TeamID: 10, Type: competition.TypeMetric,
		Metric:  strPtr("distance"),
		StartAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		Status:  competition.StatusActive,
	}
	dao := &mockCompetitionDAO{
		findByIDFn: func(id int64) (*dbs.Competition, error) { return comp, nil },
		isOwnerFn:  func(teamID, userID int64) (bool, error) { return userID == 2, nil },
		isMemberFn: func(teamID, userID int64) (bool, error) { return userID == 3, nil },
		listParticipantsFn: func(ids []int64) ([]dbs.CompetitionParticipant, error) {
			return []dbs.CompetitionParticipant{
				{CompetitionID: 5, UserID: 11},
				{CompetitionID: 5, UserID: 12},
			}, nil
		},
		aggregateWindowFn: func(participantIDs []int64, startAt, endAt time.Time) ([]dbs.CompetitionMetricAgg, error) {
			return []dbs.CompetitionMetricAgg{
				{UserID: 12, SumDistance: fptr(7000)},
				{UserID: 11, SumDistance: fptr(3000)},
			}, nil
		},
	}
	svc := newCompetitionServiceForTest(dao)

	// Caller fuera del team: 403.
	_, err := svc.Get(nil, 99, 5)
	require.ErrorIs(t, err, ErrCompetitionForbidden)

	// Miembro del team: 200 con progreso por participante.
	resp, err := svc.Get(nil, 3, 5)
	require.NoError(t, err)
	require.Equal(t, competition.StatusActive, resp.Data.Status)
	require.Len(t, resp.Data.Progress, 2)
	item0, ok0 := resp.Data.Progress[0].(competition.CompetitionMetricProgressItem)
	require.True(t, ok0)
	item1, ok1 := resp.Data.Progress[1].(competition.CompetitionMetricProgressItem)
	require.True(t, ok1)
	assert.Equal(t, int64(11), item0.UserID)
	require.NotNil(t, item0.Value)
	assert.InDelta(t, 3000.0, *item0.Value, 0.0001)
	assert.InDelta(t, 7000.0, *item1.Value, 0.0001)

	// type=route shape nuevo (Gap 36 D5): sin intentos registrados, cada
	// participante aparece con los tres valores null (y no se pide agregación
	// de métrica).
	comp.Type = competition.TypeRoute
	comp.Metric = nil
	dao.aggregateWindowFn = func(participantIDs []int64, startAt, endAt time.Time) ([]dbs.CompetitionMetricAgg, error) {
		t.Fatal("la ruta no debe pedir agregación de métrica")
		return nil, nil
	}
	resp, err = svc.Get(nil, 3, 5)
	require.NoError(t, err)
	require.Len(t, resp.Data.Progress, 2)
	for _, p := range resp.Data.Progress {
		item, ok := p.(competition.CompetitionRouteProgressItem)
		require.True(t, ok)
		assert.Nil(t, item.ComplianceRatio)
		assert.Nil(t, item.DurationMs)
		assert.Nil(t, item.SessionInstanceID)
	}
}

func TestCompetitionService_Close(t *testing.T) {
	origNow := gametime.Now
	t.Cleanup(func() { gametime.Now = origNow })
	gametime.Now = func() time.Time { return time.Date(2026, 10, 20, 12, 0, 0, 0, gametime.Location) }

	closeDao := func(status string, endAt *time.Time, createdBy int64, role string) *mockCompetitionDAO {
		finishedAt := time.Date(2026, 10, 20, 12, 0, 0, 0, gametime.Location)
		var closed bool
		return &mockCompetitionDAO{
			findByIDFn: func(id int64) (*dbs.Competition, error) {
				statusNow := status
				if closed {
					statusNow = competition.StatusFinished
				}
				return &dbs.Competition{
					ID: id, TeamID: 10, Type: competition.TypeMetric, Status: statusNow,
					StartAt:         time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
					EndAt:           endAt,
					CreatedByUserID: createdBy, CreatedByRole: role,
					FinishedAt: func() *time.Time {
						if closed {
							return &finishedAt
						}
						return nil
					}(),
				}, nil
			},
			isMemberFn: func(teamID, userID int64) (bool, error) { return userID == createdBy, nil },
			finishFn: func(competitionID int64, at time.Time, _ []int64, _ []dbs.GamificationStamp, _ []dbs.GamificationUnseen) (bool, error) {
				closed = true
				return true, nil
			},
		}
	}
	endPassed := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	endFuture := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)

	// Caller que no es creador ni owner: 403.
	dao := closeDao(competition.StatusActive, &endPassed, 77, competition.CreatorRoleRunner)
	svc := newCompetitionServiceForTest(dao)
	_, _, err := svc.Close(nil, 99, 5)
	require.ErrorIs(t, err, ErrCompetitionForbidden)
	assert.Zero(t, dao.finishCalls)

	// Corredor creador cierra (ventana terminada): 200.
	resp, _, err := svc.Close(nil, 77, 5)
	require.NoError(t, err)
	assert.Equal(t, competition.StatusFinished, resp.Status)
	assert.Equal(t, 1, dao.finishCalls)

	// Cierre antes de end_at: 400 y sin persistir cierre.
	dao = closeDao(competition.StatusActive, &endFuture, 77, competition.CreatorRoleRunner)
	svc = newCompetitionServiceForTest(dao)
	_, _, err = svc.Close(nil, 77, 5)
	require.ErrorContains(t, err, "competencia no puede cerrarse todavía")
	assert.Zero(t, dao.finishCalls)

	// Owner cierra la del corredor.
	dao = closeDao(competition.StatusActive, &endPassed, 77, competition.CreatorRoleRunner)
	dao.isOwnerFn = func(teamID, userID int64) (bool, error) { return true, nil }
	svc = newCompetitionServiceForTest(dao)
	_, _, err = svc.Close(nil, 1, 5)
	require.NoError(t, err)
	assert.Equal(t, 1, dao.finishCalls)

	// Cerrar algo no activo: 400.
	dao = closeDao(competition.StatusPendingApproval, nil, 77, competition.CreatorRoleRunner)
	svc = newCompetitionServiceForTest(dao)
	_, _, err = svc.Close(nil, 77, 5)
	require.ErrorIs(t, err, ErrCompetitionConflict)
	assert.Zero(t, dao.finishCalls)
}

func TestCompetitionsMetricValueFromAgg(t *testing.T) {
	assert.Nil(t, metricValueFromAgg(dbs.CompetitionMetricAgg{}, nil))
	assert.Nil(t, metricValueFromAgg(dbs.CompetitionMetricAgg{}, strPtr("distance")))
	assert.InDelta(t, 5000.0, *metricValueFromAgg(
		dbs.CompetitionMetricAgg{SumDistance: fptr(5000)}, strPtr("distance")), 0.0001)
	assert.InDelta(t, 900000.0, *metricValueFromAgg(
		dbs.CompetitionMetricAgg{SumDurationMs: ptrInt64Ms(900000)}, strPtr("duration")), 0.0001)
	assert.Nil(t, metricValueFromAgg(dbs.CompetitionMetricAgg{}, strPtr("duration")))
	// pace acumulado = razón.
	assert.InDelta(t, 300.0, *metricValueFromAgg(
		dbs.CompetitionMetricAgg{SumDurationMs: ptrInt64Ms(1500000), SumDistance: fptr(5000)},
		strPtr("pace")), 0.0001)
	assert.InDelta(t, 18.0, *metricValueFromAgg(
		dbs.CompetitionMetricAgg{MaxPeak: fptr(18)}, strPtr("peak_speed")), 0.0001)
	assert.Nil(t, metricValueFromAgg(
		dbs.CompetitionMetricAgg{SumDurationMs: ptrInt64Ms(100), SumDistance: fptr(0)},
		strPtr("pace")), "pace con distance 0 = null")
}

func ptrInt64Ms(v int64) *int64 { return &v }

func TestCompetitionService_ModeracionTrainerCreador(t *testing.T) {
	var dao *mockCompetitionDAO
	dao = &mockCompetitionDAO{
		findByIDFn: func(id int64) (*dbs.Competition, error) {
			statusNow := competition.StatusPendingApproval
			if dao.approveCalls > 0 {
				statusNow = competition.StatusActive
			}
			return &dbs.Competition{
				ID: id, TeamID: 10, Status: statusNow,
				CreatedByUserID: 77, CreatedByRole: competition.CreatorRoleTrainer,
			}, nil
		},
	}
	svc := newCompetitionServiceForTest(dao)
	// El guard de moderación admite al trainer creador; la respuesta se arma
	// desde el bundle ya cargado (Task 6: sin re-Get que 403 post-mutación).
	resp, err := svc.Approve(nil, 77, 5)
	require.NoError(t, err)
	assert.Equal(t, 1, dao.approveCalls)
	assert.Equal(t, competition.StatusActive, resp.Status)
}

func TestCompetitionService_ModeracionPushAlCreador(t *testing.T) {
	var dao *mockCompetitionDAO
	dao = &mockCompetitionDAO{
		findByIDFn: func(id int64) (*dbs.Competition, error) {
			statusNow := competition.StatusPendingApproval
			if dao.approveCalls > 0 {
				statusNow = competition.StatusActive
			}
			return &dbs.Competition{
				ID: id, TeamID: 10, Status: statusNow,
				CreatedByUserID: 77, CreatedByRole: competition.CreatorRoleRunner,
				ApprovedByUserID: func() *int64 {
					if dao.approveCalls > 0 {
						i := int64(1)
						return &i
					}
					return nil
				}(),
			}, nil
		},
		isOwnerFn: func(teamID, userID int64) (bool, error) { return userID == 1, nil },
	}
	pushDAO := mockPushTokenDao{mockFindByUserID: func(ctx *gin.Context, userID int64) ([]dbs.PushToken, error) {
		return []dbs.PushToken{{Token: "ExponentPushToken[test]"}}, nil
	}}
	client := &mockExpoPushClient{}
	svc := NewCompetitionService(dao, &pushDAO, client)

	resp, err := svc.Approve(nil, 1, 5)
	require.NoError(t, err)
	assert.Equal(t, competition.StatusActive, resp.Status)
	assert.Equal(t, 1, client.sendCallCount)
	assert.Equal(t, "/teams/10?tab=competencias&focus=5", client.lastData["route"])
}

// TestCompetitionService_CreateValidacionesRuta cubre el endurecido del create
// type=route (spec 4b, D4/D5): parse GeoJSON, límite de vértices, longitud
// Haversine y rango del radius — y el happy path en el límite exacto.
func TestCompetitionService_CreateValidacionesRuta(t *testing.T) {
	svc := newCompetitionServiceForTest(&mockCompetitionDAO{
		teamOwnerFn:    func(teamID int64) (int64, error) { return 1, nil },
		countMembersFn: func(teamID int64, userIDs []int64) (int64, error) { return int64(len(userIDs)), nil },
	})

	polylineGeoJSON := func(points []routematch.Point) string {
		coords := make([][]float64, len(points))
		for i, p := range points {
			coords[i] = []float64{p.Lng, p.Lat}
		}
		b, err := json.Marshal(map[string]any{"type": "LineString", "coordinates": coords})
		require.NoError(t, err)
		return string(b)
	}

	// Vértices al nivel (lat 0, pasos de lat constante): la Haversine del
	// service por segmento es earthRadiusMeters * dLat, sin influencia de cos.
	repeatVertex := func(n int) []routematch.Point {
		out := make([]routematch.Point, n)
		for i := range out {
			out[i] = routematch.Point{Lat: float64(i), Lng: 0}
		}
		return out
	}
	happyVertices := func(n int) []routematch.Point {
		// ~99,995 km en n-1 segmentos: pasa el gate de 100 km.
		stepDeg := (99990.0 / float64(n-1)) * (math.Pi / 180) / routematch.EarthRadiusMeters
		out := make([]routematch.Point, n)
		for i := range out {
			out[i] = routematch.Point{Lat: float64(i) * stepDeg, Lng: 0}
		}
		return out
	}

	routeReqWith := func(geo string, radius *float64) competition.CreateCompetitionRequest {
		req := routeCreateReq()
		req.RouteGeoJSON = &geo
		req.AcceptanceRadiusMeters = radius
		return req
	}

	cases := []struct {
		name    string
		req     competition.CreateCompetitionRequest
		wantMsg string
	}{
		{"geojson inválido", routeReqWith("{}", fptr(50)), "la ruta GeoJSON no es válida"},
		{"geojson no Parseable", routeReqWith("no-json", fptr(50)), "la ruta GeoJSON no es válida"},
		{"501 vértices", routeReqWith(polylineGeoJSON(repeatVertex(501)), fptr(50)), "la ruta admite hasta 500 puntos"},
		{"más de 100 km", routeReqWith(polylineGeoJSON([]routematch.Point{{Lat: 0, Lng: 0}, {Lat: 0.95, Lng: 0}}), fptr(50)), "la ruta no puede superar los 100 km"},
		{"radius bajo", routeReqWith(polylineGeoJSON(happyVertices(2)), fptr(3)), "el radio de aceptación debe estar entre 5 y 500 metros"},
		{"radius alto", routeReqWith(polylineGeoJSON(happyVertices(2)), fptr(600)), "el radio de aceptación debe estar entre 5 y 500 metros"},
		{"radius faltante", routeReqWith(polylineGeoJSON(happyVertices(2)), nil), "el radio de aceptación debe estar entre 5 y 500 metros"},
	}
	for _, tc := range cases {
		_, err := svc.Create(nil, 1, 10, tc.req)
		require.ErrorIs(t, err, ErrCompetitionInvalid, tc.name)
		assert.Contains(t, err.Error(), tc.wantMsg, tc.name)
	}

	// Happy path en el límite: 500 vértices y ~100 km exactos pasan.
	req := routeReqWith(polylineGeoJSON(happyVertices(500)), fptr(500))
	dao := &mockCompetitionDAO{
		teamOwnerFn:    func(teamID int64) (int64, error) { return 1, nil },
		countMembersFn: func(teamID int64, userIDs []int64) (int64, error) { return int64(len(userIDs)), nil },
	}
	svcLimit := newCompetitionServiceForTest(dao)
	_, err := svcLimit.Create(nil, 1, 10, req)
	require.NoError(t, err)
	assert.Equal(t, 1, dao.createCalls)

	// 5 m = floor del rango de radius y vértice único degenerado: pasan.
	_, err = svc.Create(nil, 1, 10, routeReqWith("{\"type\":\"LineString\",\"coordinates\":[[0,0]]}", fptr(5)))
	require.NoError(t, err)
}

// max_attempts en el create (competencias-ruta-intentos-multiples D1): solo
// route, opcional, >= 1 sin tope; inmutable post-create porque no existe vía
// de edición de competencia (el cancel borra, el resto no toca estos datos).
func TestCompetitionService_CreateMaxAttempts(t *testing.T) {
	trx := &mockCompetitionDAO{
		teamOwnerFn:    func(teamID int64) (int64, error) { return 1, nil },
		countMembersFn: func(teamID int64, userIDs []int64) (int64, error) { return int64(len(userIDs)), nil },
	}
	svc := newCompetitionServiceForTest(trx)

	withMax := func(v int64) competition.CreateCompetitionRequest {
		req := routeCreateReq()
		req.MaxAttempts = &v
		return req
	}

	// Happy path: sin max_attempts (null = sin límite), con 1 y con 3; el
	// service lo copia al struct que el DAO inserta.
	var lastComp *dbs.Competition
	capture := func(comp *dbs.Competition, participantIDs []int64) error {
		lastComp = comp
		return nil
	}
	trx.createWithInstFn = capture
	trx.createFn = capture
	_, err := svc.Create(nil, 1, 10, routeCreateReq())
	require.NoError(t, err)
	require.NotNil(t, lastComp)
	assert.Nil(t, lastComp.MaxAttempts)

	for _, v := range []int64{1, 3} {
		_, err = svc.Create(nil, 1, 10, withMax(v))
		require.NoError(t, err)
		require.NotNil(t, lastComp.MaxAttempts)
		assert.Equal(t, v, *lastComp.MaxAttempts)
	}

	cases := []struct {
		name    string
		req     competition.CreateCompetitionRequest
		wantMsg string
	}{
		{"route con 0", withMax(0), "max_attempts debe ser un entero mayor o igual a 1"},
		{"route con negativo", withMax(-2), "max_attempts debe ser un entero mayor o igual a 1"},
		{"metric con max_attempts", func() competition.CreateCompetitionRequest {
			req := validMetricCreateReq()
			v := int64(2)
			req.MaxAttempts = &v
			return req
		}(), "type=metric no admite max_attempts"},
	}
	for _, tc := range cases {
		_, err := svc.Create(nil, 1, 10, tc.req)
		require.ErrorIs(t, err, ErrCompetitionInvalid, tc.name)
		assert.Contains(t, err.Error(), tc.wantMsg, tc.name)
	}

	// Regresión: metric sin max_attempts sigue pasando y no lo setea.
	lastComp = nil
	_, err = svc.Create(nil, 1, 10, validMetricCreateReq())
	require.NoError(t, err)
	require.NotNil(t, lastComp)
	assert.Nil(t, lastComp.MaxAttempts)

	// La respuesta expone max_attempts de la fila persistida (sin re-carga).
	resp := toCompetitionResponse(lastComp, []int64{11}, nil)
	assert.Nil(t, resp.MaxAttempts)
}

func TestCompetitionResponse_MaxAttempts(t *testing.T) {
	// max_attempts expone lo persistido (que solo route puede tener).
	lim := int64(3)
	resp := toCompetitionResponse(&dbs.Competition{ID: 1, TeamID: 10, Type: competition.TypeRoute, MaxAttempts: &lim}, []int64{11}, nil)
	require.NotNil(t, resp.MaxAttempts)
	assert.Equal(t, lim, *resp.MaxAttempts)
}

// Shape de los 3 campos de intentos (Gap 36 D7) en las respuestas de las
// mutaciones: caller participante con 1 intento → attempts_used 1 y
// can_attempt según status (true solo en active); max_attempts expuesto.
func TestCompetitionService_MutacionesExponenCamposDeIntentos(t *testing.T) {
	fieldsDao := func(status string) *mockCompetitionDAO {
		maxAttempts := int64(2)
		inst := int64(900)
		return &mockCompetitionDAO{
			findByIDFn: func(id int64) (*dbs.Competition, error) {
				return &dbs.Competition{
					ID: id, TeamID: 10, Type: competition.TypeRoute, Status: status,
					StartAt:                time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
					RouteSessionInstanceID: &inst, MaxAttempts: &maxAttempts,
					CreatedByUserID: 77, CreatedByRole: competition.CreatorRoleTrainer,
				}, nil
			},
			isOwnerFn: func(teamID, userID int64) (bool, error) { return userID == 1, nil },
			listParticipantsFn: func(ids []int64) ([]dbs.CompetitionParticipant, error) {
				return []dbs.CompetitionParticipant{
					{CompetitionID: ids[0], UserID: 77}, {CompetitionID: ids[0], UserID: 12},
				}, nil
			},
			countAttemptsFn: func(competitionIDs []int64, athleteUserID int64) (map[int64]int64, error) {
				return map[int64]int64{competitionIDs[0]: 1}, nil
			},
		}
	}
	caller := int64(77) // trainer creador y participante: pasa los guards de moderación y cierre

	resp, err := newCompetitionServiceForTest(fieldsDao(competition.StatusPendingApproval)).Approve(nil, caller, 5)
	require.NoError(t, err)
	assert.Equal(t, competition.StatusActive, resp.Status)
	require.NotNil(t, resp.MaxAttempts)
	assert.Equal(t, int64(2), *resp.MaxAttempts)
	require.NotNil(t, resp.AttemptsUsed)
	assert.Equal(t, int64(1), *resp.AttemptsUsed)
	assert.True(t, resp.CanAttempt)

	resp, err = newCompetitionServiceForTest(fieldsDao(competition.StatusPendingApproval)).Reject(nil, caller, 5, strPtr("fuera de fecha"))
	require.NoError(t, err)
	assert.Equal(t, competition.StatusRejected, resp.Status)
	require.NotNil(t, resp.AttemptsUsed)
	assert.Equal(t, int64(1), *resp.AttemptsUsed)
	assert.False(t, resp.CanAttempt)

	resp, instances, err := newCompetitionServiceForTest(func() *mockCompetitionDAO {
		dao := fieldsDao(competition.StatusActive)
		dao.attemptSessionsFn = func(competitionID int64) ([]dbs.RunnerSession, error) { return nil, nil }
		return dao
	}()).Close(nil, caller, 5)
	require.NoError(t, err)
	assert.Equal(t, competition.StatusFinished, resp.Status)
	require.NotNil(t, resp.MaxAttempts)
	assert.Equal(t, int64(2), *resp.MaxAttempts)
	require.NotNil(t, resp.AttemptsUsed)
	assert.Equal(t, int64(1), *resp.AttemptsUsed)
	assert.False(t, resp.CanAttempt, "finished: sin cupo aunque no llegue al límite")
	assert.Empty(t, instances)
}

func TestCompetitionResponse_ExposesSessionInstanceID(t *testing.T) {
	// Gap 35: el detalle de intento viejo necesita el id de la instancia
	// sintética — route lo expone, metric queda null.
	instID := int64(42)
	compRoute := &dbs.Competition{
		ID: 1, TeamID: 10, Type: competition.TypeRoute, Status: competition.StatusActive,
		RouteSessionInstanceID: &instID,
	}
	resp := toCompetitionResponse(compRoute, []int64{11}, nil)
	require.NotNil(t, resp.SessionInstanceID)
	assert.Equal(t, instID, *resp.SessionInstanceID)

	compMetric := &dbs.Competition{ID: 2, TeamID: 10, Type: competition.TypeMetric, Status: competition.StatusActive}
	assert.Nil(t, toCompetitionResponse(compMetric, []int64{11}, nil).SessionInstanceID)
}

func (m *mockCompetitionDAO) ListByParticipant(ctx *gin.Context, userID int64, status *string) ([]daos.CompetitionWithTeam, error) {
	return nil, nil
}
