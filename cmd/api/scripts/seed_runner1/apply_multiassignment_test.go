package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// ---------------------------------------------------------------------------
// Tarea 17 (asignaciones-multiples-por-dia), E17.2/8.6: seed_runner1 también
// tiene que GENERAR un día con 3 asignaciones y uno con una cancelada en su
// demo, no solo compilar contra el modelo nuevo. ensureMultiAssignmentAndCancelledDays
// escribe esas dos fechas (fuera de la ventana de 30 días del fixture, por
// las asunciones de una sola fila por fecha que ensureCalendarDay/
// inspectPrimaryCalendar siguen teniendo dentro de esa ventana — ver
// comentario en apply.go) directamente vía GORM, igual que ensureCalendarDay
// hace para el resto del fixture. Este archivo es el primer test de este
// paquete que ejercita escritura de calendario contra la DB de test real
// (el resto de la suite de seed_runner1 es lógica pura, sin DB).
// ---------------------------------------------------------------------------

func runner1TestAnchor() time.Time {
	return dateOnly(time.Date(2026, time.November, 25, 0, 0, 0, 0, time.UTC))
}

// TestEnsureMultiAssignmentAndCancelledDays_GeneraTresYCancelada: la primera
// corrida crea el día multi-asignación (3 filas kind "other", cada una con
// un nombre distinto — ver apply.go) y el día cancelado (1 fila, kind
// cancelled), y devuelve exactamente los 4 ids nuevos para que el caller
// los registre en el manifest.
func TestEnsureMultiAssignmentAndCancelledDays_GeneraTresYCancelada(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := &dbs.User{
		Name: "Runner1Test", Surname: "Owner1", Email: "runner1-multiassignment-owner1@test.com",
		DNI: "60990011", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
	}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Runner1 Test Team 1", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Runner1 Test Group 1", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	s := &scope{groupID: group.ID}
	now := time.Now().UTC()
	plan := fixturePlan{Anchor: runner1TestAnchor()}

	newIDs, err := ensureMultiAssignmentAndCancelledDays(db, s, plan, now)

	require.NoError(t, err)
	require.Len(t, newIDs, 4, "3 filas del día multi-asignación + 1 del día cancelado")

	multiDate := dateOnly(plan.Anchor.AddDate(0, 0, multiAssignmentDemoOffsetDays))
	var multiRows []dbs.GroupAssignment
	require.NoError(t, db.Where("group_id = ? AND date = ?", group.ID, multiDate).Find(&multiRows).Error)
	require.Len(t, multiRows, 3, "el día de demo debe terminar con 3 asignaciones")
	for _, row := range multiRows {
		assert.Equal(t, "other", row.Kind)
		assert.NotNil(t, row.OtherName)
	}

	cancelledDate := dateOnly(plan.Anchor.AddDate(0, 0, cancelledDemoOffsetDays))
	var cancelledRows []dbs.GroupAssignment
	require.NoError(t, db.Where("group_id = ? AND date = ?", group.ID, cancelledDate).Find(&cancelledRows).Error)
	require.Len(t, cancelledRows, 1, "el día cancelado debe tener exactamente 1 fila")
	assert.Equal(t, "cancelled", cancelledRows[0].Kind)
	require.NotNil(t, cancelledRows[0].CancelledReason)
	assert.NotEmpty(t, *cancelledRows[0].CancelledReason)
}

// TestEnsureMultiAssignmentAndCancelledDays_SegundaCorridaEsNoop: correr la
// función dos veces (como pasa cada vez que se vuelve a aplicar el fixture
// sobre el mismo ancla) no duplica filas — mismo criterio de idempotencia
// que ensureCalendarDay para el resto del fixture.
func TestEnsureMultiAssignmentAndCancelledDays_SegundaCorridaEsNoop(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := &dbs.User{
		Name: "Runner1Test", Surname: "Owner2", Email: "runner1-multiassignment-owner2@test.com",
		DNI: "60990022", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
	}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Runner1 Test Team 2", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Runner1 Test Group 2", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	s := &scope{groupID: group.ID}
	now := time.Now().UTC()
	plan := fixturePlan{Anchor: runner1TestAnchor()}

	firstIDs, err := ensureMultiAssignmentAndCancelledDays(db, s, plan, now)
	require.NoError(t, err)
	require.Len(t, firstIDs, 4)

	secondIDs, err := ensureMultiAssignmentAndCancelledDays(db, s, plan, now)
	require.NoError(t, err)
	assert.Empty(t, secondIDs, "la segunda corrida no debe crear ninguna fila nueva")

	multiDate := dateOnly(plan.Anchor.AddDate(0, 0, multiAssignmentDemoOffsetDays))
	var multiCount int64
	require.NoError(t, db.Model(&dbs.GroupAssignment{}).Where("group_id = ? AND date = ?", group.ID, multiDate).Count(&multiCount).Error)
	assert.Equal(t, int64(3), multiCount, "sin duplicar: sigue en 3, no 6")

	cancelledDate := dateOnly(plan.Anchor.AddDate(0, 0, cancelledDemoOffsetDays))
	var cancelledCount int64
	require.NoError(t, db.Model(&dbs.GroupAssignment{}).Where("group_id = ? AND date = ?", group.ID, cancelledDate).Count(&cancelledCount).Error)
	assert.Equal(t, int64(1), cancelledCount, "sin duplicar: sigue en 1, no 2")
}
