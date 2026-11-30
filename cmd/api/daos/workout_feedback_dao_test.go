package daos

import (
	"testing"
	"time"

	"github.com/jackc/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestNewWorkoutFeedbackDao(t *testing.T) {
	dao := NewWorkoutFeedbackDao(&gorm.DB{})
	assert.NotNil(t, dao)
}

func TestWorkoutFeedbackDao_ImplementsInterface(t *testing.T) {
	dao := NewWorkoutFeedbackDao(&gorm.DB{})
	var iface WorkoutFeedbackDAOInterface = dao
	_ = iface
}

// testFeedback crea y guarda un feedback válido directo por GORM (bypass del DAO).
// MediaURLs siempre seteada (nil → Null) porque un pgtype.TextArray undefined
// fallaría al codificar.
func testFeedback(t *testing.T, db *gorm.DB, athleteID, ownerID, sessionID, exerciseID int64, teamID *int64, setNumber int) *dbs.WorkoutFeedback {
	var media pgtype.TextArray
	require.NoError(t, media.Set([]string{"https://media.foo/a.jpg"}))
	feedback := &dbs.WorkoutFeedback{
		TeamID:              teamID,
		AssignedSessionID:   sessionID,
		AssignedExerciseID:  exerciseID,
		AthleteUserID:       athleteID,
		FeedbackOwnerUserID: ownerID,
		ReportSource:        "corredor",
		SessionDate:         time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		SetNumber:           setNumber,
		MediaURLs:           media,
	}
	require.NoError(t, db.Create(feedback).Error)
	return feedback
}

func TestWorkoutFeedbackDao_Create_Success(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	feedback := &dbs.WorkoutFeedback{
		AssignedSessionID:   1,
		AssignedExerciseID:  1,
		AthleteUserID:       1,
		FeedbackOwnerUserID: 1,
		ReportSource:        "corredor",
		SessionDate:         time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
	}
	var media pgtype.TextArray
	require.NoError(t, media.Set([]string{"https://media.foo/a.jpg"}))
	feedback.MediaURLs = media

	err := dao.Create(nil, feedback)

	require.NoError(t, err)
	assert.NotZero(t, feedback.ID)
}

func TestWorkoutFeedbackDao_Create_DuplicateActiveSet(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	var media pgtype.TextArray
	require.NoError(t, media.Set(nil))

	base := &dbs.WorkoutFeedback{
		AssignedSessionID:   1,
		AssignedExerciseID:  1,
		AthleteUserID:       1,
		FeedbackOwnerUserID: 1,
		ReportSource:        "corredor",
		SessionDate:         time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		MediaURLs:           media,
	}
	require.NoError(t, dao.Create(nil, base))

	// ID se reinicia a 0: el duplicado debe chocar contra el índice único parcial
	// (mismo set activo), no contra la primary key.
	dup := *base
	dup.ID = 0
	err := dao.Create(nil, &dup)

	require.ErrorIs(t, err, ErrWorkoutFeedbackDuplicate)
}

func TestWorkoutFeedbackDao_Create_AfterSoftDeleteAllowed(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	var media pgtype.TextArray
	require.NoError(t, media.Set(nil))

	base := &dbs.WorkoutFeedback{
		AssignedSessionID:   1,
		AssignedExerciseID:  1,
		AthleteUserID:       1,
		FeedbackOwnerUserID: 1,
		ReportSource:        "corredor",
		SessionDate:         time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		MediaURLs:           media,
	}
	require.NoError(t, dao.Create(nil, base))
	require.NoError(t, dao.SoftDelete(nil, base.ID))

	// El set original queda soft-deleteado (deleted_at NOT NULL) → el índice único
	// parcial (WHERE deleted_at IS NULL) ya no lo ocupa y recrear el set es válido.
	// ID a 0: el insert debe generar una primary key nueva, no tocar la original.
	again := *base
	again.ID = 0
	err := dao.Create(nil, &again)

	require.NoError(t, err)
	assert.NotZero(t, again.ID)
}

func TestWorkoutFeedbackDao_MediaURLs_RoundTrip(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	var media pgtype.TextArray
	require.NoError(t, media.Set([]string{"https://media.foo/a.jpg", "https://media.foo/b.jpg"}))
	feedback := &dbs.WorkoutFeedback{
		AssignedSessionID:   1,
		AssignedExerciseID:  1,
		AthleteUserID:       1,
		FeedbackOwnerUserID: 1,
		ReportSource:        "corredor",
		SessionDate:         time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		MediaURLs:           media,
	}
	require.NoError(t, dao.Create(nil, feedback))

	got, err := dao.GetByID(nil, feedback.ID)

	require.NoError(t, err)
	var urls []string
	for _, e := range got.MediaURLs.Elements {
		if e.Status == pgtype.Present {
			urls = append(urls, e.String)
		}
	}
	assert.Equal(t, []string{"https://media.foo/a.jpg", "https://media.foo/b.jpg"}, urls)
}

func TestWorkoutFeedbackDao_GetByID_Found(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	got, err := dao.GetByID(nil, feedback.ID)

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, feedback.ID, got.ID)
	assert.Equal(t, int64(1), got.AthleteUserID)
}

func TestWorkoutFeedbackDao_GetByID_NotFound(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	_, err := dao.GetByID(nil, 999999)

	require.ErrorIs(t, err, ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackDao_GetByID_SoftDeleted(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)
	require.NoError(t, dao.SoftDelete(nil, feedback.ID))

	_, err := dao.GetByID(nil, feedback.ID)

	require.ErrorIs(t, err, ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackDao_Update_Partial(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	weight := 80.5
	reps := 12
	updated, err := dao.Update(nil, feedback.ID, map[string]interface{}{"weight_kg": weight, "reps": reps})

	require.NoError(t, err)
	require.NotNil(t, updated)
	assert.Equal(t, 80.5, *updated.WeightKg)
	assert.Equal(t, 12, *updated.Reps)
	// Campos no actualizados se conservan
	assert.Equal(t, feedback.ReportSource, updated.ReportSource)
}

func TestWorkoutFeedbackDao_Update_NotFound(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	_, err := dao.Update(nil, 999999, map[string]interface{}{"weight_kg": 80.5})

	require.ErrorIs(t, err, ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackDao_SoftDelete(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	err := dao.SoftDelete(nil, feedback.ID)

	require.NoError(t, err)
}

func TestWorkoutFeedbackDao_SoftDelete_NotFound(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	err := dao.SoftDelete(nil, 999999)

	require.ErrorIs(t, err, ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackDao_Search_SelfScope(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	testFeedback(t, db, 1, 1, 1, 1, nil, 0) // atleta y owner = 1
	testFeedback(t, db, 2, 2, 1, 1, nil, 0) // atleta y owner = 2
	testFeedback(t, db, 3, 1, 1, 1, nil, 0) // atleta 3, reportado por 1

	self := int64(1)
	feedbacks, err := dao.Search(nil, WorkoutFeedbackSearchFilters{SelfUserID: &self})

	require.NoError(t, err)
	require.Len(t, feedbacks, 2) // id de atleta 1 + reportado por owner 1
}

func TestWorkoutFeedbackDao_Search_FilterByTeam(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	owner := persistUser(db, "fb-team-owner@test.com", "31000001")
	team := testTeam(db, "fb_team_search", owner.ID)
	teamID := team.ID
	other := int64(999)

	testFeedback(t, db, 1, 1, 1, 1, &teamID, 0)
	testFeedback(t, db, 2, 2, 1, 1, &other, 0)

	feedbacks, err := dao.Search(nil, WorkoutFeedbackSearchFilters{TeamID: &teamID})

	require.NoError(t, err)
	require.Len(t, feedbacks, 1)
	assert.Equal(t, teamID, *feedbacks[0].TeamID)
}

func TestWorkoutFeedbackDao_Search_FilterByAthlete(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	testFeedback(t, db, 1, 1, 1, 1, nil, 0)
	testFeedback(t, db, 2, 2, 1, 1, nil, 0)

	athlete := int64(2)
	feedbacks, err := dao.Search(nil, WorkoutFeedbackSearchFilters{AthleteUserID: &athlete})

	require.NoError(t, err)
	require.Len(t, feedbacks, 1)
	assert.Equal(t, int64(2), feedbacks[0].AthleteUserID)
}

func TestWorkoutFeedbackDao_Search_CombinedFilters(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	testFeedback(t, db, 1, 1, 1, 1, nil, 0) // session 1 exercise 1, set 0
	testFeedback(t, db, 1, 1, 1, 1, nil, 1) // session 1 exercise 1, set 1
	testFeedback(t, db, 1, 1, 1, 2, nil, 0) // session 1 exercise 2
	testFeedback(t, db, 1, 1, 2, 1, nil, 0) // session 2 exercise 1

	session := int64(1)
	exercise := int64(1)
	set := 0
	feedbacks, err := dao.Search(nil, WorkoutFeedbackSearchFilters{
		AthleteUserID:      &[]int64{1}[0],
		AssignedSessionID:  &session,
		AssignedExerciseID: &exercise,
	})

	require.NoError(t, err)
	require.Len(t, feedbacks, 2)
	for _, fb := range feedbacks {
		assert.Equal(t, int64(1), fb.AssignedSessionID)
		assert.Equal(t, int64(1), fb.AssignedExerciseID)
	}
	_ = set
}

func TestWorkoutFeedbackDao_Search_DateRange(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	jan := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	feb := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)

	var media pgtype.TextArray
	require.NoError(t, media.Set(nil))
	base := dbs.WorkoutFeedback{
		AssignedSessionID:   1,
		AssignedExerciseID:  1,
		AthleteUserID:       1,
		FeedbackOwnerUserID: 1,
		ReportSource:        "corredor",
		MediaURLs:           media,
	}
	for date, sessionID := range map[time.Time]int64{jan: 1, feb: 2} {
		fb := base
		fb.SessionDate = date
		fb.AssignedSessionID = sessionID
		require.NoError(t, db.Create(&fb).Error)
	}

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	feedbacks, err := dao.Search(nil, WorkoutFeedbackSearchFilters{SessionDateFrom: &from, SessionDateTo: &to})

	require.NoError(t, err)
	require.Len(t, feedbacks, 1)
	assert.Equal(t, int64(1), feedbacks[0].AssignedSessionID)
}

func TestWorkoutFeedbackDao_Search_ExcludesSoftDeleted(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)
	require.NoError(t, dao.SoftDelete(nil, feedback.ID))

	self := int64(1)
	feedbacks, err := dao.Search(nil, WorkoutFeedbackSearchFilters{SelfUserID: &self})

	require.NoError(t, err)
	assert.Empty(t, feedbacks)
}

func TestWorkoutFeedbackDao_RPE_CheckDB(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	var media pgtype.TextArray
	require.NoError(t, media.Set(nil))
	rpe := int16(15)
	feedback := &dbs.WorkoutFeedback{
		AssignedSessionID:   1,
		AssignedExerciseID:  1,
		AthleteUserID:       1,
		FeedbackOwnerUserID: 1,
		ReportSource:        "corredor",
		SessionDate:         time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		MediaURLs:           media,
		RPE:                 &rpe,
	}

	err := dao.Create(nil, feedback)

	require.Error(t, err) // el CHECK de la DB rechaza rpe fuera de 1..10
}

func TestWorkoutFeedbackDao_CreatePoints_BulkAndList(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	points := []dbs.WorkoutFeedbackPoint{
		{FeedbackID: feedback.ID, SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 0, Latitude: -34.6, Longitude: -58.4, RecordedAt: time.Date(2026, 9, 24, 14, 0, 0, 0, time.UTC)},
		{FeedbackID: feedback.ID, SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 1, Latitude: -34.61, Longitude: -58.41, RecordedAt: time.Date(2026, 9, 24, 14, 0, 1, 0, time.UTC)},
		{FeedbackID: feedback.ID, SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 2, Latitude: -34.62, Longitude: -58.42, RecordedAt: time.Date(2026, 9, 24, 14, 0, 2, 0, time.UTC)},
	}

	created, err := dao.BulkCreatePoints(nil, feedback.ID, points)

	require.NoError(t, err)
	assert.Equal(t, int64(3), created)

	got, err := dao.GetPointsByFeedback(nil, feedback.ID)

	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, 0, got[0].Order)
	assert.Equal(t, 1, got[1].Order)
	assert.Equal(t, 2, got[2].Order)
	assert.Equal(t, feedback.ID, got[0].FeedbackID)
}

func TestWorkoutFeedbackDao_CreatePoints_IdempotentRetry(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	points := []dbs.WorkoutFeedbackPoint{
		{FeedbackID: feedback.ID, SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 0, Latitude: -34.6, Longitude: -58.4, RecordedAt: time.Date(2026, 9, 24, 14, 0, 0, 0, time.UTC)},
		{FeedbackID: feedback.ID, SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 1, Latitude: -34.61, Longitude: -58.41, RecordedAt: time.Date(2026, 9, 24, 14, 0, 1, 0, time.UTC)},
	}

	// El caller real (service) arma un slice nuevo desde el request en cada POST,
	// siempre con ID en 0. Este test reusa el mismo slice, así que hay que
	// reiniciar la primary key entre intentos: GORM la escribe atrás del primer
	// insert, y con un ID ya seteado su camino ScanOnConflictDoNothing toma el
	// elemento por "fila saltada" y created sale distinto del real (mismo
	// criterio que el dup.ID = 0 del feedback más arriba).
	resetIDs := func() {
		for i := range points {
			points[i].ID = 0
		}
	}

	created1, err := dao.BulkCreatePoints(nil, feedback.ID, points)
	require.NoError(t, err)
	assert.Equal(t, int64(2), created1)

	// Reintento del MISMO bulk: el índice único uq_feedback_point_order +
	// ON CONFLICT DO NOTHING deja todo como skipped, sin error ni duplicados.
	resetIDs()
	created2, err := dao.BulkCreatePoints(nil, feedback.ID, points)

	require.NoError(t, err)
	assert.Equal(t, int64(0), created2)

	// Mezcla: un punto nuevo (order 2) y un reintento (order 0) → solo 1 crea.
	points = append(points, dbs.WorkoutFeedbackPoint{
		FeedbackID: feedback.ID, SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 2, Latitude: -34.62, Longitude: -58.42, RecordedAt: time.Date(2026, 9, 24, 14, 0, 2, 0, time.UTC),
	})
	resetIDs()
	created3, err := dao.BulkCreatePoints(nil, feedback.ID, points)

	require.NoError(t, err)
	assert.Equal(t, int64(1), created3)

	got, err := dao.GetPointsByFeedback(nil, feedback.ID)
	require.NoError(t, err)
	require.Len(t, got, 3)
}

func TestWorkoutFeedbackDao_GetPointsByFeedback_NoPoints(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	got, err := dao.GetPointsByFeedback(nil, feedback.ID)

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestWorkoutFeedbackDao_GetPointsByFeedback_OtherSetsIsolated(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	feedbackA := testFeedback(t, db, 1, 1, 1, 1, nil, 0)
	feedbackB := testFeedback(t, db, 1, 1, 1, 1, nil, 1)

	points := []dbs.WorkoutFeedbackPoint{
		{FeedbackID: feedbackA.ID, SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 0, Latitude: -34.6, Longitude: -58.4, RecordedAt: time.Date(2026, 9, 24, 14, 0, 0, 0, time.UTC)},
	}
	_, err := dao.BulkCreatePoints(nil, feedbackA.ID, points)
	require.NoError(t, err)

	gotB, err := dao.GetPointsByFeedback(nil, feedbackB.ID)

	require.NoError(t, err)
	assert.Empty(t, gotB)
}

func TestWorkoutFeedbackDao_GetBySession_OrderAndFilter(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	// Sesión 1: ejercicio 1 (sets 0,1), ejercicio 2 (set 0) → orden esperado
	// (assigned_exercise_id, set_number, id).
	testFeedback(t, db, 1, 1, 1, 1, nil, 0) // ex 1, set 0
	testFeedback(t, db, 1, 1, 1, 1, nil, 1) // ex 1, set 1
	testFeedback(t, db, 1, 1, 1, 2, nil, 0) // ex 2, set 0
	// Sesión 2 (aislada por assigned_session_id) y otro atleta en la sesión 1:
	// con athleteUserID nil NO se filtra por atleta, así que el feedback del
	// atleta 2 también entra — el filtro por atleta lo cubre el test siguiente.
	testFeedback(t, db, 1, 1, 2, 1, nil, 0)
	testFeedback(t, db, 2, 2, 1, 1, nil, 0)

	feedbacks, err := dao.GetBySession(nil, 1, nil)

	require.NoError(t, err)
	require.Len(t, feedbacks, 4)
	// ex 1 / set 0 del atleta 1, luego el del atleta 2 (mismo set, id mayor),
	// después ex 1 / set 1 y al final ex 2 / set 0.
	assert.Equal(t, int64(1), feedbacks[0].AssignedExerciseID)
	assert.Equal(t, 0, feedbacks[0].SetNumber)
	assert.Equal(t, int64(1), feedbacks[0].AthleteUserID)
	assert.Equal(t, int64(1), feedbacks[1].AssignedExerciseID)
	assert.Equal(t, 0, feedbacks[1].SetNumber)
	assert.Equal(t, int64(2), feedbacks[1].AthleteUserID)
	assert.Equal(t, int64(1), feedbacks[2].AssignedExerciseID)
	assert.Equal(t, 1, feedbacks[2].SetNumber)
	assert.Equal(t, int64(2), feedbacks[3].AssignedExerciseID)
	assert.Equal(t, 0, feedbacks[3].SetNumber)
}

func TestWorkoutFeedbackDao_GetBySession_FilterByAthlete(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	testFeedback(t, db, 1, 1, 1, 1, nil, 0) // atleta 1
	testFeedback(t, db, 2, 2, 1, 1, nil, 0) // atleta 2, misma sesión

	athlete := int64(2)
	feedbacks, err := dao.GetBySession(nil, 1, &athlete)

	require.NoError(t, err)
	require.Len(t, feedbacks, 1)
	assert.Equal(t, int64(2), feedbacks[0].AthleteUserID)
}

func TestWorkoutFeedbackDao_GetBySession_ExcludesSoftDeleted(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	keep := testFeedback(t, db, 1, 1, 1, 1, nil, 0)
	removed := testFeedback(t, db, 1, 1, 1, 1, nil, 1)
	require.NoError(t, dao.SoftDelete(nil, removed.ID))

	feedbacks, err := dao.GetBySession(nil, 1, nil)

	require.NoError(t, err)
	require.Len(t, feedbacks, 1)
	assert.Equal(t, keep.ID, feedbacks[0].ID)
}

func TestWorkoutFeedbackDao_GetBySession_EmptyIsEmpty(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	feedbacks, err := dao.GetBySession(nil, 999999, nil)

	require.NoError(t, err)
	assert.Empty(t, feedbacks)
}
func TestWorkoutFeedbackDao_Update_DBError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("update", 1))
	dao := NewWorkoutFeedbackDao(failing)

	_, err := dao.Update(nil, 1, map[string]interface{}{"weight_kg": 80.5})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error updating workout feedback")
	assert.NotErrorIs(t, err, ErrWorkoutFeedbackNotFound)
}

func TestWorkoutFeedbackDao_SoftDelete_DBError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("update", 1))
	dao := NewWorkoutFeedbackDao(failing)

	err := dao.SoftDelete(nil, 1)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error soft-deleting workout feedback")
}

// Update devuelve la fila completa vía UPDATE ... RETURNING: una sola query y
// el mismo shape que el GetByID posterior que se eliminó.
func TestWorkoutFeedbackDao_Update_ReturnsFullRowWithoutReread(t *testing.T) {
	db := testutils.SetupTestDB(t)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	var media pgtype.TextArray
	require.NoError(t, media.Set([]string{"https://media.foo/b.jpg"}))
	annotations := "post-serie"

	counting, counter := countingDB(db)
	countingDao := NewWorkoutFeedbackDao(counting)

	updated, err := countingDao.Update(nil, feedback.ID, map[string]interface{}{
		"weight_kg": 80.5, "annotations": annotations, "media_urls": media,
	})

	require.NoError(t, err)
	require.NotNil(t, updated)
	assert.Equal(t, int64(1), *counter, "UPDATE ... RETURNING no relee con GetByID")
	assert.Equal(t, feedback.ID, updated.ID)
	assert.Equal(t, 80.5, *updated.WeightKg)
	require.NotNil(t, updated.Annotations)
	assert.Equal(t, annotations, *updated.Annotations)
	assert.Equal(t, feedback.ReportSource, updated.ReportSource)
	var urls []string
	for _, e := range updated.MediaURLs.Elements {
		if e.Status == pgtype.Present {
			urls = append(urls, e.String)
		}
	}
	assert.Equal(t, []string{"https://media.foo/b.jpg"}, urls)
	assert.False(t, updated.UpdatedAt.Before(feedback.UpdatedAt))
}

// GetBySession ya es batch: 1 lectura de feedbacks + 1 COUNT agrupado, sin
// escalar con la cantidad de filas, y llena PointsCount por serie.
func TestWorkoutFeedbackDao_GetBySession_PointsCountBatch(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	withPoints := testFeedback(t, db, 1, 1, 1, 1, nil, 0)
	noPoints := testFeedback(t, db, 1, 1, 1, 1, nil, 1)
	otherExercise := testFeedback(t, db, 1, 1, 1, 2, nil, 0)

	_, err := dao.BulkCreatePoints(nil, withPoints.ID, []dbs.WorkoutFeedbackPoint{
		{SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 0, Latitude: -34.6, Longitude: -58.4, RecordedAt: time.Date(2026, 9, 24, 14, 0, 0, 0, time.UTC)},
		{SessionInstanceID: 3, ExerciseInstanceID: 4, Order: 1, Latitude: -34.61, Longitude: -58.41, RecordedAt: time.Date(2026, 9, 24, 14, 0, 1, 0, time.UTC)},
	})
	require.NoError(t, err)
	_, err = dao.BulkCreatePoints(nil, otherExercise.ID, []dbs.WorkoutFeedbackPoint{
		{SessionInstanceID: 3, ExerciseInstanceID: 5, Order: 0, Latitude: -34.62, Longitude: -58.42, RecordedAt: time.Date(2026, 9, 24, 14, 0, 2, 0, time.UTC)},
	})
	require.NoError(t, err)

	counting, counter := countingDB(db)
	countingDao := NewWorkoutFeedbackDao(counting)
	feedbacks, err := countingDao.GetBySession(nil, 1, nil)

	require.NoError(t, err)
	require.Len(t, feedbacks, 3)
	assert.Equal(t, int64(2), *counter, "feedbacks + COUNT: 2 queries constantes")
	counts := map[int64]int64{}
	for _, fb := range feedbacks {
		counts[fb.ID] = fb.PointsCount
	}
	assert.Equal(t, int64(2), counts[withPoints.ID])
	assert.Equal(t, int64(0), counts[noPoints.ID])
	assert.Equal(t, int64(1), counts[otherExercise.ID])
}

// BulkCreatePoints inserta todo el recorrido en una sola sentencia, sin N+1 por
// punto (la idempotencia la resuelve ON CONFLICT).
func TestWorkoutFeedbackDao_CreatePoints_SingleStatement(t *testing.T) {
	db := testutils.SetupTestDB(t)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	points := make([]dbs.WorkoutFeedbackPoint, 0, 40)
	for i := 0; i < 40; i++ {
		points = append(points, dbs.WorkoutFeedbackPoint{
			SessionInstanceID: 3, ExerciseInstanceID: 4, Order: i,
			Latitude: -34.6, Longitude: -58.4,
			RecordedAt: time.Date(2026, 9, 24, 14, 0, i, 0, time.UTC),
		})
	}

	counting, counter := countingDB(db)
	countingDao := NewWorkoutFeedbackDao(counting)
	created, err := countingDao.BulkCreatePoints(nil, feedback.ID, points)

	require.NoError(t, err)
	assert.Equal(t, int64(40), created)
	assert.Equal(t, int64(1), *counter, "un INSERT batch, no uno por punto")
}

// countingTxConnPool agrega TxCommitter al contador existente para que
// Transaction use el camino de savepoints del handle de test y siga contando.
type countingTxConnPool struct {
	*countingConnPool
}

func (p *countingTxConnPool) Commit() error {
	if c, ok := p.underlying.(gorm.TxCommitter); ok {
		return c.Commit()
	}
	return gorm.ErrInvalidTransaction
}

func (p *countingTxConnPool) Rollback() error {
	if c, ok := p.underlying.(gorm.TxCommitter); ok {
		return c.Rollback()
	}
	return gorm.ErrInvalidTransaction
}

func recomputeCountingDB(db *gorm.DB) (*gorm.DB, *int64) {
	pool := &countingTxConnPool{countingConnPool: &countingConnPool{underlying: db.Statement.ConnPool}}
	sess := db.Session(&gorm.Session{Context: db.Statement.Context, NewDB: true})
	sess.Statement.ConnPool = pool
	return sess, &pool.queries
}

// El service usa BulkCreatePointsRecompute: INSERT + recompute no escalan con
// la cantidad de puntos (mismo número de queries para 1 y para 40).
func TestWorkoutFeedbackDao_CreatePointsRecompute_QueryCountConstant(t *testing.T) {
	db := testutils.SetupTestDB(t)
	feedback := testFeedback(t, db, 1, 1, 1, 1, nil, 0)

	buildPoints := func(count, offset int) []dbs.WorkoutFeedbackPoint {
		points := make([]dbs.WorkoutFeedbackPoint, 0, count)
		for i := 0; i < count; i++ {
			points = append(points, dbs.WorkoutFeedbackPoint{
				SessionInstanceID: 3, ExerciseInstanceID: 4, Order: offset + i,
				Latitude: -34.6, Longitude: -58.4,
				RecordedAt: time.Date(2026, 9, 24, 14, 0, offset+i, 0, time.UTC),
			})
		}
		return points
	}

	countingOne, counterOne := recomputeCountingDB(db)
	created, err := NewWorkoutFeedbackDao(countingOne).BulkCreatePointsRecompute(nil, feedback.ID, buildPoints(1, 0))
	require.NoError(t, err)
	require.Equal(t, int64(1), created)
	onePointQueries := *counterOne

	countingMany, counterMany := recomputeCountingDB(db)
	created, err = NewWorkoutFeedbackDao(countingMany).BulkCreatePointsRecompute(nil, feedback.ID, buildPoints(40, 1))
	require.NoError(t, err)
	require.Equal(t, int64(40), created)
	manyPointQueries := *counterMany

	assert.Equal(t, onePointQueries, manyPointQueries, "el bulk no escala con la cantidad de puntos")
	assert.GreaterOrEqual(t, onePointQueries, int64(4), "INSERT + SELECT feedback + SELECT points + UPDATE")
}

func TestWorkoutFeedbackDao_FindMinimalBySession(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)
	ended := time.Date(2026, 11, 30, 18, 3, 0, 0, time.UTC)

	second := testFeedback(t, db, 1002, 1002, 123, 55, nil, 1)
	dropped := testFeedback(t, db, 1001, 1001, 123, 54, nil, 2)
	first := testFeedback(t, db, 1001, 1001, 123, 55, nil, 1)
	_ = testFeedback(t, db, 1001, 1001, 999, 55, nil, 1) // otra sesión
	require.NoError(t, dao.SoftDelete(nil, dropped.ID))

	require.NoError(t, db.Model(&dbs.WorkoutFeedback{}).Where("id = ?", second.ID).
		Updates(map[string]interface{}{"completion_status": "completed", "ended_at": ended}).Error)

	rows, err := dao.FindMinimalBySession(nil, 123)

	require.NoError(t, err)
	require.Len(t, rows, 2, "excluye soft-deleted y otras sesiones")
	assert.Equal(t, first.ID, rows[0].ID)
	assert.Equal(t, int64(123), rows[0].AssignedSessionID)
	assert.Equal(t, int64(55), rows[0].AssignedExerciseID)
	assert.Equal(t, int64(1001), rows[0].AthleteUserID)
	assert.Equal(t, 1, rows[0].SetNumber)
	assert.Equal(t, second.ID, rows[1].ID, "orden por atleta")
	require.NotNil(t, rows[1].CompletionStatus)
	assert.Equal(t, "completed", *rows[1].CompletionStatus)
	require.NotNil(t, rows[1].EndedAt)
	assert.True(t, ended.Equal(*rows[1].EndedAt))
	assert.False(t, rows[1].UpdatedAt.IsZero())
}

func TestWorkoutFeedbackDao_FindMinimalBySession_ZeroRows(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewWorkoutFeedbackDao(db)

	rows, err := dao.FindMinimalBySession(nil, 999999)

	require.NoError(t, err)
	assert.Empty(t, rows)
}
