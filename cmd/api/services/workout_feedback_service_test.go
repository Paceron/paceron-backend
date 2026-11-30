package services

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/workoutfeedback"
)

type mockWorkoutFeedbackDao struct {
	createFn               func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error
	getByIDFn              func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error)
	updateFn               func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error)
	softDeleteFn           func(ctx *gin.Context, id int64) error
	searchFn               func(ctx *gin.Context, filters daos.WorkoutFeedbackSearchFilters) ([]dbs.WorkoutFeedback, error)
	teamExistsFn           func(ctx *gin.Context, teamID int64) (bool, error)
	isTeamOwnerFn          func(ctx *gin.Context, teamID, userID int64) (bool, error)
	userInTeamOwnedByFn    func(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error)
	bulkCreatePointsFn     func(ctx *gin.Context, feedbackID int64, points []dbs.WorkoutFeedbackPoint) (int64, error)
	getPointsByFeedbackFn  func(ctx *gin.Context, feedbackID int64) ([]dbs.WorkoutFeedbackPoint, error)
	getBySessionFn         func(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error)
	findMinimalBySessionFn func(ctx *gin.Context, sessionInstanceID int64) ([]daos.WorkoutFeedbackMinimal, error)
	historySearchFn        func(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters, sortCol, order string, limit, offset int) ([]dbs.WorkoutFeedbackHistoryRow, error)
	historyCountFn         func(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters) (int64, error)
	historyAthletesFn      func(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters) ([]dbs.IDName, error)
	historyExercisesFn     func(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters) ([]dbs.IDName, error)
	historyPoolsFn         func(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters) ([]dbs.IDName, []dbs.IDName, error)
	teamsByIDsFn           func(ctx *gin.Context, teamIDs []int64) ([]dbs.Team, error)
	groupsByIDsFn          func(ctx *gin.Context, groupIDs []int64) ([]dbs.Group, error)
}

func (m *mockWorkoutFeedbackDao) Create(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
	if m.createFn != nil {
		return m.createFn(ctx, feedback)
	}
	return nil
}

func (m *mockWorkoutFeedbackDao) GetByID(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) Update(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, updates)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) SoftDelete(ctx *gin.Context, id int64) error {
	if m.softDeleteFn != nil {
		return m.softDeleteFn(ctx, id)
	}
	return nil
}

func (m *mockWorkoutFeedbackDao) Search(ctx *gin.Context, filters daos.WorkoutFeedbackSearchFilters) ([]dbs.WorkoutFeedback, error) {
	if m.searchFn != nil {
		return m.searchFn(ctx, filters)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) TeamExists(ctx *gin.Context, teamID int64) (bool, error) {
	if m.teamExistsFn != nil {
		return m.teamExistsFn(ctx, teamID)
	}
	return false, nil
}

func (m *mockWorkoutFeedbackDao) IsTeamOwner(ctx *gin.Context, teamID, userID int64) (bool, error) {
	if m.isTeamOwnerFn != nil {
		return m.isTeamOwnerFn(ctx, teamID, userID)
	}
	return false, nil
}

func (m *mockWorkoutFeedbackDao) ExistsUserInTeamOwnedBy(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) {
	if m.userInTeamOwnedByFn != nil {
		return m.userInTeamOwnedByFn(ctx, targetUserID, ownerUserID)
	}
	return false, nil
}

func (m *mockWorkoutFeedbackDao) BulkCreatePoints(ctx *gin.Context, feedbackID int64, points []dbs.WorkoutFeedbackPoint) (int64, error) {
	if m.bulkCreatePointsFn != nil {
		return m.bulkCreatePointsFn(ctx, feedbackID, points)
	}
	return 0, nil
}

func (m *mockWorkoutFeedbackDao) BulkCreatePointsRecompute(ctx *gin.Context, feedbackID int64, points []dbs.WorkoutFeedbackPoint) (int64, error) {
	if m.bulkCreatePointsFn != nil {
		return m.bulkCreatePointsFn(ctx, feedbackID, points)
	}
	return 0, nil
}

func (m *mockWorkoutFeedbackDao) GetPointsByFeedback(ctx *gin.Context, feedbackID int64) ([]dbs.WorkoutFeedbackPoint, error) {
	if m.getPointsByFeedbackFn != nil {
		return m.getPointsByFeedbackFn(ctx, feedbackID)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) GetBySession(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error) {
	if m.getBySessionFn != nil {
		return m.getBySessionFn(ctx, sessionInstanceID, athleteUserID)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) FindMinimalBySession(ctx *gin.Context, sessionInstanceID int64) ([]daos.WorkoutFeedbackMinimal, error) {
	if m.findMinimalBySessionFn != nil {
		return m.findMinimalBySessionFn(ctx, sessionInstanceID)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) HistorySearch(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters, sortCol, order string, limit, offset int) ([]dbs.WorkoutFeedbackHistoryRow, error) {
	if m.historySearchFn != nil {
		return m.historySearchFn(ctx, filters, sortCol, order, limit, offset)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) HistoryCount(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters) (int64, error) {
	if m.historyCountFn != nil {
		return m.historyCountFn(ctx, filters)
	}
	return 0, nil
}

func (m *mockWorkoutFeedbackDao) HistoryAvailableAthletes(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters) ([]dbs.IDName, error) {
	if m.historyAthletesFn != nil {
		return m.historyAthletesFn(ctx, filters)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) HistoryAvailableExercises(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters) ([]dbs.IDName, error) {
	if m.historyExercisesFn != nil {
		return m.historyExercisesFn(ctx, filters)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) HistoryAvailablePools(ctx *gin.Context, filters daos.WorkoutFeedbackHistoryFilters) ([]dbs.IDName, []dbs.IDName, error) {
	if m.historyPoolsFn != nil {
		return m.historyPoolsFn(ctx, filters)
	}
	return nil, nil, nil
}

func (m *mockWorkoutFeedbackDao) TeamsByIDs(ctx *gin.Context, teamIDs []int64) ([]dbs.Team, error) {
	if m.teamsByIDsFn != nil {
		return m.teamsByIDsFn(ctx, teamIDs)
	}
	return nil, nil
}

func (m *mockWorkoutFeedbackDao) GroupsByIDs(ctx *gin.Context, groupIDs []int64) ([]dbs.Group, error) {
	if m.groupsByIDsFn != nil {
		return m.groupsByIDsFn(ctx, groupIDs)
	}
	return nil, nil
}

// fbAccessDao devuelve un DAO de instancias que autoriza todo y considera
// todo ejercicio linkeado: el default de los tests que no ejercitan los guards.
func fbAccessDao() *mockSessionInstanceDao {
	return &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
	}
}

func validCreateRequest() workoutfeedback.CreateFeedbackRequest {
	return workoutfeedback.CreateFeedbackRequest{
		AssignedSessionID:  1,
		AssignedExerciseID: 2,
		ReportSource:       "corredor",
		SessionDate:        "2026-01-15",
		SetNumber:          1,
	}
}

func TestWorkoutFeedbackService_Create_Self(t *testing.T) {
	var captured *dbs.WorkoutFeedback
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			captured = feedback
			feedback.ID = 10
			return nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	feedback, err := svc.Create(nil, 7, validCreateRequest())

	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Equal(t, int64(7), feedback.AthleteUserID)       // atleta = auth por default
	assert.Equal(t, int64(7), feedback.FeedbackOwnerUserID) // reportante = auth
	assert.Equal(t, "corredor", feedback.ReportSource)
	assert.Equal(t, int64(10), feedback.ID)
}

func TestWorkoutFeedbackService_Create_TrainerForAthlete_Owned(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) {
			assert.Equal(t, int64(5), targetUserID)
			assert.Equal(t, int64(7), ownerUserID)
			return true, nil
		},
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			return nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	req := validCreateRequest()
	athlete := int64(5)
	req.AthleteUserID = &athlete

	feedback, err := svc.Create(nil, 7, req)

	require.NoError(t, err)
	assert.Equal(t, int64(5), feedback.AthleteUserID)
	assert.Equal(t, int64(7), feedback.FeedbackOwnerUserID)
}

func TestWorkoutFeedbackService_Create_TrainerForAthlete_NotOwned(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) {
			return false, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	req := validCreateRequest()
	athlete := int64(5)
	req.AthleteUserID = &athlete

	_, err := svc.Create(nil, 7, req)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_Create_Duplicate(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			return daos.ErrWorkoutFeedbackDuplicate
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Create(nil, 7, validCreateRequest())

	require.ErrorIs(t, err, daos.ErrWorkoutFeedbackDuplicate)
}

func TestWorkoutFeedbackService_Create_Validation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*workoutfeedback.CreateFeedbackRequest)
	}{
		{
			name: "session of assignment 0",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.AssignedSessionID = 0
			},
		},
		{
			name: "exercise of assignment 0",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.AssignedExerciseID = 0
			},
		},
		{
			name: "empty report source",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.ReportSource = ""
			},
		},
		{
			name: "invalid session date format",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.SessionDate = "15-01-2026"
			},
		},
		{
			name: "negative set number",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.SetNumber = -1
			},
		},
		{
			name: "rpe out of range",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.RPE = fbInt16Ptr(0)
			},
		},
		{
			name: "rpe above range",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.RPE = fbInt16Ptr(11)
			},
		},
		{
			name: "negative duration",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.DurationMs = fbInt64Ptr(-5)
			},
		},
		{
			name: "negative weight",
			mutate: func(r *workoutfeedback.CreateFeedbackRequest) {
				r.WeightKg = fbFloat64Ptr(-1)
			},
		},
	}

	svc := NewWorkoutFeedbackService(&mockWorkoutFeedbackDao{}, fbAccessDao())
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validCreateRequest()
			tc.mutate(&req)
			_, err := svc.Create(nil, 7, req)
			require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
		})
	}
}

func TestWorkoutFeedbackService_Create_EndedBeforeStarted(t *testing.T) {
	svc := NewWorkoutFeedbackService(&mockWorkoutFeedbackDao{}, fbAccessDao())
	req := validCreateRequest()
	req.StartedAt = fbTimePtr(past)
	req.EndedAt = fbTimePtr(earlier)

	_, err := svc.Create(nil, 7, req)

	require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
}

func TestWorkoutFeedbackService_GetByID_AsAthlete(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 8}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) {
			assert.Equal(t, int64(1), id)
			return fb, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	got, err := svc.GetByID(nil, 7, 1)

	require.NoError(t, err)
	assert.Equal(t, fb, got)
}

func TestWorkoutFeedbackService_GetByID_AsReporter(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 7}
	mock := &mockWorkoutFeedbackDao{getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil }}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.GetByID(nil, 7, 1)

	require.NoError(t, err)
}

func TestWorkoutFeedbackService_GetByID_AsTeamOwner(t *testing.T) {
	teamID := int64(3)
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 9, TeamID: &teamID}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		isTeamOwnerFn: func(ctx *gin.Context, teamID, userID int64) (bool, error) {
			assert.Equal(t, int64(3), teamID)
			assert.Equal(t, int64(7), userID)
			return true, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.GetByID(nil, 7, 1)

	require.NoError(t, err)
}

func TestWorkoutFeedbackService_GetByID_Forbidden(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 9}
	mock := &mockWorkoutFeedbackDao{getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil }}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.GetByID(nil, 7, 1)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_GetByID_NotFound(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) {
			return nil, daos.ErrWorkoutFeedbackNotFound
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.GetByID(nil, 7, 1)

	require.ErrorIs(t, err, daos.ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackService_Search_SelfScope(t *testing.T) {
	var captured daos.WorkoutFeedbackSearchFilters
	mock := &mockWorkoutFeedbackDao{
		searchFn: func(ctx *gin.Context, filters daos.WorkoutFeedbackSearchFilters) ([]dbs.WorkoutFeedback, error) {
			captured = filters
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{})

	require.NoError(t, err)
	require.NotNil(t, captured.SelfUserID)
	assert.Equal(t, int64(7), *captured.SelfUserID)
}

func TestWorkoutFeedbackService_Search_ScopeSelfWithExtraFilters(t *testing.T) {
	var captured daos.WorkoutFeedbackSearchFilters
	sessionID := int64(10)
	exerciseID := int64(20)
	ownerID := int64(30)
	mock := &mockWorkoutFeedbackDao{
		searchFn: func(ctx *gin.Context, filters daos.WorkoutFeedbackSearchFilters) ([]dbs.WorkoutFeedback, error) {
			captured = filters
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{
		AssignedSessionID:   &sessionID,
		AssignedExerciseID:  &exerciseID,
		FeedbackOwnerUserID: &ownerID,
	})

	require.NoError(t, err)
	assert.Equal(t, int64(7), *captured.SelfUserID)
	assert.Equal(t, int64(10), *captured.AssignedSessionID)
	assert.Equal(t, int64(20), *captured.AssignedExerciseID)
	assert.Equal(t, int64(30), *captured.FeedbackOwnerUserID)
}

func TestWorkoutFeedbackService_Search_TeamScope(t *testing.T) {
	var captured daos.WorkoutFeedbackSearchFilters
	teamID := int64(3)
	mock := &mockWorkoutFeedbackDao{
		teamExistsFn:  func(ctx *gin.Context, id int64) (bool, error) { return true, nil },
		isTeamOwnerFn: func(ctx *gin.Context, id, user int64) (bool, error) { return true, nil },
		searchFn: func(ctx *gin.Context, filters daos.WorkoutFeedbackSearchFilters) ([]dbs.WorkoutFeedback, error) {
			captured = filters
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{TeamID: &teamID})

	require.NoError(t, err)
	require.NotNil(t, captured.TeamID)
	assert.Equal(t, int64(3), *captured.TeamID)
	assert.Nil(t, captured.SelfUserID)
}

func TestWorkoutFeedbackService_Search_TeamNotFound(t *testing.T) {
	teamID := int64(3)
	mock := &mockWorkoutFeedbackDao{
		teamExistsFn: func(ctx *gin.Context, id int64) (bool, error) { return false, nil },
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{TeamID: &teamID})

	require.ErrorIs(t, err, ErrTeamNotFound)
}

func TestWorkoutFeedbackService_Search_TeamNotOwner(t *testing.T) {
	teamID := int64(3)
	mock := &mockWorkoutFeedbackDao{
		teamExistsFn:  func(ctx *gin.Context, id int64) (bool, error) { return true, nil },
		isTeamOwnerFn: func(ctx *gin.Context, id, user int64) (bool, error) { return false, nil },
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{TeamID: &teamID})

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_Search_AthleteScope(t *testing.T) {
	var captured daos.WorkoutFeedbackSearchFilters
	athleteID := int64(5)
	mock := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) { return true, nil },
		searchFn: func(ctx *gin.Context, filters daos.WorkoutFeedbackSearchFilters) ([]dbs.WorkoutFeedback, error) {
			captured = filters
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{AthleteUserID: &athleteID})

	require.NoError(t, err)
	require.NotNil(t, captured.AthleteUserID)
	assert.Equal(t, int64(5), *captured.AthleteUserID)
}

func TestWorkoutFeedbackService_Search_AthleteNotOwned(t *testing.T) {
	athleteID := int64(5)
	mock := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) { return false, nil },
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{AthleteUserID: &athleteID})

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_Search_AthleteIsSelf(t *testing.T) {
	var captured daos.WorkoutFeedbackSearchFilters
	athleteID := int64(7)
	mock := &mockWorkoutFeedbackDao{
		searchFn: func(ctx *gin.Context, filters daos.WorkoutFeedbackSearchFilters) ([]dbs.WorkoutFeedback, error) {
			captured = filters
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{AthleteUserID: &athleteID})

	require.NoError(t, err)
	require.NotNil(t, captured.AthleteUserID)
	assert.Equal(t, int64(7), *captured.AthleteUserID)
}

func TestWorkoutFeedbackService_Search_InvalidDates(t *testing.T) {
	svc := NewWorkoutFeedbackService(&mockWorkoutFeedbackDao{}, fbAccessDao())
	badFrom := "not-a-date"

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{SessionDateFrom: &badFrom})

	require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
}

func TestWorkoutFeedbackService_Search_DateRangePassed(t *testing.T) {
	var captured daos.WorkoutFeedbackSearchFilters
	from := "2026-01-01"
	to := "2026-01-31"
	mock := &mockWorkoutFeedbackDao{
		searchFn: func(ctx *gin.Context, filters daos.WorkoutFeedbackSearchFilters) ([]dbs.WorkoutFeedback, error) {
			captured = filters
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Search(nil, 7, workoutfeedback.SearchFilters{SessionDateFrom: &from, SessionDateTo: &to})

	require.NoError(t, err)
	require.NotNil(t, captured.SessionDateFrom)
	require.NotNil(t, captured.SessionDateTo)
	assert.Equal(t, "2026-01-01", captured.SessionDateFrom.Format("2006-01-02"))
	assert.Equal(t, "2026-01-31", captured.SessionDateTo.Format("2006-01-02"))
}

func TestWorkoutFeedbackService_Update_Partial(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7}
	var applied map[string]interface{}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			applied = updates
			updated := *fb
			return &updated, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	rpe := int16(8)
	req := workoutfeedback.UpdateFeedbackRequest{RPE: &rpe}
	_, err := svc.Update(nil, 7, 1, req)

	require.NoError(t, err)
	assert.Equal(t, int16(8), applied["rpe"])
	_, hasSession := applied["assigned_session_id"]
	assert.False(t, hasSession, "no debe editarse assigned_session_id si no viene")
}

func TestWorkoutFeedbackService_Update_NotFound(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) {
			return nil, daos.ErrWorkoutFeedbackNotFound
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{})

	require.ErrorIs(t, err, daos.ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackService_Update_Forbidden(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 9}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{})

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_Update_Duplicate(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			return nil, daos.ErrWorkoutFeedbackDuplicate
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{SetNumber: fbIntPtr(5)})

	require.ErrorIs(t, err, daos.ErrWorkoutFeedbackDuplicate)
}

func TestWorkoutFeedbackService_SoftDelete_Reporter(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 7}
	var deleted bool
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		softDeleteFn: func(ctx *gin.Context, id int64) error {
			deleted = true
			return nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	err := svc.SoftDelete(nil, 7, 1)

	require.NoError(t, err)
	assert.True(t, deleted)
}

func TestWorkoutFeedbackService_SoftDelete_Forbidden(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 9}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	err := svc.SoftDelete(nil, 7, 1)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_SoftDelete_NotFound(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) {
			return nil, daos.ErrWorkoutFeedbackNotFound
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	err := svc.SoftDelete(nil, 7, 1)

	require.ErrorIs(t, err, daos.ErrWorkoutFeedbackNotFound)
}

func validPointsRequest() workoutfeedback.CreatePointsRequest {
	return workoutfeedback.CreatePointsRequest{
		Points: []workoutfeedback.PointInput{
			{Order: 0, SessionInstanceID: 3, ExerciseInstanceID: 4, Latitude: -34.6, Longitude: -58.4, RecordedAt: time.Date(2026, 9, 24, 14, 0, 0, 0, time.UTC)},
			{Order: 1, SessionInstanceID: 3, ExerciseInstanceID: 4, Latitude: -34.61, Longitude: -58.41, RecordedAt: time.Date(2026, 9, 24, 14, 0, 1, 0, time.UTC)},
		},
	}
}

func TestWorkoutFeedbackService_CreatePoints_Success(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		bulkCreatePointsFn: func(ctx *gin.Context, feedbackID int64, points []dbs.WorkoutFeedbackPoint) (int64, error) {
			assert.Equal(t, int64(1), feedbackID)
			assert.Len(t, points, 2)
			assert.Equal(t, 0, points[0].Order)
			assert.Equal(t, -34.6, points[0].Latitude)
			assert.Equal(t, time.Date(2026, 9, 24, 14, 0, 1, 0, time.UTC), points[1].RecordedAt)
			return 2, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	result, err := svc.CreatePoints(nil, 7, 1, validPointsRequest())

	require.NoError(t, err)
	assert.Equal(t, 2, result.Created)
	assert.Equal(t, 0, result.Skipped)
}

func TestWorkoutFeedbackService_CreatePoints_RetryComputesSkipped(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		bulkCreatePointsFn: func(ctx *gin.Context, feedbackID int64, points []dbs.WorkoutFeedbackPoint) (int64, error) {
			// Reintento: la DB ya tenía los 2 posiciones → no inserta ninguna.
			return 0, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	result, err := svc.CreatePoints(nil, 7, 1, validPointsRequest())

	require.NoError(t, err)
	assert.Equal(t, 0, result.Created)
	assert.Equal(t, 2, result.Skipped)
}

func TestWorkoutFeedbackService_CreatePoints_NotFound(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) {
			return nil, daos.ErrWorkoutFeedbackNotFound
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.CreatePoints(nil, 7, 1, validPointsRequest())

	require.ErrorIs(t, err, daos.ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackService_CreatePoints_Forbidden(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 9}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.CreatePoints(nil, 7, 1, validPointsRequest())

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_CreatePoints_Validation(t *testing.T) {
	base := validPointsRequest()

	cases := []struct {
		name   string
		mutate func(*workoutfeedback.CreatePointsRequest)
	}{
		{
			name: "empty points",
			mutate: func(r *workoutfeedback.CreatePointsRequest) {
				r.Points = []workoutfeedback.PointInput{}
			},
		},
		{
			name: "too many points",
			mutate: func(r *workoutfeedback.CreatePointsRequest) {
				points := make([]workoutfeedback.PointInput, maxPointsPerBulk+1)
				for i := range points {
					points[i] = base.Points[0]
					points[i].Order = i
				}
				r.Points = points
			},
		},
		{
			name: "negative order",
			mutate: func(r *workoutfeedback.CreatePointsRequest) {
				r.Points[1].Order = -1
			},
		},
		{
			name: "zero session instance",
			mutate: func(r *workoutfeedback.CreatePointsRequest) {
				r.Points[1].SessionInstanceID = 0
			},
		},
		{
			name: "zero exercise instance",
			mutate: func(r *workoutfeedback.CreatePointsRequest) {
				r.Points[1].ExerciseInstanceID = 0
			},
		},
		{
			name: "latitude out of range",
			mutate: func(r *workoutfeedback.CreatePointsRequest) {
				r.Points[1].Latitude = 91
			},
		},
		{
			name: "longitude out of range",
			mutate: func(r *workoutfeedback.CreatePointsRequest) {
				r.Points[1].Longitude = -181
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7}
			mock := &mockWorkoutFeedbackDao{
				getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
			}
			svc := NewWorkoutFeedbackService(mock, fbAccessDao())

			req := validPointsRequest()
			tc.mutate(&req)
			_, err := svc.CreatePoints(nil, 7, 1, req)

			require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
		})
	}
}

func TestWorkoutFeedbackService_GetPoints_Success(t *testing.T) {
	teamID := int64(10)
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 9, TeamID: &teamID}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		isTeamOwnerFn: func(ctx *gin.Context, teamID, userID int64) (bool, error) {
			assert.Equal(t, int64(10), teamID)
			assert.Equal(t, int64(7), userID)
			return true, nil
		},
		getPointsByFeedbackFn: func(ctx *gin.Context, feedbackID int64) ([]dbs.WorkoutFeedbackPoint, error) {
			assert.Equal(t, int64(1), feedbackID)
			return []dbs.WorkoutFeedbackPoint{
				{ID: 11, FeedbackID: 1, Order: 0, Latitude: -34.6, Longitude: -58.4},
			}, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	points, err := svc.GetPoints(nil, 7, 1)

	require.NoError(t, err)
	require.Len(t, points, 1)
	assert.Equal(t, -34.6, points[0].Latitude)
}

func TestWorkoutFeedbackService_GetPoints_EmptyIsArrayNotNil(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		getPointsByFeedbackFn: func(ctx *gin.Context, feedbackID int64) ([]dbs.WorkoutFeedbackPoint, error) {
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	points, err := svc.GetPoints(nil, 7, 1)

	require.NoError(t, err)
	assert.NotNil(t, points)
	assert.Empty(t, points)
}

func TestWorkoutFeedbackService_GetPoints_Forbidden(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 9}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.GetPoints(nil, 7, 1)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_GetPoints_NotFound(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) {
			return nil, daos.ErrWorkoutFeedbackNotFound
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.GetPoints(nil, 7, 1)

	require.ErrorIs(t, err, daos.ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackService_GetSessionFeedback_Self(t *testing.T) {
	var gotTarget *int64
	mock := &mockWorkoutFeedbackDao{
		getBySessionFn: func(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error) {
			gotTarget = athleteUserID
			return []dbs.WorkoutFeedback{{ID: 1, AssignedSessionID: 10}}, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	feedbacks, err := svc.GetSessionFeedback(nil, 7, 10, nil)

	require.NoError(t, err)
	require.Len(t, feedbacks, 1)
	require.NotNil(t, gotTarget)
	assert.Equal(t, int64(7), *gotTarget) // self => target = authUserID
}

func TestWorkoutFeedbackService_GetSessionFeedback_SelfPassedExplicitly(t *testing.T) {
	var gotTarget *int64
	mock := &mockWorkoutFeedbackDao{
		getBySessionFn: func(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error) {
			gotTarget = athleteUserID
			return []dbs.WorkoutFeedback{}, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	// athlete_user_id = authUserID: no hace falta trainer-check.
	self := int64(7)
	_, err := svc.GetSessionFeedback(nil, 7, 10, &self)

	require.NoError(t, err)
	require.NotNil(t, gotTarget)
	assert.Equal(t, int64(7), *gotTarget)
}

func TestWorkoutFeedbackService_GetSessionFeedback_TrainerForAthleteInOwnedTeam(t *testing.T) {
	var gotTarget *int64
	mock := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) {
			assert.Equal(t, int64(8), targetUserID)
			assert.Equal(t, int64(7), ownerUserID)
			return true, nil
		},
		getBySessionFn: func(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error) {
			gotTarget = athleteUserID
			return []dbs.WorkoutFeedback{{ID: 1, AthleteUserID: 8}}, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	athlete := int64(8)
	feedbacks, err := svc.GetSessionFeedback(nil, 7, 10, &athlete)

	require.NoError(t, err)
	require.Len(t, feedbacks, 1)
	require.NotNil(t, gotTarget)
	assert.Equal(t, int64(8), *gotTarget)
}

func TestWorkoutFeedbackService_GetSessionFeedback_TrainerForOutsider_Forbidden(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(ctx *gin.Context, targetUserID, ownerUserID int64) (bool, error) {
			return false, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	athlete := int64(8)
	_, err := svc.GetSessionFeedback(nil, 7, 10, &athlete)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
}

func TestWorkoutFeedbackService_GetSessionFeedback_InvalidAthleteID(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	athlete := int64(0)
	_, err := svc.GetSessionFeedback(nil, 7, 10, &athlete)

	require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
}

func TestWorkoutFeedbackService_GetSessionFeedback_NilIsEmptySlice(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		getBySessionFn: func(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error) {
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	feedbacks, err := svc.GetSessionFeedback(nil, 7, 10, nil)

	require.NoError(t, err)
	require.NotNil(t, feedbacks)
	assert.Empty(t, feedbacks)
}

func TestWorkoutFeedbackService_GetSessionFeedback_DAOErrorPropagates(t *testing.T) {
	mock := &mockWorkoutFeedbackDao{
		getBySessionFn: func(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error) {
			return nil, assert.AnError
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	_, err := svc.GetSessionFeedback(nil, 7, 10, nil)

	require.ErrorIs(t, err, assert.AnError)
}

// Helpers de punteros.
func fbInt16Ptr(v int16) *int16       { return &v }
func fbIntPtr(v int) *int             { return &v }
func fbInt64Ptr(v int64) *int64       { return &v }
func fbFloat64Ptr(v float64) *float64 { return &v }

var (
	past    = time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	earlier = time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)
)

func fbTimePtr(v time.Time) *time.Time { return &v }

// Guards de acceso y coherencia de la instancia (optimizaciones D2).

func TestWorkoutFeedbackService_Create_CrossTenant_Forbidden(t *testing.T) {
	created := false
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			created = true
			return nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return false, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	_, err := svc.Create(nil, 7, validCreateRequest())

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
	assert.False(t, created)
}

func TestWorkoutFeedbackService_Create_AthleteCrossTenant_Forbidden(t *testing.T) {
	created := false
	mock := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			created = true
			return nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, callerID int64) (bool, error) {
			return callerID == 7, nil
		},
		exerciseBelongsFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	req := validCreateRequest()
	athlete := int64(5)
	req.AthleteUserID = &athlete

	_, err := svc.Create(nil, 7, req)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
	assert.False(t, created)
}

func TestWorkoutFeedbackService_Create_ExerciseNotInSession_Invalid(t *testing.T) {
	created := false
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			created = true
			return nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return false, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	_, err := svc.Create(nil, 7, validCreateRequest())

	require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
	assert.Contains(t, err.Error(), "assigned_exercise_id")
	assert.False(t, created)
}

func TestWorkoutFeedbackService_Create_TeamMismatch_Invalid(t *testing.T) {
	created := false
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			created = true
			return nil
		},
	}
	derived := int64(3)
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		teamIDForSessionFn:  func(_ *gin.Context, _ int64) (*int64, error) { return &derived, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	req := validCreateRequest()
	wrong := int64(4)
	req.TeamID = &wrong

	_, err := svc.Create(nil, 7, req)

	require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
	assert.Contains(t, err.Error(), "team_id")
	assert.False(t, created)
}

func TestWorkoutFeedbackService_Create_TeamDerivedWhenAbsent(t *testing.T) {
	var captured *dbs.WorkoutFeedback
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			captured = feedback
			return nil
		},
	}
	derived := int64(3)
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		teamIDForSessionFn:  func(_ *gin.Context, _ int64) (*int64, error) { return &derived, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	_, err := svc.Create(nil, 7, validCreateRequest())

	require.NoError(t, err)
	require.NotNil(t, captured)
	require.NotNil(t, captured.TeamID)
	assert.Equal(t, int64(3), *captured.TeamID)
}

func TestWorkoutFeedbackService_Create_TeamMatchesDerived(t *testing.T) {
	var captured *dbs.WorkoutFeedback
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			captured = feedback
			return nil
		},
	}
	derived := int64(3)
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		teamIDForSessionFn:  func(_ *gin.Context, _ int64) (*int64, error) { return &derived, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	req := validCreateRequest()
	team := int64(3)
	req.TeamID = &team

	_, err := svc.Create(nil, 7, req)

	require.NoError(t, err)
	require.NotNil(t, captured)
	require.NotNil(t, captured.TeamID)
	assert.Equal(t, int64(3), *captured.TeamID)
}

func TestWorkoutFeedbackService_Create_SyntheticInstanceWithoutTeam(t *testing.T) {
	var captured *dbs.WorkoutFeedback
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			captured = feedback
			return nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		teamIDForSessionFn:  func(_ *gin.Context, _ int64) (*int64, error) { return nil, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	_, err := svc.Create(nil, 7, validCreateRequest())

	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.Nil(t, captured.TeamID)
}

func TestWorkoutFeedbackService_Create_TeamForSyntheticRejected(t *testing.T) {
	created := false
	mock := &mockWorkoutFeedbackDao{
		createFn: func(ctx *gin.Context, feedback *dbs.WorkoutFeedback) error {
			created = true
			return nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		teamIDForSessionFn:  func(_ *gin.Context, _ int64) (*int64, error) { return nil, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	req := validCreateRequest()
	team := int64(3)
	req.TeamID = &team

	_, err := svc.Create(nil, 7, req)

	require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
	assert.False(t, created)
}

func TestWorkoutFeedbackService_GetSessionFeedback_NoInstanceAccess_Forbidden(t *testing.T) {
	read := false
	mock := &mockWorkoutFeedbackDao{
		getBySessionFn: func(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error) {
			read = true
			return []dbs.WorkoutFeedback{}, nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return false, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	_, err := svc.GetSessionFeedback(nil, 7, 10, nil)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
	assert.False(t, read)
}

func TestWorkoutFeedbackService_GetSessionFeedback_TrainerOwnedAthleteNoInstanceAccess(t *testing.T) {
	read := false
	mock := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		getBySessionFn: func(ctx *gin.Context, sessionInstanceID int64, athleteUserID *int64) ([]dbs.WorkoutFeedback, error) {
			read = true
			return []dbs.WorkoutFeedback{}, nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return false, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	athlete := int64(8)
	_, err := svc.GetSessionFeedback(nil, 7, 10, &athlete)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
	assert.False(t, read)
}

// Guards de Update: mover instancia/ejercicio/team repite las validaciones de
// Create sin agregar queries cuando solo se editan métricas/annotations.

func TestWorkoutFeedbackService_Update_ContentUnchanged_NoInstanceQueries(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7, AssignedSessionID: 10, AssignedExerciseID: 2}
	var applied map[string]interface{}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			applied = updates
			return fb, nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { t.Fatal("no debe consultar acceso"); return false, nil },
		exerciseBelongsFn: func(_ *gin.Context, _, _ int64) (bool, error) {
			t.Fatal("no debe validar ejercicio")
			return false, nil
		},
		teamIDForSessionFn: func(_ *gin.Context, _ int64) (*int64, error) { t.Fatal("no debe derivar team"); return nil, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	rpe := int16(8)
	notes := "buena serie"
	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{RPE: &rpe, Annotations: &notes})

	require.NoError(t, err)
	assert.Equal(t, int16(8), applied["rpe"])
	assert.Equal(t, "buena serie", applied["annotations"])
}

func TestWorkoutFeedbackService_Update_MoveToForeignTeam_Invalid(t *testing.T) {
	team := int64(3)
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7, TeamID: &team, AssignedSessionID: 10, AssignedExerciseID: 2}
	updated := false
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			updated = true
			return fb, nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		teamIDForSessionFn: func(_ *gin.Context, _ int64) (*int64, error) { return &team, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	foreign := int64(4)
	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{TeamID: &foreign})

	require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
	assert.Contains(t, err.Error(), "team_id")
	assert.False(t, updated)
}

func TestWorkoutFeedbackService_Update_MoveToForeignInstance_Forbidden(t *testing.T) {
	team := int64(3)
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7, TeamID: &team, AssignedSessionID: 10, AssignedExerciseID: 2}
	updated := false
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			updated = true
			return fb, nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return false, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	foreign := int64(99)
	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{AssignedSessionID: &foreign})

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
	assert.False(t, updated)
}

func TestWorkoutFeedbackService_Update_MoveToInstanceAthleteWithoutAccess_Forbidden(t *testing.T) {
	team := int64(3)
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 8, FeedbackOwnerUserID: 7, TeamID: &team, AssignedSessionID: 10, AssignedExerciseID: 2}
	updated := false
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			updated = true
			return fb, nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, callerID int64) (bool, error) { return callerID == 7, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	other := int64(99)
	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{AssignedSessionID: &other})

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
	assert.False(t, updated)
}

func TestWorkoutFeedbackService_Update_MoveToForeignExercise_Invalid(t *testing.T) {
	team := int64(3)
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7, TeamID: &team, AssignedSessionID: 10, AssignedExerciseID: 2}
	updated := false
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			updated = true
			return fb, nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		exerciseBelongsFn: func(_ *gin.Context, _, _ int64) (bool, error) { return false, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	foreign := int64(50)
	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{AssignedExerciseID: &foreign})

	require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
	assert.Contains(t, err.Error(), "assigned_exercise_id")
	assert.False(t, updated)
}

func TestWorkoutFeedbackService_Update_MoveInstanceDerivesTeam(t *testing.T) {
	oldTeam := int64(3)
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7, TeamID: &oldTeam, AssignedSessionID: 10, AssignedExerciseID: 2}
	var applied map[string]interface{}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			applied = updates
			return fb, nil
		},
	}
	newTeam := int64(5)
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		teamIDForSessionFn:  func(_ *gin.Context, _ int64) (*int64, error) { return &newTeam, nil },
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	other := int64(20)
	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{AssignedSessionID: &other})

	require.NoError(t, err)
	assert.Equal(t, int64(5), applied["team_id"])
}

// Un update que solo cambia el ejercicio de un feedback con instancia huérfana
// conserva el team_id existente: no se re-deriva ni se pisa con nil.
func TestWorkoutFeedbackService_Update_ExerciseOnly_KeepsOrphanTeam(t *testing.T) {
	team := int64(3)
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7, TeamID: &team, AssignedSessionID: 10, AssignedExerciseID: 2}
	var applied map[string]interface{}
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		updateFn: func(ctx *gin.Context, id int64, updates map[string]interface{}) (*dbs.WorkoutFeedback, error) {
			applied = updates
			return fb, nil
		},
	}
	instanceDao := &mockSessionInstanceDao{
		exerciseBelongsFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		teamIDForSessionFn: func(_ *gin.Context, _ int64) (*int64, error) {
			t.Fatal("no debe re-derivar el team si la instancia no cambió")
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, instanceDao)

	newExercise := int64(5)
	_, err := svc.Update(nil, 7, 1, workoutfeedback.UpdateFeedbackRequest{AssignedExerciseID: &newExercise})

	require.NoError(t, err)
	_, hasTeam := applied["team_id"]
	assert.False(t, hasTeam, "el team_id existente se preserva sin tocarse")
}

// Propagación de errores de los helpers de instancia (sin tragarlos ni
// convertirlos a sentinels de negocio).

func TestWorkoutFeedbackService_Create_InstanceGuardErrorsPropagate(t *testing.T) {
	cases := []struct {
		name       string
		instanceFn *mockSessionInstanceDao
	}{
		{
			name: "has_instance_access",
			instanceFn: &mockSessionInstanceDao{
				hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return false, assert.AnError },
			},
		},
		{
			name: "exercise_belongs",
			instanceFn: &mockSessionInstanceDao{
				hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
				exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return false, assert.AnError },
			},
		},
		{
			name: "team_id_for_session",
			instanceFn: &mockSessionInstanceDao{
				hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
				exerciseBelongsFn:   func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
				teamIDForSessionFn:  func(_ *gin.Context, _ int64) (*int64, error) { return nil, assert.AnError },
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewWorkoutFeedbackService(&mockWorkoutFeedbackDao{}, tc.instanceFn)
			_, err := svc.Create(nil, 7, validCreateRequest())
			require.ErrorIs(t, err, assert.AnError)
		})
	}
}

func TestWorkoutFeedbackService_GetSessionFeedback_InstanceGuardErrorPropagates(t *testing.T) {
	instanceDao := &mockSessionInstanceDao{
		hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) { return false, assert.AnError },
	}
	svc := NewWorkoutFeedbackService(&mockWorkoutFeedbackDao{}, instanceDao)

	_, err := svc.GetSessionFeedback(nil, 7, 10, nil)

	require.ErrorIs(t, err, assert.AnError)
}

// buildUpdates arma el update parcial completo y valida cada campo provisto
// antes de tocar la DB.
func TestWorkoutFeedbackService_BuildUpdates_CompletoYValidaciones(t *testing.T) {
	review := "2026-03-10"
	reportSource := "corredor"
	completion := "completa"
	annotations := "nota"
	startedAt := time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC)
	endedAt := startedAt.Add(time.Hour)

	updates, err := buildUpdates(workoutfeedback.UpdateFeedbackRequest{
		TeamID: fbInt64Ptr(4), AssignedSessionID: fbInt64Ptr(5), AssignedExerciseID: fbInt64Ptr(6),
		ReportSource: &reportSource, SessionDate: &review, SetNumber: fbIntPtr(1),
		StartedAt: &startedAt, EndedAt: &endedAt, DurationMs: fbInt64Ptr(60000),
		ActiveDurationMs: fbInt64Ptr(50000), WeightKg: fbFloat64Ptr(2.5), Reps: fbIntPtr(10),
		DistanceMeters: fbFloat64Ptr(3.2), RPE: fbInt16Ptr(8), AvgHeartRate: fbInt16Ptr(145),
		MaxHeartRate: fbInt16Ptr(170), CompletionStatus: &completion,
		ElevationGainMeters: fbFloat64Ptr(12), Cadence: fbInt16Ptr(88),
		Annotations: &annotations, MediaURLs: []string{"https://media.foo/a.jpg"},
	})

	require.NoError(t, err)
	for _, key := range []string{
		"team_id", "assigned_session_id", "assigned_exercise_id", "report_source",
		"session_date", "set_number", "started_at", "ended_at", "duration_ms",
		"active_duration_ms", "weight_kg", "reps", "distance_meters", "rpe",
		"avg_heart_rate", "max_heart_rate", "completion_status", "elevation_gain_meters",
		"cadence", "annotations", "media_urls",
	} {
		assert.Contains(t, updates, key)
	}

	assert.Equal(t, int64(4), updates["team_id"])
	assert.Equal(t, int64(5), updates["assigned_session_id"])
	assert.Equal(t, int64(6), updates["assigned_exercise_id"])
	assert.Equal(t, reportSource, updates["report_source"])
	assert.Equal(t, time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC), updates["session_date"])
	assert.Equal(t, 1, updates["set_number"])
	assert.Equal(t, startedAt, updates["started_at"])
	assert.Equal(t, endedAt, updates["ended_at"])
	assert.Equal(t, int64(60000), updates["duration_ms"])
	assert.Equal(t, int64(50000), updates["active_duration_ms"])
	assert.Equal(t, 2.5, updates["weight_kg"])
	assert.Equal(t, 10, updates["reps"])
	assert.Equal(t, 3.2, updates["distance_meters"])
	assert.Equal(t, int16(8), updates["rpe"])
	assert.Equal(t, int16(145), updates["avg_heart_rate"])
	assert.Equal(t, int16(170), updates["max_heart_rate"])
	assert.Equal(t, completion, updates["completion_status"])
	assert.Equal(t, 12.0, updates["elevation_gain_meters"])
	assert.Equal(t, int16(88), updates["cadence"])
	assert.Equal(t, annotations, updates["annotations"])

	media, ok := updates["media_urls"].(pgtype.TextArray)
	require.True(t, ok)
	var mediaURLs []string
	require.NoError(t, media.AssignTo(&mediaURLs))
	assert.Equal(t, []string{"https://media.foo/a.jpg"}, mediaURLs)

	badDate := "10/03/2026"
	emptySource := ""
	cases := []struct {
		name string
		req  workoutfeedback.UpdateFeedbackRequest
	}{
		{"team cero", workoutfeedback.UpdateFeedbackRequest{TeamID: fbInt64Ptr(0)}},
		{"session cero", workoutfeedback.UpdateFeedbackRequest{AssignedSessionID: fbInt64Ptr(0)}},
		{"exercise cero", workoutfeedback.UpdateFeedbackRequest{AssignedExerciseID: fbInt64Ptr(0)}},
		{"set negativo", workoutfeedback.UpdateFeedbackRequest{SetNumber: fbIntPtr(-1)}},
		{"report source vacio", workoutfeedback.UpdateFeedbackRequest{ReportSource: &emptySource}},
		{"fecha invalida", workoutfeedback.UpdateFeedbackRequest{SessionDate: &badDate}},
		{"ended antes de started", workoutfeedback.UpdateFeedbackRequest{StartedAt: &endedAt, EndedAt: &startedAt}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := buildUpdates(tc.req)
			require.ErrorIs(t, err, ErrWorkoutFeedbackInvalid)
		})
	}
}

// Create resuelve el acceso con un solo batch y la pertenencia+team con una
// sola lectura combinada, sin las consultas single que hacía antes.
func TestWorkoutFeedbackService_Create_UsesBatchAccessAndCombinedRead(t *testing.T) {
	created := false
	feedbackDao := &mockWorkoutFeedbackDao{
		createFn: func(_ *gin.Context, _ *dbs.WorkoutFeedback) error {
			created = true
			return nil
		},
	}
	batchCalls := 0
	var batchUsers []int64
	combinedCalls := 0
	team := int64(3)
	instanceDao := &feedbackInstanceDao{
		mockSessionInstanceDao: &mockSessionInstanceDao{
			hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) {
				t.Fatal("el batch debe reemplazar la consulta single")
				return false, nil
			},
			hasInstanceAccessBatchFn: func(_ *gin.Context, _ int64, userIDs []int64) (map[int64]bool, error) {
				batchCalls++
				batchUsers = append([]int64(nil), userIDs...)
				return map[int64]bool{7: true}, nil
			},
			exerciseBelongsFn: func(_ *gin.Context, _, _ int64) (bool, error) {
				t.Fatal("la lectura combinada debe reemplazar el lookup de pertenencia")
				return false, nil
			},
			teamIDForSessionFn: func(_ *gin.Context, _ int64) (*int64, error) {
				t.Fatal("la lectura combinada debe reemplazar el lookup de team")
				return nil, nil
			},
		},
		exerciseTeamFn: func(_ *gin.Context, instanceID, exerciseInstanceID int64) (bool, *int64, error) {
			combinedCalls++
			assert.Equal(t, int64(1), instanceID)
			assert.Equal(t, int64(2), exerciseInstanceID)
			return true, &team, nil
		},
	}
	svc := NewWorkoutFeedbackService(feedbackDao, instanceDao)

	fb, err := svc.Create(nil, 7, validCreateRequest())

	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, 1, batchCalls)
	assert.Equal(t, []int64{7}, batchUsers, "self no duplica al caller")
	assert.Equal(t, 1, combinedCalls)
	require.NotNil(t, fb.TeamID)
	assert.Equal(t, int64(3), *fb.TeamID)
}

// Coach + atleta comparten un único batch (mismo mapa de autorización) y una
// única lectura combinada: paridad con las dos HasInstanceAccess secuenciales.
func TestWorkoutFeedbackService_Create_TrainerAthleteBatchParity(t *testing.T) {
	created := false
	feedbackDao := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		createFn: func(_ *gin.Context, _ *dbs.WorkoutFeedback) error {
			created = true
			return nil
		},
	}
	batchCalls := 0
	var batchUsers []int64
	combinedCalls := 0
	team := int64(21)
	instanceDao := &feedbackInstanceDao{
		mockSessionInstanceDao: &mockSessionInstanceDao{
			hasInstanceAccessFn: func(_ *gin.Context, _, _ int64) (bool, error) {
				t.Fatal("el batch debe reemplazar las consultas single")
				return false, nil
			},
			hasInstanceAccessBatchFn: func(_ *gin.Context, _ int64, userIDs []int64) (map[int64]bool, error) {
				batchCalls++
				batchUsers = append([]int64(nil), userIDs...)
				return map[int64]bool{7: true, 5: true}, nil
			},
		},
		exerciseTeamFn: func(_ *gin.Context, _, _ int64) (bool, *int64, error) {
			combinedCalls++
			return true, &team, nil
		},
	}
	svc := NewWorkoutFeedbackService(feedbackDao, instanceDao)

	req := validCreateRequest()
	athlete := int64(5)
	req.AthleteUserID = &athlete

	fb, err := svc.Create(nil, 7, req)

	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, 1, batchCalls)
	assert.Equal(t, []int64{7, 5}, batchUsers)
	assert.Equal(t, 1, combinedCalls)
	assert.Equal(t, int64(5), fb.AthleteUserID)
	assert.Equal(t, int64(7), fb.FeedbackOwnerUserID)
	require.NotNil(t, fb.TeamID)
	assert.Equal(t, int64(21), *fb.TeamID)
}

// El batch conserva la matriz: atleta sin acceso a la instancia → 403 sin crear.
func TestWorkoutFeedbackService_Create_TrainerAthleteBatchDenied(t *testing.T) {
	created := false
	feedbackDao := &mockWorkoutFeedbackDao{
		userInTeamOwnedByFn: func(_ *gin.Context, _, _ int64) (bool, error) { return true, nil },
		createFn: func(_ *gin.Context, _ *dbs.WorkoutFeedback) error {
			created = true
			return nil
		},
	}
	instanceDao := &feedbackInstanceDao{
		mockSessionInstanceDao: &mockSessionInstanceDao{
			hasInstanceAccessBatchFn: func(_ *gin.Context, _ int64, _ []int64) (map[int64]bool, error) {
				return map[int64]bool{7: true, 5: false}, nil
			},
		},
		exerciseTeamFn: func(_ *gin.Context, _, _ int64) (bool, *int64, error) {
			t.Fatal("sin acceso no debe resolverse la lectura combinada")
			return false, nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(feedbackDao, instanceDao)

	req := validCreateRequest()
	athlete := int64(5)
	req.AthleteUserID = &athlete

	_, err := svc.Create(nil, 7, req)

	require.ErrorIs(t, err, ErrWorkoutFeedbackForbidden)
	assert.False(t, created)
}

// CreatePoints ya es un bulk idempotente: N puntos generan un solo INSERT
// (una sola llamada al DAO), no una por punto.
func TestWorkoutFeedbackService_CreatePoints_SingleBulkCall(t *testing.T) {
	fb := &dbs.WorkoutFeedback{ID: 1, AthleteUserID: 7, FeedbackOwnerUserID: 7}
	bulkCalls := 0
	mock := &mockWorkoutFeedbackDao{
		getByIDFn: func(_ *gin.Context, _ int64) (*dbs.WorkoutFeedback, error) { return fb, nil },
		bulkCreatePointsFn: func(_ *gin.Context, feedbackID int64, points []dbs.WorkoutFeedbackPoint) (int64, error) {
			bulkCalls++
			assert.Equal(t, int64(1), feedbackID)
			assert.Len(t, points, 5)
			return int64(len(points)), nil
		},
		getPointsByFeedbackFn: func(_ *gin.Context, _ int64) ([]dbs.WorkoutFeedbackPoint, error) {
			t.Fatal("CreatePoints no debe releer los puntos")
			return nil, nil
		},
	}
	svc := NewWorkoutFeedbackService(mock, fbAccessDao())

	req := workoutfeedback.CreatePointsRequest{Points: make([]workoutfeedback.PointInput, 0, 5)}
	for i := 0; i < 5; i++ {
		req.Points = append(req.Points, workoutfeedback.PointInput{
			Order: i, SessionInstanceID: 3, ExerciseInstanceID: 4,
			Latitude: -34.6, Longitude: -58.4, RecordedAt: time.Date(2026, 9, 24, 14, 0, i, 0, time.UTC),
		})
	}

	result, err := svc.CreatePoints(nil, 7, 1, req)

	require.NoError(t, err)
	assert.Equal(t, 1, bulkCalls)
	assert.Equal(t, 5, result.Created)
	assert.Equal(t, 0, result.Skipped)
}
