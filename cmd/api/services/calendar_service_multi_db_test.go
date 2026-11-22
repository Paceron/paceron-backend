package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// ---------------------------------------------------------------------------
// Parte de integración de asignaciones múltiples por día: lo que solo se puede
// verificar contra Postgres real (TEST_DB_HOST, igual que el resto de los
// calendar_service_*_test.go con DB).
//
// Los tres *_NoTira42P10 cubren el defecto que dejó la Tarea 2 al dropear el
// unique (group_id, date): el write path hacía INSERT ... ON CONFLICT
// (group_id, date), y sin ese índice Postgres responde SQLSTATE 42P10
// ("there is no unique or exclusion constraint matching the ON CONFLICT
// specification"). Un mock de DAO no puede producir ese error.
// ---------------------------------------------------------------------------

func multiDBService(db *gorm.DB) CalendarServiceInterface {
	return NewCalendarService(
		daos.NewGroupAssignmentDao(db), daos.NewGroupDao(db), daos.NewTeamDao(db),
		daos.NewGroupUserDao(db), nil, daos.NewTrainingPlanDao(db), daos.NewPlanActivityDao(db),
		daos.NewSessionDao(db), db)
}

// multiDBSession crea una sesión de catálogo instanciable (con un ejercicio),
// que es lo que el write path necesita para un kind training.
func multiDBSession(t *testing.T, db *gorm.DB, ownerID int64, name string) *dbs.Session {
	t.Helper()
	exercise := &dbs.Exercise{OwnerID: ownerID, Name: name + " ej", Kind: "running"}
	require.NoError(t, db.Create(exercise).Error)
	session := &dbs.Session{OwnerID: ownerID, Name: name}
	require.NoError(t, db.Create(session).Error)
	require.NoError(t, db.Create(&dbs.SessionExercise{SessionID: session.ID, ExerciseID: exercise.ID, Role: "main"}).Error)
	return session
}

// TestGetRange_OrdenaSinHorarioPrimero: una asignación sin horario es "en
// cualquier momento del día", así que se lee antes que una de las 18:00 del
// mismo día (§8.5). El orden lo pone el ORDER BY del DAO, no el servicio.
func TestGetRange_OrdenaSinHorarioPrimero(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "multiorden")
	date := calendarTestDate(3)
	calendarDao := daos.NewGroupAssignmentDao(db)
	desde := time.Date(1, 1, 1, 18, 0, 0, 0, time.UTC)
	hasta := time.Date(1, 1, 1, 19, 30, 0, 0, time.UTC)
	_, err := calendarDao.InsertMany(nil, []*dbs.GroupAssignment{
		{
			GroupID: group.ID, Date: date, Kind: "training", IsPresencial: true,
			TimeFrom: &desde, TimeTo: &hasta, Position: 1,
		},
		{GroupID: group.ID, Date: date, Kind: "other", OtherName: calStrPtr("charla"), Position: 2},
	})
	require.NoError(t, err)
	svc := multiDBService(db)

	listado, err := svc.GetRange(nil, group.ID, owner.ID, date, date)

	require.NoError(t, err)
	require.Len(t, listado, 2)
	assert.Equal(t, "other", listado[0].Kind, "la sin horario va primero")
	assert.Nil(t, listado[0].PresencialTimeFrom)
	assert.Equal(t, "training", listado[1].Kind)
	require.NotNil(t, listado[1].PresencialTimeFrom)
	assert.Equal(t, "18:00", *listado[1].PresencialTimeFrom)
}

func TestStamp_NoTira42P10(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "multistamp")
	session := multiDBSession(t, db, owner.ID, "stamp multi")
	plan := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "plan multi", DayCount: 3}
	require.NoError(t, db.Create(plan).Error)
	require.NoError(t, db.Create(&dbs.PlanActivity{
		PlanID: plan.ID, SequenceNo: 1, Position: 1, Kind: "training", SessionID: &session.ID,
	}).Error)
	require.NoError(t, db.Create(&dbs.PlanActivity{
		PlanID: plan.ID, SequenceNo: 2, Position: 1, Kind: "other", OtherName: calStrPtr("charla"),
	}).Error)
	svc := multiDBService(db)
	start := calendarTestDate(4)

	resp, err := svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{
		PlanID: plan.ID, StartDate: start.Format("2006-01-02"),
	})

	require.NoError(t, err)
	assert.NotContains(t, errText(err), "42P10")
	require.Len(t, resp.Days, 2)
	// Y las filas quedaron escritas de verdad, con id.
	assert.NotZero(t, resp.Days[0].ID)
	assert.NotZero(t, resp.Days[1].ID)
	escritas, err := daos.NewGroupAssignmentDao(db).FindByGroupAndRange(nil, group.ID, start, start.AddDate(0, 0, 2))
	require.NoError(t, err)
	assert.Len(t, escritas, 2)
}

func TestBulk_NoTira42P10(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "multibulk")
	session := multiDBSession(t, db, owner.ID, "bulk multi")
	svc := multiDBService(db)
	d1, d2, d3 := calendarTestDate(5), calendarTestDate(6), calendarTestDate(7)

	resp, err := svc.Bulk(nil, group.ID, owner.ID, calendar.BulkRequest{
		Dates: []string{d1.Format("2006-01-02"), d2.Format("2006-01-02"), d3.Format("2006-01-02")},
		Kind:  "training", SessionID: &session.ID,
	})

	require.NoError(t, err)
	assert.NotContains(t, errText(err), "42P10")
	require.Len(t, resp.Days, 3)
	for i, day := range resp.Days {
		assert.NotZero(t, day.ID, "fila %d sin id", i)
	}
	escritas, err := daos.NewGroupAssignmentDao(db).FindByGroupAndRange(nil, group.ID, d1, d3)
	require.NoError(t, err)
	assert.Len(t, escritas, 3)
}

func TestShift_NoTira42P10(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "multishift")
	calendarDao := daos.NewGroupAssignmentDao(db)
	d1, d2 := calendarTestDate(8), calendarTestDate(9)
	_, err := calendarDao.InsertMany(nil, []*dbs.GroupAssignment{
		{GroupID: group.ID, Date: d1, Kind: "other", OtherName: calStrPtr("uno"), Position: 1},
		{GroupID: group.ID, Date: d2, Kind: "other", OtherName: calStrPtr("dos"), Position: 1},
	})
	require.NoError(t, err)
	svc := multiDBService(db)

	resp, err := svc.Shift(nil, group.ID, owner.ID, calendar.ShiftRequest{
		FromDate: d1.Format("2006-01-02"), Days: 2,
	})

	require.NoError(t, err)
	assert.NotContains(t, errText(err), "42P10")
	require.Len(t, resp.Days, 2)
	corridas, err := calendarDao.FindByGroupAndRange(nil, group.ID, d1.AddDate(0, 0, 2), d2.AddDate(0, 0, 2))
	require.NoError(t, err)
	require.Len(t, corridas, 2)
	assert.Equal(t, d1.AddDate(0, 0, 2).Format("2006-01-02"), corridas[0].Date.Format("2006-01-02"))
	assert.Equal(t, d2.AddDate(0, 0, 2).Format("2006-01-02"), corridas[1].Date.Format("2006-01-02"))
	// Nada quedó en las fechas de origen.
	origen, err := calendarDao.FindByGroupAndRange(nil, group.ID, d1, d1)
	require.NoError(t, err)
	assert.Empty(t, origen)
}

// errText deja escribir la aserción de "sin 42P10" sin ramificar por nil.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
