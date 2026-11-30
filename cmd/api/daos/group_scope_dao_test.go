package daos

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// El owner no necesita fila en group_users: el scope sale de teams.owner_id.
func TestGroupDao_FindScopeByUserID_OwnerSinMembresia(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := persistUser(db, "scope-owner-nomem@test.com", "60100001")
	team := testTeam(db, "equipo_scope_owner_nomem", owner.ID)
	group := testGroup(db, "grupo_scope_owner_nomem", team.ID)

	rows, err := NewGroupDao(db).FindScopeByUserID(nil, owner.ID)

	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, group.ID, rows[0].ID)
	assert.Equal(t, team.ID, rows[0].TeamID)
	assert.True(t, rows[0].Owned, "el grupo cuelga de un equipo propio")
}

// Ser miembro de un grupo de un equipo ajeno entra al scope sin marcarlo owned.
func TestGroupDao_FindScopeByUserID_MiembroDeTeamAjeno(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := persistUser(db, "scope-foreign-owner@test.com", "60100002")
	member := persistUser(db, "scope-foreign-member@test.com", "60100003")
	team := testTeam(db, "equipo_scope_foreign", owner.ID)
	group := testGroup(db, "grupo_scope_foreign", team.ID)
	require.NoError(t, NewGroupUserDao(db).Create(nil, &dbs.GroupUser{
		GroupID: group.ID, UserID: member.ID, DateStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}))

	rows, err := NewGroupDao(db).FindScopeByUserID(nil, member.ID)

	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, group.ID, rows[0].ID)
	assert.False(t, rows[0].Owned, "ser miembro no es ser dueño")
}

// Grupos mixtos: propio y ajeno conviven ordenados por id, cada uno con su flag.
func TestGroupDao_FindScopeByUserID_GruposMixtos(t *testing.T) {
	db := testutils.SetupTestDB(t)
	caller := persistUser(db, "scope-mixed-caller@test.com", "60100004")
	otherOwner := persistUser(db, "scope-mixed-other@test.com", "60100005")

	ownTeam := testTeam(db, "equipo_scope_mixed_own", caller.ID)
	ownGroup := testGroup(db, "grupo_scope_mixed_own", ownTeam.ID)

	otherTeam := testTeam(db, "equipo_scope_mixed_other", otherOwner.ID)
	otherGroup := testGroup(db, "grupo_scope_mixed_other", otherTeam.ID)
	require.NoError(t, NewGroupUserDao(db).Create(nil, &dbs.GroupUser{
		GroupID: otherGroup.ID, UserID: caller.ID, DateStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}))

	rows, err := NewGroupDao(db).FindScopeByUserID(nil, caller.ID)

	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, ownGroup.ID, rows[0].ID)
	assert.True(t, rows[0].Owned)
	assert.Equal(t, otherGroup.ID, rows[1].ID)
	assert.False(t, rows[1].Owned)
}

// Un owner que además tiene fila en group_users no duplica el grupo.
func TestGroupDao_FindScopeByUserID_SinDuplicados(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := persistUser(db, "scope-dup-owner@test.com", "60100006")
	team := testTeam(db, "equipo_scope_dup", owner.ID)
	group := testGroup(db, "grupo_scope_dup", team.ID)
	require.NoError(t, NewGroupUserDao(db).Create(nil, &dbs.GroupUser{
		GroupID: group.ID, UserID: owner.ID, DateStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}))

	rows, err := NewGroupDao(db).FindScopeByUserID(nil, owner.ID)

	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.True(t, rows[0].Owned)
}

// Membresías vencidas o soft-deleted, grupos borrados y grupos ajenos sin
// membresía quedan fuera del scope. Un grupo activo con membresía vigente entra
// aunque su team esté soft-deleted (huérfano, owned=false).
func TestGroupDao_FindScopeByUserID_FiltraInactivos(t *testing.T) {
	db := testutils.SetupTestDB(t)
	caller := persistUser(db, "scope-inactive-caller@test.com", "60100007")
	otherOwner := persistUser(db, "scope-inactive-other@test.com", "60100008")
	groupUserDao := NewGroupUserDao(db)
	past := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	foreignTeam := testTeam(db, "equipo_scope_inactive_foreign", otherOwner.ID)

	expiredGroup := testGroup(db, "grupo_scope_inactive_expired", foreignTeam.ID)
	end := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, groupUserDao.Create(nil, &dbs.GroupUser{
		GroupID: expiredGroup.ID, UserID: caller.ID, DateStart: past, DateEnd: &end,
	}))

	deletedMembershipGroup := testGroup(db, "grupo_scope_inactive_delmem", foreignTeam.ID)
	membership := &dbs.GroupUser{GroupID: deletedMembershipGroup.ID, UserID: caller.ID, DateStart: past}
	require.NoError(t, groupUserDao.Create(nil, membership))
	require.NoError(t, db.Model(&dbs.GroupUser{}).Where("id = ?", membership.ID).
		Update("deleted_at", time.Now()).Error)

	deletedGroup := testGroup(db, "grupo_scope_inactive_delgroup", foreignTeam.ID)
	require.NoError(t, groupUserDao.Create(nil, &dbs.GroupUser{
		GroupID: deletedGroup.ID, UserID: caller.ID, DateStart: past,
	}))
	require.NoError(t, db.Model(&dbs.Group{}).Where("id = ?", deletedGroup.ID).
		Update("deleted_at", time.Now()).Error)

	// Grupo huérfano: team soft-deleted, pero el grupo y la membresía siguen
	// activos. Dos membresías de la misma persona (reingreso) tampoco duplican.
	deletedTeam := testTeam(db, "equipo_scope_inactive_delteam", otherOwner.ID)
	orphanGroup := testGroup(db, "grupo_scope_inactive_delteam", deletedTeam.ID)
	require.NoError(t, groupUserDao.Create(nil, &dbs.GroupUser{
		GroupID: orphanGroup.ID, UserID: caller.ID, DateStart: past,
	}))
	require.NoError(t, db.Create(&dbs.GroupUser{
		GroupID: orphanGroup.ID, UserID: caller.ID, DateStart: past.AddDate(0, 1, 0),
	}).Error)
	require.NoError(t, db.Model(&dbs.Team{}).Where("id = ?", deletedTeam.ID).
		Update("deleted_at", time.Now()).Error)

	// Grupo ajeno activo sin membresía: no entra.
	_ = testGroup(db, "grupo_scope_inactive_nomember", foreignTeam.ID)

	rows, err := NewGroupDao(db).FindScopeByUserID(nil, caller.ID)

	require.NoError(t, err)
	require.Len(t, rows, 1, "solo el grupo huérfano con membresía vigente")
	assert.Equal(t, orphanGroup.ID, rows[0].ID)
	assert.False(t, rows[0].Owned, "un team soft-deleted nunca es owned")
}

func TestGroupDao_FindScopeByUserID_DBError(t *testing.T) {
	db := testutils.SetupTestDB(t)
	failing := testutils.FailingDB(t, db, nthFail("select", 1))

	_, err := NewGroupDao(failing).FindScopeByUserID(nil, 1)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error finding dashboard scope groups")
}
