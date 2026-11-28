package daos

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// ---------------------------------------------------------------------------
// InsertMany (reemplaza a UpsertMany) y UpdateByID (hereda la rama de UPDATE
// del viejo Upsert, limpieza presencial Gap-26 incluida).
//
// Los tests de "el conflicto actualiza la misma fila" y "fechas duplicadas:
// última gana" desaparecieron con el ON CONFLICT (group_id, date): sin ese
// unique no hay conflicto que resolver y dos filas de la misma fecha son dos
// filas legítimas. Eso es justamente lo que verifica
// TestGroupAssignmentDao_InsertMany_DosEnLaMismaFecha.
// ---------------------------------------------------------------------------

func TestGroupAssignmentDao_InsertMany_InsertaYDevuelveIds(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	group := setupCalendarGroup(t, db, "imn1")
	days := []*dbs.GroupAssignment{
		{GroupID: group.ID, Date: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Kind: "rest"},
		{GroupID: group.ID, Date: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), Kind: "other", OtherName: strPtrCal("Elongación")},
		{GroupID: group.ID, Date: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC), Kind: "rest"},
	}

	results, err := dao.InsertMany(nil, days)

	require.NoError(t, err)
	require.Len(t, results, 3)
	for i := range results {
		require.NotZero(t, results[i].ID, "fila %d sin id", i)
		if i > 0 {
			assert.NotEqual(t, results[i-1].ID, results[i].ID)
		}
	}
	for i, day := range days {
		found, findErr := dao.FindByGroupAndDate(nil, group.ID, day.Date)
		require.NoError(t, findErr)
		require.NotNil(t, found)
		assert.Equal(t, results[i].ID, found.ID, "result[%d] es la fila de %s", i, day.Date.Format("2006-01-02"))
		assert.Equal(t, day.Kind, found.Kind)
	}
	require.NotNil(t, days[1].OtherName)
	assert.False(t, results[0].CreatedAt.IsZero())
	assert.False(t, results[0].UpdatedAt.IsZero())
	// Sin position explícita, el default de la tabla la pone en 1.
	assert.Equal(t, 1, results[0].Position)
}

// TestGroupAssignmentDao_InsertMany_DosEnLaMismaFecha: dos filas de la misma
// (group_id, date) en un mismo lote son dos filas, no un conflicto — ni se
// deduplican ni se pisan.
func TestGroupAssignmentDao_InsertMany_DosEnLaMismaFecha(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	group := setupCalendarGroup(t, db, "imn2")
	date := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	results, err := dao.InsertMany(nil, []*dbs.GroupAssignment{
		{GroupID: group.ID, Date: date, Kind: "other", OtherName: strPtrCal("Primera"), Position: 1},
		{GroupID: group.ID, Date: date, Kind: "other", OtherName: strPtrCal("Segunda"), Position: 2},
	})

	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.NotEqual(t, results[0].ID, results[1].ID, "son dos filas físicas distintas")
	stored, err := dao.FindByGroupAndRange(nil, group.ID, date, date)
	require.NoError(t, err)
	require.Len(t, stored, 2, "el día quedó con las dos asignaciones")
	assert.Equal(t, "Primera", *stored[0].OtherName)
	assert.Equal(t, "Segunda", *stored[1].OtherName)
	// Y el max(position) del día refleja las dos.
	max, err := dao.MaxPosition(nil, group.ID, date)
	require.NoError(t, err)
	assert.Equal(t, 2, max)
}

func TestGroupAssignmentDao_GetByIDyDeleteByID(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	group := setupCalendarGroup(t, db, "imn3")
	date := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	rows, err := dao.InsertMany(nil, []*dbs.GroupAssignment{
		{GroupID: group.ID, Date: date, Kind: "other", OtherName: strPtrCal("Una"), Position: 1},
		{GroupID: group.ID, Date: date, Kind: "other", OtherName: strPtrCal("Otra"), Position: 2},
	})
	require.NoError(t, err)

	found, err := dao.GetByID(nil, rows[1].ID)

	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "Otra", *found.OtherName)
	assert.Equal(t, 2, found.Position)

	// Un id inexistente no es un error: es nil, nil (el 404 lo decide el service).
	missing, err := dao.GetByID(nil, rows[1].ID+10_000)
	require.NoError(t, err)
	assert.Nil(t, missing)

	// Y borrar una deja la otra.
	require.NoError(t, dao.DeleteByID(nil, rows[1].ID))
	quedan, err := dao.FindByGroupAndRange(nil, group.ID, date, date)
	require.NoError(t, err)
	require.Len(t, quedan, 1)
	assert.Equal(t, rows[0].ID, quedan[0].ID)
}

// MaxPosition sobre un día vacío es 0 (no NULL ni error): la primera
// asignación del día queda en position 1.
func TestGroupAssignmentDao_MaxPosition_DiaVacio(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	group := setupCalendarGroup(t, db, "imn4")

	max, err := dao.MaxPosition(nil, group.ID, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))

	require.NoError(t, err)
	assert.Equal(t, 0, max)
}

func TestGroupAssignmentDao_UpdateByID_MismaInstanciaConservaEstado(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	inst, day := presencialDaySeed(t, db, "imn5", true)
	opened := time.Date(2027, 3, 10, 17, 5, 0, 0, time.UTC)
	_, _, err := dao.SetPresencialOpenedAt(nil, day.ID, opened)
	require.NoError(t, err)

	err = dao.UpdateByID(nil, &dbs.GroupAssignment{
		ID: day.ID, GroupID: day.GroupID, Date: day.Date, Kind: day.Kind,
		SessionInstanceID: day.SessionInstanceID, IsPresencial: true,
	})
	require.NoError(t, err)

	found, findErr := dao.FindBySessionInstanceID(nil, inst.ID)
	require.NoError(t, findErr)
	require.NotNil(t, found.PresencialOpenedAt, "misma instancia presencial conserva la apertura")
	assert.Equal(t, opened.UTC(), (*found.PresencialOpenedAt).UTC())
}

func TestGroupAssignmentDao_UpdateByID_CambioInstanciaLimpiaEstado(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	_, day := presencialDaySeed(t, db, "imn6", true)
	opened := time.Date(2027, 3, 10, 17, 5, 0, 0, time.UTC)
	closed := opened.Add(2 * time.Hour)
	_, _, err := dao.SetPresencialOpenedAt(nil, day.ID, opened)
	require.NoError(t, err)
	_, _, err = dao.SetPresencialClosedAt(nil, day.ID, closed)
	require.NoError(t, err)
	newInst := &dbs.SessionInstance{Name: "otra instancia"}
	require.NoError(t, db.Create(newInst).Error)

	err = dao.UpdateByID(nil, &dbs.GroupAssignment{
		ID: day.ID, GroupID: day.GroupID, Date: day.Date, Kind: day.Kind,
		SessionInstanceID: &newInst.ID, IsPresencial: true,
	})
	require.NoError(t, err)

	found, findErr := dao.FindBySessionInstanceID(nil, newInst.ID)
	require.NoError(t, findErr)
	require.NotNil(t, found)
	assert.Nil(t, found.PresencialOpenedAt, "cambio de instancia limpia la apertura")
	assert.Nil(t, found.PresencialClosedAt, "cambio de instancia limpia el cierre")
}

func TestGroupAssignmentDao_UpdateByID_ApagaPresencialLimpiaEstado(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	inst, day := presencialDaySeed(t, db, "imn7", true)
	opened := time.Date(2027, 3, 10, 17, 5, 0, 0, time.UTC)
	closed := opened.Add(2 * time.Hour)
	_, _, err := dao.SetPresencialOpenedAt(nil, day.ID, opened)
	require.NoError(t, err)
	_, _, err = dao.SetPresencialClosedAt(nil, day.ID, closed)
	require.NoError(t, err)

	err = dao.UpdateByID(nil, &dbs.GroupAssignment{
		ID: day.ID, GroupID: day.GroupID, Date: day.Date, Kind: day.Kind,
		SessionInstanceID: day.SessionInstanceID, IsPresencial: false,
	})
	require.NoError(t, err)

	found, findErr := dao.FindBySessionInstanceID(nil, inst.ID)
	require.NoError(t, findErr)
	require.NotNil(t, found)
	assert.False(t, found.IsPresencial)
	assert.Nil(t, found.PresencialOpenedAt)
	assert.Nil(t, found.PresencialClosedAt)
}

// Una asignación sin instancia que pasa a presencial no hereda ningún estado:
// nunca hubo apertura, así que opened/closed quedan NULL.
func TestGroupAssignmentDao_UpdateByID_SinInstanciaPasaAPresencial(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewGroupAssignmentDao(db)
	group := setupCalendarGroup(t, db, "imn8")
	date := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rows, err := dao.InsertMany(nil, []*dbs.GroupAssignment{{GroupID: group.ID, Date: date, Kind: "rest"}})
	require.NoError(t, err)
	inst := &dbs.SessionInstance{Name: "primera instancia"}
	require.NoError(t, db.Create(inst).Error)

	err = dao.UpdateByID(nil, &dbs.GroupAssignment{
		ID: rows[0].ID, GroupID: group.ID, Date: date, Kind: "training",
		SessionInstanceID: &inst.ID, IsPresencial: true,
	})
	require.NoError(t, err)

	found, findErr := dao.FindBySessionInstanceID(nil, inst.ID)
	require.NoError(t, findErr)
	require.NotNil(t, found)
	assert.True(t, found.IsPresencial)
	assert.Nil(t, found.PresencialOpenedAt, "nunca hubo apertura: no debe heredar estado")
	assert.Nil(t, found.PresencialClosedAt)
}
