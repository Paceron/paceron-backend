package daos

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// Ramas de error de DB de group_calendar_day_dao inyectadas con FailingDB por
// tipo de operación ("select"/"insert"/"delete"). Los errores se envuelven con
// %w en estos DAOs: ErrorIs con el sentinel/причина inyectado.
func nthFail(op string, n int) func(string) bool {
	calls := map[string]int{}
	return func(o string) bool {
		calls[o]++
		return o == op && calls[o] == n
	}
}

// UpdateByID lee la fila antes de reescribirla (de esa lectura sale la
// limpieza presencial Gap-26): si ese SELECT falla, el error se envuelve.
func TestGroupAssignmentDao_DBFail_UpdateByIDSelectError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("select", 1))
	dao := NewGroupAssignmentDao(failing)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	err := dao.UpdateByID(nil, &dbs.GroupAssignment{ID: 1, GroupID: 1, Date: d1, Kind: "rest"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding assignment")
}

// Y el INSERT del lote envuelve su propio error.
func TestGroupAssignmentDao_DBFail_InsertManyError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("insert", 1))
	dao := NewGroupAssignmentDao(failing)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	err := insertAssignment(dao, &dbs.GroupAssignment{GroupID: 1, Date: d1, Kind: "rest"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error inserting assignments batch")
}

func TestGroupCalendarDayDao_DBFail_FindByGroupAndDateError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("select", 1))
	dao := NewGroupAssignmentDao(failing)

	_, err := dao.FindByGroupAndDate(nil, 1, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding calendar day")
}

func TestGroupCalendarDayDao_DBFail_FindByGroupAndRangeError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("select", 1))
	dao := NewGroupAssignmentDao(failing)

	_, err := dao.FindByGroupAndRange(nil, 1, time.Now(), time.Now())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error listing calendar days")
}

// FindForGroupsInRange su two branches vacía y con error de select.
func TestGroupCalendarDayDao_DBFail_FindForGroupsInRange(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	from, to := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)

	// Sin grupos devuelve vacío sin tocar la DB.
	days, err := dao.FindForGroupsInRange(nil, nil, from, to)
	require.NoError(t, err)
	assert.Nil(t, days)

	failing := testutils.FailingDB(t, db, nthFail("select", 1))
	dao = NewGroupAssignmentDao(failing)
	_, err = dao.FindForGroupsInRange(nil, []int64{1}, from, to)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "error listing calendar days")
}

// FindPresencialForGroupsInRange: error de select y set vacío.
func TestGroupCalendarDayDao_DBFail_FindPresencialForGroupsInRange(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	// Sin groupIDs o sin dates devuelve vacío sin query.
	days, err := dao.FindPresencialForGroupsInRange(nil, nil, []time.Time{d1})
	require.NoError(t, err)
	assert.Nil(t, days)
	days, err = dao.FindPresencialForGroupsInRange(nil, []int64{1}, nil)
	require.NoError(t, err)
	assert.Nil(t, days)

	failing := testutils.FailingDB(t, db, nthFail("select", 1))
	dao = NewGroupAssignmentDao(failing)
	_, err = dao.FindPresencialForGroupsInRange(nil, []int64{1}, []time.Time{d1})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding presencial days")
}

// DeleteByDates: branch vacío + error de delete con slate de fechas.
func TestGroupCalendarDayDao_DBFail_DeleteByDates(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	require.NoError(t, dao.DeleteByDates(nil, 1, nil), "lista de fechas vacía no consulta")

	failing := testutils.FailingDB(t, db, nthFail("delete", 1))
	dao = NewGroupAssignmentDao(failing)
	err := dao.DeleteByDates(nil, 1, []time.Time{time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)})
	// DeleteByDates no envuelve: el error crudo viaja tal cual.
	require.EqualError(t, err, "error de base de datos inyectado por testutils.FailingDB")
}

// FindNextForGroupsByKind: error de select real y error desconocido del row.
func TestGroupCalendarDayDao_DBFail_FindNextForGroupsByKind(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	// Sin groups devuelve nil sin query.
	day, err := dao.FindNextForGroupsByKind(nil, nil, "rest", d1, "10:00")
	require.NoError(t, err)
	assert.Nil(t, day)

	failing := testutils.FailingDB(t, db, nthFail("select", 1))
	dao = NewGroupAssignmentDao(failing)
	_, err = dao.FindNextForGroupsByKind(nil, []int64{1}, "rest", d1, "10:00")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding next day by kind")
}

func TestGroupCalendarDayDao_DBFail_FindNextForGroupsByKinds(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	days, err := dao.FindNextForGroupsByKinds(nil, nil, []string{"training"}, d1, "10:00")
	require.NoError(t, err)
	assert.Empty(t, days)

	days, err = dao.FindNextForGroupsByKinds(nil, []int64{1}, nil, d1, "10:00")
	require.NoError(t, err)
	assert.Empty(t, days)

	failing := testutils.FailingDB(t, db, nthFail("select", 1))
	dao = NewGroupAssignmentDao(failing)
	_, err = dao.FindNextForGroupsByKinds(nil, []int64{1}, []string{"training", "cancelled"}, d1, "10:00")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding next days by kinds")
}

func TestGroupCalendarDayDao_DBFail_FindNextPresencialForGroups(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	// Sin groups devuelve nil sin query.
	day, err := dao.FindNextPresencialForGroups(nil, nil, d1, "10:00")
	require.NoError(t, err)
	assert.Nil(t, day)

	failing := testutils.FailingDB(t, db, nthFail("select", 1))
	dao = NewGroupAssignmentDao(failing)
	_, err = dao.FindNextPresencialForGroups(nil, []int64{1}, d1, "10:00")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding next presencial day")
}

// UpdateByID: el SELECT encontró la fila y el UPDATE falla (fail "update").
func TestGroupAssignmentDao_DBFail_UpdateByIDUpdateError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	group := setupCalendarGroup(t, db, "10")
	dao := NewGroupAssignmentDao(db)
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rows, err := dao.InsertMany(nil, []*dbs.GroupAssignment{{GroupID: group.ID, Date: d1, Kind: "rest"}})
	require.NoError(t, err)

	failing := testutils.FailingDB(t, db, nthFail("update", 1))
	dao = NewGroupAssignmentDao(failing)
	err = dao.UpdateByID(nil, &dbs.GroupAssignment{ID: rows[0].ID, GroupID: group.ID, Date: d1, Kind: "training"})

	// La escritura del UPDATE no envuelve su error.
	require.EqualError(t, err, "error de base de datos inyectado por testutils.FailingDB")
}
