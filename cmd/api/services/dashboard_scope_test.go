package services

import (
	"errors"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// dashboardScopeFixture arma el scopeService con DAOs de memoria: el entrenador 10
// es dueño del equipo 29 (grupo 39), y el 77 es miembro de ese mismo grupo sin
// administrarlo. El dueño no tiene fila en group_users: el scope sale de
// teams.owner_id.
func dashboardScopeFixture(t *testing.T) DashboardScopeServiceInterface {
	t.Helper()
	groupDao := &mockGroupDao{
		findScopeByUserIDFn: func(ctx *gin.Context, userID int64) ([]daos.GroupScopeRow, error) {
			switch userID {
			case 10:
				return []daos.GroupScopeRow{{Group: dbs.Group{ID: 39, TeamID: 29, Name: "Grupo A"}, Owned: true}}, nil
			case 77:
				return []daos.GroupScopeRow{{Group: dbs.Group{ID: 39, TeamID: 29, Name: "Grupo A"}}}, nil
			}
			return nil, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Team, error) {
			out := make([]dbs.Team, 0, len(ids))
			for _, id := range ids {
				if id == 29 {
					out = append(out, dbs.Team{ID: 29, Name: "Paceron", OwnerID: 10})
				}
			}
			return out, nil
		},
	}
	return NewDashboardScopeService(groupDao, teamDao)
}

// El scope del entrenador son los grupos que administra (teams.owner_id == caller),
// no un user_roles: un user_roles sería otro concepto —poder ser entrenador sin
// tener grupos— y dejaría la pantalla vacía sin explicación.
func TestDashboardScope_EntrenadorVeSusEquiposYGrupos(t *testing.T) {
	scopeService := dashboardScopeFixture(t)

	scope, err := scopeService.Resolve(nil, 10)

	require.NoError(t, err)
	assert.Equal(t, int64(10), scope.CallerID)
	assert.Equal(t, []int64{29}, scope.TeamIDs())
	assert.Equal(t, []int64{39}, scope.GroupIDs())
	assert.True(t, scope.OwnsTeam(29))
	assert.True(t, scope.CanReadGroup(39))
	assert.False(t, scope.OwnsTeam(30))
	assert.False(t, scope.CanReadGroup(99))
	assert.Equal(t, []int64{39}, scope.GroupsForTeam(29))
	assert.Empty(t, scope.GroupsForTeam(30))
}

// El owner sin fila en group_users igual entra: el flag owned viene de la query
// de grupos, no de una membresía.
func TestDashboardScope_OwnerSinFilaEnGroupUsers(t *testing.T) {
	scope, err := dashboardScopeFixture(t).Resolve(nil, 10)

	require.NoError(t, err)
	assert.Equal(t, []int64{39}, scope.GroupIDs())
	assert.Equal(t, []int64{29}, scope.TeamIDs())
	assert.Contains(t, scope.OwnedGroupIDs, int64(39))
	assert.Contains(t, scope.OwnedTeamIDs, int64(29))
}

// El corredor entra al scope del equipo del que es miembro, pero el equipo NO pasa
// a OwnedTeamIDs: de ahí sale el 403 de leaderboard y comparaciones.
func TestDashboardScope_CorredorEntraPorMembresiaYNoEsDueño(t *testing.T) {
	scopeService := dashboardScopeFixture(t)

	scope, err := scopeService.Resolve(nil, 77)

	require.NoError(t, err)
	assert.Equal(t, []int64{29}, scope.TeamIDs(), "el equipo del grupo donde es miembro entra al scope")
	assert.Equal(t, []int64{39}, scope.GroupIDs())
	assert.False(t, scope.OwnsTeam(29), "ser miembro no es ser dueño")
	assert.True(t, scope.CanReadGroup(39))
	assert.Empty(t, scope.OwnedTeamIDs)
	assert.Empty(t, scope.OwnedGroupIDs)
}

// Miembro de un grupo de un equipo ajeno: el grupo entra sin owned.
func TestDashboardScope_MiembroDeGrupoDeTeamAjeno(t *testing.T) {
	groupDao := &mockGroupDao{
		findScopeByUserIDFn: func(ctx *gin.Context, userID int64) ([]daos.GroupScopeRow, error) {
			return []daos.GroupScopeRow{{Group: dbs.Group{ID: 40, TeamID: 30, Name: "Grupo B"}}}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Team, error) {
			return []dbs.Team{{ID: 30, Name: "Otra", OwnerID: 11}}, nil
		},
	}

	scope, err := NewDashboardScopeService(groupDao, teamDao).Resolve(nil, 77)

	require.NoError(t, err)
	assert.Equal(t, []int64{40}, scope.GroupIDs())
	assert.Equal(t, []int64{30}, scope.TeamIDs())
	assert.False(t, scope.OwnsTeam(30))
	assert.Empty(t, scope.OwnedGroupIDs)
}

// Un grupo mixto (owner y member a la vez) no se duplica y conserva owned.
func TestDashboardScope_GrupoMixtoNoSeDuplica(t *testing.T) {
	groupDao := &mockGroupDao{
		findScopeByUserIDFn: func(ctx *gin.Context, userID int64) ([]daos.GroupScopeRow, error) {
			return []daos.GroupScopeRow{{Group: dbs.Group{ID: 39, TeamID: 29, Name: "Grupo A"}, Owned: true}}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Team, error) {
			assert.Equal(t, []int64{29}, ids, "el equipo entra una sola vez")
			return []dbs.Team{{ID: 29, Name: "Paceron", OwnerID: 10}}, nil
		},
	}

	scope, err := NewDashboardScopeService(groupDao, teamDao).Resolve(nil, 10)

	require.NoError(t, err)
	assert.Equal(t, []int64{39}, scope.GroupIDs())
	assert.Equal(t, []int64{39}, scope.GroupsForTeam(29))
	assert.Contains(t, scope.OwnedGroupIDs, int64(39))
	assert.True(t, scope.OwnsTeam(29))
}

// Un grupo activo con membresía vigente cuyo team está soft-deleted sigue
// entrando al scope como huérfano: no aporta team ni owned, pero conserva la
// visibilidad que tenía antes del cambio.
func TestDashboardScope_GrupoDeTeamBorradoEntraPorMembresia(t *testing.T) {
	db := testutils.SetupTestDB(t)

	caller, ownGroup := task3OwnerGroup(t, db, "orphanown")
	_, orphanGroup := task3OwnerGroup(t, db, "orphanforeign")
	require.NoError(t, daos.NewGroupUserDao(db).Create(nil, &dbs.GroupUser{
		GroupID: orphanGroup.ID, UserID: caller.ID, DateStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}))
	require.NoError(t, db.Model(&dbs.Team{}).Where("id = ?", orphanGroup.TeamID).
		Update("deleted_at", time.Now()).Error)

	scope, err := NewDashboardScopeService(daos.NewGroupDao(db), daos.NewTeamDao(db)).Resolve(nil, caller.ID)

	require.NoError(t, err)
	assert.ElementsMatch(t, []int64{ownGroup.ID, orphanGroup.ID}, scope.GroupIDs())
	assert.Equal(t, []int64{ownGroup.TeamID}, scope.TeamIDs(), "el team borrado no entra a Teams")
	assert.Contains(t, scope.OwnedGroupIDs, ownGroup.ID)
	assert.NotContains(t, scope.OwnedGroupIDs, orphanGroup.ID)
	assert.NotContains(t, scope.OwnedTeamIDs, orphanGroup.TeamID)
	assert.True(t, scope.CanReadGroup(orphanGroup.ID), "el grupo huérfano sigue siendo legible")

	// La combinación exacta que rompía el P1: team propio activo + group_id
	// huérfano del scope. Si el huérfano no está en scope.Groups, resolveTeamGroup
	// cae al DAO y responde 403.
	svc := &dashboardService{scopeService: NewDashboardScopeService(daos.NewGroupDao(db), daos.NewTeamDao(db))}
	groupIDs, err := svc.resolveTeamGroup(nil, scope, &ownGroup.TeamID, &orphanGroup.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{orphanGroup.ID}, groupIDs)
}

func TestDashboardScope_SinVinculoNoTieneScope(t *testing.T) {
	scopeService := dashboardScopeFixture(t)

	scope, err := scopeService.Resolve(nil, 500)

	require.NoError(t, err)
	assert.Empty(t, scope.TeamIDs())
	assert.Empty(t, scope.GroupIDs())
	assert.False(t, scope.OwnsTeam(29))
	assert.False(t, scope.CanReadGroup(39))
}

// Los ids salen ordenados: el ORDER BY de las respuestas y de las queries no puede
// depender del recorrido de un map.
func TestDashboardScope_IdsOrdenados(t *testing.T) {
	scope := &DashboardScope{
		Teams:  map[int64]dbs.Team{30: {}, 29: {}, 28: {}},
		Groups: map[int64]dbs.Group{9: {}, 2: {}, 7: {}},
	}

	assert.Equal(t, []int64{28, 29, 30}, scope.TeamIDs())
	assert.Equal(t, []int64{2, 7, 9}, scope.GroupIDs())
}

// El scope no puede quedar medio armado en silencio: un error de lectura se
// propaga y no se devuelve un scope vacío que parece "no tenés datos".
func TestDashboardScope_ErrorDeLecturaSePropaga(t *testing.T) {
	boom := errors.New("boom")
	groupDao := &mockGroupDao{
		findScopeByUserIDFn: func(ctx *gin.Context, userID int64) ([]daos.GroupScopeRow, error) { return nil, boom },
	}
	teamDao := &mockTeamDao{
		findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Team, error) { return nil, boom },
	}

	scope, err := NewDashboardScopeService(groupDao, teamDao).Resolve(nil, 10)

	require.Error(t, err)
	assert.Nil(t, scope)
}

// Un error leyendo los equipos tampoco devuelve un scope parcial.
func TestDashboardScope_ErrorDeEquiposSePropaga(t *testing.T) {
	boom := errors.New("boom")
	groupDao := &mockGroupDao{
		findScopeByUserIDFn: func(ctx *gin.Context, userID int64) ([]daos.GroupScopeRow, error) {
			return []daos.GroupScopeRow{{Group: dbs.Group{ID: 39, TeamID: 29}, Owned: true}}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Team, error) { return nil, boom },
	}

	scope, err := NewDashboardScopeService(groupDao, teamDao).Resolve(nil, 10)

	require.Error(t, err)
	assert.Nil(t, scope)
}

// 2.1: el scope se resuelve con una query de grupos + un único FindByIDs de
// equipos. Sin grupos no se consulta teams.
func TestDashboardScope_ResuelveEquiposConUnSoloFindByIDs(t *testing.T) {
	teamFindByID, teamFindByIDs := 0, 0
	groupDao := &mockGroupDao{
		findScopeByUserIDFn: func(ctx *gin.Context, userID int64) ([]daos.GroupScopeRow, error) {
			return []daos.GroupScopeRow{
				{Group: dbs.Group{ID: 39, TeamID: 29, Name: "Grupo A"}, Owned: true},
				{Group: dbs.Group{ID: 40, TeamID: 30, Name: "Grupo B"}, Owned: true},
			}, nil
		},
	}
	teamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			teamFindByID++
			return nil, nil
		},
		findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Team, error) {
			teamFindByIDs++
			return []dbs.Team{
				{ID: 29, Name: "Paceron", OwnerID: 10},
				{ID: 30, Name: "Otra", OwnerID: 11},
			}, nil
		},
	}

	scope, err := NewDashboardScopeService(groupDao, teamDao).Resolve(nil, 10)

	require.NoError(t, err)
	assert.Equal(t, []int64{29, 30}, scope.TeamIDs())
	assert.True(t, scope.OwnsTeam(29))
	assert.True(t, scope.OwnsTeam(30), "ambos equipos cuelgan de grupos administrados")
	assert.Equal(t, 1, teamFindByIDs)
	assert.Equal(t, 0, teamFindByID)
}

// 2.1: dos queries con grupos (scope + teams) y una sola sin vínculo, sin
// inventar un FindByIDs vacío.
func TestDashboardScope_QueryCountDos(t *testing.T) {
	db := testutils.SetupTestDB(t)

	owner := &dbs.User{Name: "Scope", Surname: "QueryCount", Email: "scope-qc-owner@test.com", DNI: "60200001",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Scope QC team", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Scope QC group", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)

	member := &dbs.User{Name: "Scope", Surname: "Member", Email: "scope-qc-member@test.com", DNI: "60200002",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)}
	require.NoError(t, db.Create(member).Error)
	require.NoError(t, daos.NewGroupUserDao(db).Create(nil, &dbs.GroupUser{
		GroupID: group.ID, UserID: member.ID, DateStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}))

	counter := 0
	service := NewDashboardScopeService(daos.NewGroupDao(countingDB(t, db, &counter)), daos.NewTeamDao(countingDB(t, db, &counter)))

	_, err := service.Resolve(nil, owner.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, counter, "grupos + equipos")

	counter = 0
	_, err = service.Resolve(nil, member.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, counter, "el corredor resuelve grupos + equipos sin queries por membresía")

	counter = 0
	_, err = service.Resolve(nil, member.ID+10000)
	require.NoError(t, err)
	assert.Equal(t, 1, counter, "sin grupos no se consulta teams")
}
