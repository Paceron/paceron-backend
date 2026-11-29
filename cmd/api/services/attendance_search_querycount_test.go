package services

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/attendance"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// TestAttendanceService_Search_AuthQueryCount fija el 3→1 de la autorización:
// existencia del team + owner + rol salen de una sola lectura, así que Search
// totaliza 2 queries (auth + búsqueda) con team existente y 1 si no existe.
// Incluye la membresía con status inactive (deleted_at NULL), que el filtro
// viejo seguía autorizando: EffectiveTeamRole tiene que mantener esa paridad.
func TestAttendanceService_Search_AuthQueryCount(t *testing.T) {
	db := testutils.SetupTestDB(t)

	newUser := func(name, email, dni string) *dbs.User {
		t.Helper()
		user := &dbs.User{Name: name, Surname: "QC", Email: email, DNI: dni,
			BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
		require.NoError(t, db.Create(user).Error)
		return user
	}
	owner := newUser("Owner", "att-qc-owner@test.com", "94000001")
	runner := newUser("Runner", "att-qc-runner@test.com", "94000002")
	outsider := newUser("Outsider", "att-qc-outsider@test.com", "94000003")
	team := &dbs.Team{Name: "att_qc_team", MaxMembers: 20, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	require.NoError(t, db.Create(&dbs.TeamUser{
		TeamID: team.ID, UserID: runner.ID, RoleInTeam: "corredor",
		Status: "inactive", AssignmentDate: time.Now(),
	}).Error)
	session := &dbs.SessionInstance{Name: "att qc session"}
	require.NoError(t, db.Create(session).Error)
	require.NoError(t, db.Create(&dbs.Attendance{
		TeamID: team.ID, TrainingSessionID: session.ID, UserID: owner.ID, Source: "qr",
	}).Error)

	queries := 0
	svc := NewAttendanceService(daos.NewAttendanceDao(countingDB(t, db, &queries)), nil, nil, nil, "")
	teamID := team.ID

	t.Run("owner: auth + búsqueda son 2 queries", func(t *testing.T) {
		queries = 0
		atts, err := svc.Search(nil, owner.ID, attendance.SearchFilters{TeamID: &teamID})

		require.NoError(t, err)
		require.Len(t, atts, 1)
		assert.Equal(t, 2, queries)
	})

	t.Run("corredor con membresía status inactive sigue autorizado", func(t *testing.T) {
		queries = 0
		atts, err := svc.Search(nil, runner.ID, attendance.SearchFilters{TeamID: &teamID})

		require.NoError(t, err)
		assert.Empty(t, atts, "un corredor solo ve sus propias asistencias")
		assert.Equal(t, 2, queries)
	})

	t.Run("no miembro: una sola query y forbidden", func(t *testing.T) {
		queries = 0
		_, err := svc.Search(nil, outsider.ID, attendance.SearchFilters{TeamID: &teamID})

		require.ErrorIs(t, err, ErrForbiddenAttendance)
		assert.Equal(t, 1, queries)
	})

	t.Run("team inexistente: una sola query y 404", func(t *testing.T) {
		queries = 0
		missing := int64(999999)
		_, err := svc.Search(nil, owner.ID, attendance.SearchFilters{TeamID: &missing})

		require.ErrorIs(t, err, ErrTeamNotFound)
		assert.Equal(t, 1, queries)
	})
}

// TestAttendanceService_TeamSoftDeleted_MantieneRolY404 fija la paridad del team
// soft-deleteado: Search sigue respondiendo 404 (teamExists=false), pero las
// escrituras conservan el rol de team_users en la autorización y fallan después
// por la sesión/team, no como "no entrenador".
func TestAttendanceService_TeamSoftDeleted_MantieneRolY404(t *testing.T) {
	db := testutils.SetupTestDB(t)

	coach := &dbs.User{Name: "Coach", Surname: "Borrado", Email: "att-delteam-coach@test.com", DNI: "94000010",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(coach).Error)
	runner := &dbs.User{Name: "Runner", Surname: "Borrado", Email: "att-delteam-runner@test.com", DNI: "94000011",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(runner).Error)
	deletedAt := time.Now()
	team := &dbs.Team{Name: "att_delteam", MaxMembers: 20, OwnerID: 999999, DeletedAt: &deletedAt}
	require.NoError(t, db.Create(team).Error)
	require.NoError(t, db.Create(&dbs.TeamUser{
		TeamID: team.ID, UserID: coach.ID, RoleInTeam: "entrenador",
		Status: "active", AssignmentDate: time.Now(),
	}).Error)

	svc := NewAttendanceService(daos.NewAttendanceDao(db), nil, nil, nil, "")

	role, err := svc.(*attendanceService).teamRoleFor(nil, team.ID, coach.ID)
	require.NoError(t, err)
	assert.Equal(t, "entrenador", role, "el rol sobrevive al team borrado")

	_, _, err = svc.BulkSaveAttendance(nil, coach.ID, team.ID, 42, []int64{runner.ID})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTeamNotFound)
	assert.False(t, errors.Is(err, ErrAttendanceNotTrainer), "la auth no debe rechazar al entrenador por el team borrado")

	teamID := team.ID
	_, err = svc.Search(nil, coach.ID, attendance.SearchFilters{TeamID: &teamID})
	require.ErrorIs(t, err, ErrTeamNotFound, "Search sigue 404")
}
