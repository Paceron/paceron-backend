package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// ---------------------------------------------------------------------------
// Task 17 — `bulk` pasa a ser aditivo (spec §8.3) y se aclara el `force` de
// `stamp` (spec §8.4). `bulk` ya no reemplaza el contenido de la fecha: AGREGA
// una asignación a cada fecha listada, sin tocar lo que ya había (reemplazar
// es bulk-clear + bulk, dos acciones explícitas del frontend). `stamp` con
// `force: true` sigue vaciando el día y escribiendo el del plan (no fusiona);
// un sequence_no vacío del plan no genera fila para esa fecha, no cuenta como
// conflicto, y force no la toca — el plan no dice nada sobre ese día.
// ---------------------------------------------------------------------------

// TestBulk_Agrega_NoPisa: un bulk sobre una fecha que ya tiene 2 asignaciones
// la deja con 3 (la nueva se agrega, nada se borra).
func TestBulk_Agrega_NoPisa(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "bulkadd1")
	sessionExisting := multiDBSession(t, db, owner.ID, "bulk existente")
	sessionNew := multiDBSession(t, db, owner.ID, "bulk nueva")
	date := calendarTestDate(5)
	svc := multiDBService(db)

	first, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionExisting.ID,
	}))
	require.NoError(t, err)
	second, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(date, calendar.CalendarDayRequest{
		Kind: "other", OtherName: strPtr("charla"),
	}))
	require.NoError(t, err)

	_, err = svc.Bulk(nil, group.ID, owner.ID, calendar.BulkRequest{
		Dates: []string{date.Format("2006-01-02")},
		Kind:  "training", SessionID: &sessionNew.ID,
	})
	require.NoError(t, err)

	written, err := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, group.ID, []time.Time{date})
	require.NoError(t, err)
	require.Len(t, written, 3, "la fecha debe terminar con las 2 originales + la nueva del bulk")
	ids := map[int64]bool{}
	for _, row := range written {
		ids[row.ID] = true
	}
	assert.True(t, ids[first.ID], "la primera original debe seguir presente")
	assert.True(t, ids[second.ID], "la segunda original debe seguir presente")
}

// TestBulk_NoVaciaNada: después del bulk, las 2 originales siguen con el
// mismo id (no se borraron y reinsertaron) y su contenido no cambió.
func TestBulk_NoVaciaNada(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "bulkadd2")
	sessionExisting := multiDBSession(t, db, owner.ID, "bulk existente 2")
	sessionNew := multiDBSession(t, db, owner.ID, "bulk nueva 2")
	date := calendarTestDate(6)
	svc := multiDBService(db)

	first, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionExisting.ID,
	}))
	require.NoError(t, err)
	second, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(date, calendar.CalendarDayRequest{
		Kind: "other", OtherName: strPtr("charla original"),
	}))
	require.NoError(t, err)

	_, err = svc.Bulk(nil, group.ID, owner.ID, calendar.BulkRequest{
		Dates: []string{date.Format("2006-01-02")},
		Kind:  "training", SessionID: &sessionNew.ID,
	})
	require.NoError(t, err)

	var reloadedFirst, reloadedSecond dbs.GroupAssignment
	require.NoError(t, db.Where("id = ?", first.ID).Take(&reloadedFirst).Error, "la fila original 1 debe seguir existiendo con el mismo id")
	require.NoError(t, db.Where("id = ?", second.ID).Take(&reloadedSecond).Error, "la fila original 2 debe seguir existiendo con el mismo id")
	assert.Equal(t, "other", reloadedSecond.Kind)
	require.NotNil(t, reloadedSecond.OtherName)
	assert.Equal(t, "charla original", *reloadedSecond.OtherName, "el bulk no debe haber tocado el contenido de la fila existente")
}

// TestStampForce_VaciaYReemplaza: force: true sobre un día con 2 asignaciones
// propias lo deja solo con las del plan (vacía y reemplaza, no fusiona).
func TestStampForce_VaciaYReemplaza(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "stampforce1")
	sessionExisting := multiDBSession(t, db, owner.ID, "stamp force existente")
	sessionPlan := multiDBSession(t, db, owner.ID, "stamp force plan")
	date := calendarTestDate(7)
	svc := multiDBService(db)

	_, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionExisting.ID,
	}))
	require.NoError(t, err)
	_, err = svc.CreateAssignment(nil, group.ID, owner.ID, withDate(date, calendar.CalendarDayRequest{
		Kind: "other", OtherName: strPtr("charla a reemplazar"),
	}))
	require.NoError(t, err)

	plan := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "plan stamp force", DayCount: 1}
	require.NoError(t, db.Create(plan).Error)
	require.NoError(t, db.Create(&dbs.PlanActivity{
		PlanID: plan.ID, SequenceNo: 1, Position: 1, Kind: "training", SessionID: &sessionPlan.ID,
	}).Error)

	resp, err := svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{
		PlanID: plan.ID, StartDate: date.Format("2006-01-02"), Force: true,
	})
	require.NoError(t, err)
	require.Len(t, resp.Days, 1)

	written, err := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, group.ID, []time.Time{date})
	require.NoError(t, err)
	require.Len(t, written, 1, "force debe vaciar el día y dejarlo solo con lo del plan")
	require.NotNil(t, written[0].SessionInstanceID)
	var instance dbs.SessionInstance
	require.NoError(t, db.First(&instance, *written[0].SessionInstanceID).Error)
	require.NotNil(t, instance.SourceSessionID)
	assert.Equal(t, sessionPlan.ID, *instance.SourceSessionID, "la fila sobreviviente debe ser la del plan, no la preexistente")
}

// TestStampSinForce_Conflicto_409: una fecha con al menos una asignación
// dispara el 409 con la lista de fechas, sin force.
func TestStampSinForce_Conflicto_409(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "stampforce2")
	sessionExisting := multiDBSession(t, db, owner.ID, "stamp sin force existente")
	sessionPlan := multiDBSession(t, db, owner.ID, "stamp sin force plan")
	date := calendarTestDate(8)
	svc := multiDBService(db)

	_, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(date, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionExisting.ID,
	}))
	require.NoError(t, err)

	plan := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "plan sin force", DayCount: 1}
	require.NoError(t, db.Create(plan).Error)
	require.NoError(t, db.Create(&dbs.PlanActivity{
		PlanID: plan.ID, SequenceNo: 1, Position: 1, Kind: "training", SessionID: &sessionPlan.ID,
	}).Error)

	_, err = svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{
		PlanID: plan.ID, StartDate: date.Format("2006-01-02"),
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCalendarStampConflict)
	var typed *calendarStampConflictError
	require.ErrorAs(t, err, &typed)
	assert.Contains(t, typed.dates, date.Format("2006-01-02"))
	written, ferr := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, group.ID, []time.Time{date})
	require.NoError(t, ferr)
	require.Len(t, written, 1, "sin force, nada debe haberse escrito")
}

// TestStamp_SequenceNoVacio_NoLimpia: un plan con el día 3 vacío, estampado
// con force, deja intacto lo que el grupo tenía el día 3 — el plan no dice
// nada sobre esa fecha, así que force no la vacía.
func TestStamp_SequenceNoVacio_NoLimpia(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "stampforce3")
	sessionExistingDay3 := multiDBSession(t, db, owner.ID, "stamp vacio dia3")
	sessionPlanDay1 := multiDBSession(t, db, owner.ID, "stamp vacio dia1")
	start := calendarTestDate(9)
	day3 := start.AddDate(0, 0, 2)
	svc := multiDBService(db)

	existingDay3, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(day3, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionExistingDay3.ID,
	}))
	require.NoError(t, err)

	// Plan de 3 días: sequence_no 1 tiene actividad, sequence_no 3 queda sin
	// fila (sin kind "rest", un slot vacío no genera PlanActivity, §7.3).
	plan := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "plan con hueco", DayCount: 3}
	require.NoError(t, db.Create(plan).Error)
	require.NoError(t, db.Create(&dbs.PlanActivity{
		PlanID: plan.ID, SequenceNo: 1, Position: 1, Kind: "training", SessionID: &sessionPlanDay1.ID,
	}).Error)

	resp, err := svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{
		PlanID: plan.ID, StartDate: start.Format("2006-01-02"), Force: true,
	})
	require.NoError(t, err)
	require.Len(t, resp.Days, 1, "solo sequence_no 1 genera fila; el día 3 vacío no genera ninguna")

	writtenDay3, err := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, group.ID, []time.Time{day3})
	require.NoError(t, err)
	require.Len(t, writtenDay3, 1, "el día 3 debe seguir con exactamente lo que ya tenía")
	assert.Equal(t, existingDay3.ID, writtenDay3[0].ID, "force no debe haber tocado la fila del día 3: el plan no dice nada sobre esa fecha")
}

// TestStamp_SequenceNoVacio_NoEsConflicto: ese mismo día (sequence_no vacío)
// no aparece en el 409 sin force, aunque ya tenga contenido — el plan no
// dice nada sobre esa fecha, así que no puede "conflictuar" con ella.
func TestStamp_SequenceNoVacio_NoEsConflicto(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "stampforce4")
	sessionExistingDay1 := multiDBSession(t, db, owner.ID, "stamp conflicto dia1 existente")
	sessionExistingDay3 := multiDBSession(t, db, owner.ID, "stamp conflicto dia3 existente")
	sessionPlanDay1 := multiDBSession(t, db, owner.ID, "stamp conflicto dia1 plan")
	start := calendarTestDate(13)
	day1 := start
	day3 := start.AddDate(0, 0, 2)
	svc := multiDBService(db)

	// Las dos fechas ya tienen contenido: día 1 (con actividad en el plan,
	// debe listarse como conflicto) y día 3 (sin actividad en el plan, no
	// debe listarse pese a tener contenido existente).
	_, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(day1, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionExistingDay1.ID,
	}))
	require.NoError(t, err)
	_, err = svc.CreateAssignment(nil, group.ID, owner.ID, withDate(day3, calendar.CalendarDayRequest{
		Kind: "training", SessionID: &sessionExistingDay3.ID,
	}))
	require.NoError(t, err)

	plan := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "plan conflicto con hueco", DayCount: 3}
	require.NoError(t, db.Create(plan).Error)
	require.NoError(t, db.Create(&dbs.PlanActivity{
		PlanID: plan.ID, SequenceNo: 1, Position: 1, Kind: "training", SessionID: &sessionPlanDay1.ID,
	}).Error)

	_, err = svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{
		PlanID: plan.ID, StartDate: start.Format("2006-01-02"),
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCalendarStampConflict)
	var typed *calendarStampConflictError
	require.ErrorAs(t, err, &typed)
	assert.Contains(t, typed.dates, day1.Format("2006-01-02"), "día 1 tiene actividad en el plan y contenido existente: debe conflictuar")
	assert.NotContains(t, typed.dates, day3.Format("2006-01-02"), "día 3 no tiene actividad en el plan: no puede conflictuar aunque tenga contenido existente")
}

// TestStampForce_NoColisionaConLoQueReemplaza (E17.9): re-estampar el mismo
// plan presencial sobre las mismas fechas con force no debe 409 contra las
// filas que el propio force está a punto de borrar. La detección de colisión
// corre ANTES del DeleteByDates, así que sin excludeDayIDs, un stamp con force
// chocaría contra exactamente lo que force lo autoriza a sobreescribir.
func TestStampForce_NoColisionaConLoQueReemplaza(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "stampforce5")
	session := multiDBSession(t, db, owner.ID, "stamp force presencial")
	start := calendarTestDate(21)
	svc := multiDBService(db)

	plan := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "plan presencial force", DayCount: 1}
	require.NoError(t, db.Create(plan).Error)
	from := time.Date(0, 1, 1, 18, 0, 0, 0, time.UTC)
	to := time.Date(0, 1, 1, 19, 0, 0, 0, time.UTC)
	loc := `{"lat":-34.6,"lng":-58.4}`
	require.NoError(t, db.Create(&dbs.PlanActivity{
		PlanID: plan.ID, SequenceNo: 1, Position: 1, Kind: "training", SessionID: &session.ID,
		DefaultPresencial: true, DefaultTimeFrom: &from, DefaultTimeTo: &to, DefaultLocation: &loc,
	}).Error)

	// Primer stamp: planta la fila presencial original.
	first, err := svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{
		PlanID: plan.ID, StartDate: start.Format("2006-01-02"),
	})
	require.NoError(t, err)
	require.Len(t, first.Days, 1)

	// Re-estampar el MISMO plan sobre la MISMA fecha con force: sin
	// self-exclusion, esto colisionaría (mismo grupo, mismo horario) contra la
	// fila que el propio force va a borrar.
	second, err := svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{
		PlanID: plan.ID, StartDate: start.Format("2006-01-02"), Force: true,
	})

	require.NoError(t, err, "re-estampar el mismo plan/horario con force no debe colisionar con lo que va a reemplazar")
	require.Len(t, second.Days, 1)

	written, err := daos.NewGroupAssignmentDao(db).FindByGroupAndDates(nil, group.ID, []time.Time{start})
	require.NoError(t, err)
	require.Len(t, written, 1, "force debe haber reemplazado la fila vieja por la nueva, no acumulado")
	assert.NotEqual(t, first.Days[0].ID, written[0].ID, "la fila final debe ser la nueva del segundo stamp, no la vieja")
}
