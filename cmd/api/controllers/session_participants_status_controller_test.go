package controllers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/runnersession"
	"simple-arq-golang/cmd/api/services"
)

type mockSessionParticipantsStatusService struct {
	getFn func(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error)
}

func (m *mockSessionParticipantsStatusService) GetParticipantsStatus(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error) {
	if m.getFn != nil {
		return m.getFn(ctx, authUserID, sessionInstanceID)
	}
	return nil, nil
}

func participantsStatusRouter(svc services.SessionParticipantsStatusServiceInterface, authUserID int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if authUserID > 0 {
		r.Use(func(c *gin.Context) {
			setAuthUserID(c, authUserID)
			c.Next()
		})
	}
	r.GET("/session-instances/:id/participants-status", NewSessionParticipantsStatusController(svc).GetParticipantsStatus)
	return r
}

func participantsStatusDataFor() *runnersession.ParticipantsStatusData {
	startDate := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 11, 30, 18, 4, 0, 0, time.UTC)
	endedAt := time.Date(2026, 11, 30, 18, 3, 0, 0, time.UTC)
	completed := "completed"
	return &runnersession.ParticipantsStatusData{
		SessionInstanceID: 88,
		TeamID:            45,
		GroupID:           67,
		Participants: []runnersession.ParticipantStatus{
			{
				AthleteUserID: 1001,
				RunnerSession: &runnersession.ParticipantRunnerSession{
					ID:                9001,
					SessionInstanceID: 88,
					AthleteUserID:     1001,
					Status:            "wip",
					StartDate:         startDate,
				},
			},
			{AthleteUserID: 1002, RunnerSession: nil},
		},
		Feedback: []runnersession.ParticipantFeedback{
			{
				ID:                 7001,
				AssignedSessionID:  88,
				AssignedExerciseID: 55,
				AthleteUserID:      1001,
				SetNumber:          1,
				CompletionStatus:   &completed,
				UpdatedAt:          updatedAt,
				EndedAt:            &endedAt,
			},
		},
	}
}

func TestSessionParticipantsStatusController_OwnerGetsParticipants(t *testing.T) {
	var gotAuthUserID, gotSessionInstanceID int64
	svc := &mockSessionParticipantsStatusService{getFn: func(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error) {
		gotAuthUserID = authUserID
		gotSessionInstanceID = sessionInstanceID
		return participantsStatusDataFor(), nil
	}}
	r := participantsStatusRouter(svc, 7)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/session-instances/88/participants-status", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, int64(7), gotAuthUserID)
	assert.Equal(t, int64(88), gotSessionInstanceID)
	assert.JSONEq(t, `{
		"data": {
			"session_instance_id": 88,
			"team_id": 45,
			"group_id": 67,
			"participants": [
				{
					"athlete_user_id": 1001,
					"runner_session": {
						"id": 9001,
						"session_instance_id": 88,
						"athlete_user_id": 1001,
						"status": "wip",
						"start_date": "2026-11-30T18:00:00Z",
						"end_date": null,
						"competition_id": null
					}
				},
				{"athlete_user_id": 1002, "runner_session": null}
			],
			"feedback": [
				{
					"id": 7001,
					"assigned_session_id": 88,
					"assigned_exercise_id": 55,
					"athlete_user_id": 1001,
					"set_number": 1,
					"completion_status": "completed",
					"updated_at": "2026-11-30T18:04:00Z",
					"ended_at": "2026-11-30T18:03:00Z"
				}
			]
		}
	}`, rec.Body.String())
}

func TestSessionParticipantsStatusController_TrainerGetsParticipants(t *testing.T) {
	var gotAuthUserID, gotSessionInstanceID int64
	svc := &mockSessionParticipantsStatusService{getFn: func(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error) {
		gotAuthUserID = authUserID
		gotSessionInstanceID = sessionInstanceID
		return &runnersession.ParticipantsStatusData{
			SessionInstanceID: sessionInstanceID,
			TeamID:            45,
			GroupID:           67,
			Participants:      []runnersession.ParticipantStatus{},
			Feedback:          []runnersession.ParticipantFeedback{},
		}, nil
	}}
	r := participantsStatusRouter(svc, 42)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/session-instances/91/participants-status", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, int64(42), gotAuthUserID)
	assert.Equal(t, int64(91), gotSessionInstanceID)
	assert.JSONEq(t, `{
		"data": {
			"session_instance_id": 91,
			"team_id": 45,
			"group_id": 67,
			"participants": [],
			"feedback": []
		}
	}`, rec.Body.String())
}

func TestSessionParticipantsStatusController_InvalidID(t *testing.T) {
	for _, raw := range []string{"abc", "0", "-3"} {
		called := false
		svc := &mockSessionParticipantsStatusService{getFn: func(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error) {
			called = true
			return participantsStatusDataFor(), nil
		}}
		r := participantsStatusRouter(svc, 7)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/session-instances/"+raw+"/participants-status", nil))

		assert.Equal(t, http.StatusBadRequest, rec.Code, "id=%s", raw)
		assert.False(t, called, "id inválido no debe llegar al servicio")
		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "Bad request", body["code"], "id=%s", raw)
	}
}

func TestSessionParticipantsStatusController_Forbidden(t *testing.T) {
	svc := &mockSessionParticipantsStatusService{getFn: func(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error) {
		return nil, services.ErrParticipantsForbidden
	}}
	r := participantsStatusRouter(svc, 7)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/session-instances/88/participants-status", nil))

	require.Equal(t, http.StatusForbidden, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "Forbidden", body["code"])
	assert.Equal(t, services.ErrParticipantsForbidden.Error(), body["message"])
}

func TestSessionParticipantsStatusController_NotFound(t *testing.T) {
	svc := &mockSessionParticipantsStatusService{getFn: func(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error) {
		return nil, services.ErrParticipantsNotFound
	}}
	r := participantsStatusRouter(svc, 7)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/session-instances/88/participants-status", nil))

	require.Equal(t, http.StatusNotFound, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "Not Found", body["code"])
	assert.Equal(t, services.ErrParticipantsNotFound.Error(), body["message"])
}

func TestSessionParticipantsStatusController_InternalErrorHidesDetail(t *testing.T) {
	svc := &mockSessionParticipantsStatusService{getFn: func(ctx *gin.Context, authUserID, sessionInstanceID int64) (*runnersession.ParticipantsStatusData, error) {
		return nil, assert.AnError
	}}
	r := participantsStatusRouter(svc, 7)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/session-instances/88/participants-status", nil))

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "Internal Server Error", body["code"])
	assert.Equal(t, "error interno", body["message"])
	assert.NotContains(t, rec.Body.String(), assert.AnError.Error())
}

func TestSessionParticipantsStatusController_Unauthorized(t *testing.T) {
	r := participantsStatusRouter(&mockSessionParticipantsStatusService{}, 0)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/session-instances/88/participants-status", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
