package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/competition"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/runnersession"
	"simple-arq-golang/cmd/api/domains/workoutfeedback"
	"simple-arq-golang/cmd/api/testutils"
)

type recordFixture struct {
	db        *gorm.DB
	owner     *dbs.User
	athlete   *dbs.User
	team      *dbs.Team
	exercises []int64
}

func newRecordFixture(t *testing.T) *recordFixture {
	db := testutils.SetupTestDB(t)
	f := &recordFixture{db: db}
	user := func(surname, email, dni string) *dbs.User {
		u := &dbs.User{Name: "Record", Surname: surname, Email: email, DNI: dni, BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
		require.NoError(t, db.Create(u).Error)
		return u
	}
	f.owner = user("Owner", "record-owner@test.com", "79100001")
	f.athlete = user("Athlete", "record-athlete@test.com", "79100002")
	f.team = &dbs.Team{Name: "equipo_record", MaxMembers: 20, OwnerID: f.owner.ID}
	require.NoError(t, db.Create(f.team).Error)
	require.NoError(t, db.Create(&dbs.TeamUser{TeamID: f.team.ID, UserID: f.athlete.ID, RoleInTeam: "corredor", AssignmentDate: time.Now()}).Error)
	group := &dbs.Group{Name: "grupo_record", TeamID: f.team.ID}
	require.NoError(t, db.Create(group).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: group.ID, UserID: f.athlete.ID, DateStart: time.Now().AddDate(0, 0, -1)}).Error)
	for _, name := range []string{"Pasadas", "Vuelta a la calma"} {
		e := &dbs.ExerciseInstance{Name: name, Kind: "velocidad_distancia"}
		require.NoError(t, db.Create(e).Error)
		f.exercises = append(f.exercises, e.ID)
	}
	return f
}

// session crea una sesión asincrónica del grupo con los dos ejercicios.
func (f *recordFixture) session(t *testing.T) int64 {
	var group dbs.Group
	require.NoError(t, f.db.Where("team_id = ?", f.team.ID).First(&group).Error)
	instance := &dbs.SessionInstance{Name: "Sesión asincrónica"}
	require.NoError(t, f.db.Create(instance).Error)
	for _, id := range f.exercises {
		require.NoError(t, f.db.Create(&dbs.SessionExerciseInstance{SessionInstanceID: instance.ID, ExerciseInstanceID: id, Role: "main", RepeatCount: 2}).Error)
	}
	require.NoError(t, f.db.Create(&dbs.GroupAssignment{
		GroupID: group.ID, Date: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC), Kind: "training", SessionInstanceID: &instance.ID, Position: 1,
	}).Error)
	return instance.ID
}

func (f *recordFixture) service() SessionRecordServiceInterface {
	return NewSessionRecordService(daos.NewRunnerSessionDao(f.db), daos.NewSessionInstanceDao(f.db), daos.NewSessionRecordDao(f.db), nil, daos.NewCompetitionDao(f.db))
}

func (f *recordFixture) request() runnersession.RecordSessionRequest {
	start := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	completed, skipped := "completed", "skipped"
	duration, distance := int64(240000), 1000.0
	points := func(from time.Time) []runnersession.RecordPoint {
		var out []runnersession.RecordPoint
		for i := 0; i < 5; i++ {
			out = append(out, runnersession.RecordPoint{Order: i, Latitude: -31.42 + float64(i*i)*0.0001, Longitude: -64.18, RecordedAt: from.Add(time.Duration(i) * 3 * time.Second)})
		}
		return out
	}
	set := func(exercise int64, number int, from time.Time) runnersession.RecordSet {
		end := from.Add(4 * time.Minute)
		return runnersession.RecordSet{ExerciseInstanceID: exercise, SetNumber: number, CompletionStatus: &completed, StartedAt: &from, EndedAt: &end, DurationMs: &duration, ActiveDurationMs: &duration, DistanceMeters: &distance, Points: points(from)}
	}
	return runnersession.RecordSessionRequest{
		StartDate: start, Status: "finished", ReportSource: "corredor", SessionDate: "2026-01-15",
		Sets: []runnersession.RecordSet{
			set(f.exercises[0], 1, start), set(f.exercises[0], 2, start.Add(6*time.Minute)),
			{ExerciseInstanceID: f.exercises[1], SetNumber: 1, CompletionStatus: &skipped},
		},
	}
}

type storedSet struct {
	TeamID             int64
	AssignedExerciseID int64
	SetNumber          int
	CompletionStatus   string
	DurationMs         *int64
	ActiveDurationMs   *int64
	DistanceMeters     *float64
	StartedAt          *time.Time
	EndedAt            *time.Time
	ReportSource       string
	SessionDate        time.Time
	PaceSecPerKM       *float64 `gorm:"column:pace_sec_per_km"`
	PeakSpeedKPH       *float64 `gorm:"column:peak_speed_kph"`
	Points             int
}

func (f *recordFixture) stored(t *testing.T, sessionID int64) []storedSet {
	var rows []storedSet
	require.NoError(t, f.db.Raw(`SELECT wf.*, (SELECT count(*) FROM workout_feedback_points p
		WHERE p.feedback_id = wf.id AND p.session_instance_id = wf.assigned_session_id AND p.exercise_instance_id = wf.assigned_exercise_id) AS points
		FROM workout_feedback wf WHERE assigned_session_id = ? AND deleted_at IS NULL ORDER BY assigned_exercise_id, set_number`, sessionID).Scan(&rows).Error)
	return rows
}

// upload sube la misma sesión con los endpoints de siempre, hasta `sets` series.
func (f *recordFixture) upload(t *testing.T, sessionID int64, req runnersession.RecordSessionRequest, withPoints bool) {
	feedback := NewWorkoutFeedbackService(daos.NewWorkoutFeedbackDao(f.db), daos.NewSessionInstanceDao(f.db))
	for _, set := range req.Sets {
		created, err := feedback.Create(nil, f.athlete.ID, workoutfeedback.CreateFeedbackRequest{
			AssignedSessionID: sessionID, AssignedExerciseID: set.ExerciseInstanceID, ReportSource: req.ReportSource, SessionDate: req.SessionDate,
			SetNumber: set.SetNumber, StartedAt: set.StartedAt, EndedAt: set.EndedAt, DurationMs: set.DurationMs, ActiveDurationMs: set.ActiveDurationMs,
			DistanceMeters: set.DistanceMeters, CompletionStatus: set.CompletionStatus,
		})
		require.NoError(t, err)
		if !withPoints || len(set.Points) == 0 {
			continue
		}
		var points []workoutfeedback.PointInput
		for _, p := range set.Points {
			points = append(points, workoutfeedback.PointInput{Order: p.Order, SessionInstanceID: sessionID, ExerciseInstanceID: set.ExerciseInstanceID, Latitude: p.Latitude, Longitude: p.Longitude, RecordedAt: p.RecordedAt})
		}
		_, err = feedback.CreatePoints(nil, f.athlete.ID, created.ID, workoutfeedback.CreatePointsRequest{Points: points})
		require.NoError(t, err)
	}
}

func TestSessionRecord_SameAsSetBySet(t *testing.T) {
	f := newRecordFixture(t)
	bySet, whole := f.session(t), f.session(t)
	req := f.request()

	runner := NewRunnerSessionServiceWithAccess(daos.NewRunnerSessionDao(f.db), daos.NewSessionInstanceDao(f.db), nil)
	_, _, _, _, err := runner.Create(nil, f.athlete.ID, bySet, runnersession.CreateRunnerSessionRequest{StartDate: req.StartDate})
	require.NoError(t, err)
	f.upload(t, bySet, req, true)
	expected, err := runner.Finish(nil, f.athlete.ID, bySet, runnersession.RunnerStatusRequest{Status: "finished"})
	require.NoError(t, err)

	got, err := f.service().Record(nil, f.athlete.ID, whole, req)
	require.NoError(t, err)
	assert.True(t, got.StateCreated)
	assert.Equal(t, 3, got.Saved.SetsCreated)
	assert.Equal(t, 10, got.Saved.PointsCreated)
	assert.Equal(t, expected.Status, got.RunnerSession.Status)
	assert.True(t, expected.StartDate.Equal(got.RunnerSession.StartDate))
	assert.NotNil(t, got.RunnerSession.EndDate)

	want := f.stored(t, bySet)
	require.Len(t, want, 3)
	assert.NotNil(t, want[0].PeakSpeedKPH)
	assert.Equal(t, 5, want[0].Points)
	assert.Equal(t, want, f.stored(t, whole))
}

func TestSessionRecord_RetryCompletesWithoutDuplicating(t *testing.T) {
	f := newRecordFixture(t)
	reference, session := f.session(t), f.session(t)
	req := f.request()
	svc := f.service()
	_, err := svc.Record(nil, f.athlete.ID, reference, req)
	require.NoError(t, err)

	// El teléfono había subido la primera serie, pero no su recorrido.
	partial := req
	partial.Sets = req.Sets[:1]
	f.upload(t, session, partial, false)
	got, err := svc.Record(nil, f.athlete.ID, session, req)
	require.NoError(t, err)
	assert.Equal(t, 2, got.Saved.SetsCreated)
	assert.Equal(t, 10, got.Saved.PointsCreated)
	assert.Equal(t, f.stored(t, reference), f.stored(t, session))

	again, err := svc.Record(nil, f.athlete.ID, session, req)
	require.NoError(t, err)
	assert.False(t, again.StateCreated)
	assert.Zero(t, again.Saved.SetsCreated)
	assert.Zero(t, again.Saved.PointsCreated)
	assert.Equal(t, f.stored(t, reference), f.stored(t, session))
}

func TestSessionRecord_RejectsBeforeWriting(t *testing.T) {
	f := newRecordFixture(t)
	session := f.session(t)
	svc := f.service()

	cases := map[string]struct {
		caller int64
		change func(*runnersession.RecordSessionRequest)
		want   error
	}{
		"estado inválido":         {f.athlete.ID, func(r *runnersession.RecordSessionRequest) { r.Status = "wip" }, ErrRunnerSessionInvalid},
		"ejercicio ajeno":         {f.athlete.ID, func(r *runnersession.RecordSessionRequest) { r.Sets[2].ExerciseInstanceID = 999999 }, ErrRunnerSessionInvalid},
		"latitud imposible":       {f.athlete.ID, func(r *runnersession.RecordSessionRequest) { r.Sets[1].Points[0].Latitude = 91 }, ErrRunnerSessionInvalid},
		"fin antes del inicio":    {f.athlete.ID, func(r *runnersession.RecordSessionRequest) { r.Sets[0].EndedAt = &time.Time{} }, ErrWorkoutFeedbackInvalid},
		"a nombre de otra cuenta": {f.athlete.ID, func(r *runnersession.RecordSessionRequest) { r.AthleteUserID = &f.owner.ID }, ErrRunnerSessionForbidden},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := f.request()
			tc.change(&req)
			_, err := svc.Record(nil, tc.caller, session, req)
			assert.ErrorIs(t, err, tc.want)
			assert.Empty(t, f.stored(t, session))
			var states int64
			require.NoError(t, f.db.Model(&dbs.RunnerSession{}).Where("session_instance_id = ?", session).Count(&states).Error)
			assert.Zero(t, states)
		})
	}

	outsider := &dbs.User{Name: "Record", Surname: "Outsider", Email: "record-out@test.com", DNI: "79100003", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, f.db.Create(outsider).Error)
	_, err := svc.Record(nil, outsider.ID, session, f.request())
	assert.ErrorIs(t, err, ErrRunnerSessionForbidden)
	_, err = svc.Record(nil, f.athlete.ID, 999999999, f.request())
	assert.ErrorIs(t, err, ErrSessionInstanceNotFound)
}

func TestSessionRecord_InterruptedAndLongRoute(t *testing.T) {
	f := newRecordFixture(t)
	session := f.session(t)
	req := f.request()
	req.Status = "interrupted"
	req.Sets = req.Sets[:1]
	// Un fondo largo pasa los 5.000 puntos por serie que admite POST /points.
	req.Sets[0].Points = nil
	for i := 0; i < 12000; i++ {
		req.Sets[0].Points = append(req.Sets[0].Points, runnersession.RecordPoint{Order: i, Latitude: -31.42 + float64(i)*0.00001, Longitude: -64.18, RecordedAt: req.StartDate.Add(time.Duration(i) * time.Second / 2)})
	}
	got, err := f.service().Record(nil, f.athlete.ID, session, req)
	require.NoError(t, err)
	assert.Equal(t, "interrupted", got.RunnerSession.Status)
	assert.Equal(t, 12000, got.Saved.PointsCreated)
	assert.Equal(t, 12000, f.stored(t, session)[0].Points)
}

func TestCompetitionListByParticipant(t *testing.T) {
	f := newRecordFixture(t)
	dao := daos.NewCompetitionDao(f.db)
	svc := NewCompetitionService(dao, nil, nil, daos.NewRunnerSessionDao(f.db))
	metric := "distance"
	other := &dbs.Team{Name: "equipo_record_ajeno", MaxMembers: 20, OwnerID: f.owner.ID}
	require.NoError(t, f.db.Create(other).Error)
	add := func(name string, teamID int64, status string, joined bool) int64 {
		c := &dbs.Competition{Name: &name, Type: competition.TypeMetric, Metric: &metric, StartAt: time.Now(), TeamID: teamID, CreatedByUserID: f.owner.ID, CreatedByRole: competition.CreatorRoleTrainer, Status: status}
		require.NoError(t, f.db.Create(c).Error)
		if joined {
			require.NoError(t, f.db.Create(&dbs.CompetitionParticipant{CompetitionID: c.ID, UserID: f.athlete.ID}).Error)
		}
		return c.ID
	}
	active := add("En curso", f.team.ID, competition.StatusActive, true)
	finished := add("Terminada", f.team.ID, competition.StatusFinished, true)
	add("Sin anotarse", f.team.ID, competition.StatusActive, false)
	add("De un equipo que ya dejó", other.ID, competition.StatusActive, true)

	all, err := svc.ListByParticipant(nil, f.athlete.ID, f.athlete.ID, "")
	require.NoError(t, err)
	ids := []int64{}
	for _, c := range all.Data {
		ids = append(ids, c.ID)
		assert.Equal(t, "equipo_record", c.TeamName)
		assert.Equal(t, []int64{f.athlete.ID}, c.Participants)
	}
	assert.ElementsMatch(t, []int64{active, finished}, ids)

	onlyActive, err := svc.ListByParticipant(nil, f.athlete.ID, f.athlete.ID, competition.StatusActive)
	require.NoError(t, err)
	require.Len(t, onlyActive.Data, 1)

	// La fila es la misma que devuelve el listado del equipo.
	byTeam, err := svc.ListByTeam(nil, f.athlete.ID, f.team.ID, competition.StatusActive, nil)
	require.NoError(t, err)
	assert.Contains(t, byTeam.Data, onlyActive.Data[0].CompetitionResponse)

	_, err = svc.ListByParticipant(nil, f.athlete.ID, f.owner.ID, "")
	assert.ErrorIs(t, err, ErrCompetitionForbidden)
	_, err = svc.ListByParticipant(nil, f.athlete.ID, f.athlete.ID, "cualquiera")
	assert.ErrorIs(t, err, ErrCompetitionInvalid)
}
