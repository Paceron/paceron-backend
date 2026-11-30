package services

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dashboard"
	"simple-arq-golang/cmd/api/domains/dbs"
)

func TestDashboardService_SessionComparisonOwnerPuedeCompararMismoAtleta(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{
		{GroupID: 39, UserID: 1},
	}}
	configureSessionComparisonDAO(dao)
	request := sessionComparisonRequest(1, 1)
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		require.Len(t, filter.GroupIDs, 1)
		assert.Equal(t, int64(39), filter.GroupIDs[0])
		require.NotNil(t, filter.SessionInstanceID)
		assert.Equal(t, []int64{1}, filter.AthleteUserIDs)
		assert.Equal(t, []int64{8}, filter.ExerciseIDs)
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, 1)}, nil
	}

	response, err := service.SessionComparison(nil, dashboardOwnerID, request)

	require.NoError(t, err)
	assert.Equal(t, int64(501), response.A.SessionInstanceID)
	assert.Equal(t, int64(502), response.B.SessionInstanceID)
	assert.Equal(t, 12.0, *response.Delta.SpeedDeltaKph)
	assert.Equal(t, "Ana", response.A.AthleteName)
	assert.Equal(t, "Grupo A", response.A.GroupName)
}

func TestDashboardService_SessionComparisonOwnerPuedeCompararDosAtletas(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{
		{GroupID: 39, UserID: 1}, {GroupID: 39, UserID: 2},
	}}
	configureSessionComparisonDAO(dao)
	request := sessionComparisonRequest(1, 2)
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, filter.AthleteUserIDs[0])}, nil
	}

	response, err := service.SessionComparison(nil, dashboardOwnerID, request)

	require.NoError(t, err)
	assert.Equal(t, int64(1), response.A.AthleteUserID)
	assert.Equal(t, int64(2), response.B.AthleteUserID)
}

func TestDashboardService_SessionComparisonMemberSoloPuedeConsultarSusSeries(t *testing.T) {
	service, dao, _ := dashboardFixtureAs(t, 1, false)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, 1)}, nil
	}
	request := sessionComparisonRequest(1, 1)

	response, err := service.SessionComparison(nil, 1, request)

	require.NoError(t, err)
	assert.Equal(t, int64(1), response.A.AthleteUserID)
	request.B.AthleteUserID = 2
	response, err = service.SessionComparison(nil, 1, request)
	assert.Nil(t, response)
	assert.ErrorIs(t, err, ErrDashboardForbidden)
}

func TestDashboardService_SessionComparisonRechazaGrupoDeOtroTeam(t *testing.T) {
	service, dao, scopeService := dashboardFixture(t)
	scopeService.scope.Teams[30] = dbs.Team{ID: 30, Name: "Otro", OwnerID: dashboardOwnerID}
	scopeService.scope.Groups[40] = dbs.Group{ID: 40, TeamID: 30, Name: "Grupo B"}
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 40, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	request := sessionComparisonRequest(1, 1)
	request.B.GroupID = 40

	response, err := service.SessionComparison(nil, dashboardOwnerID, request)

	assert.Nil(t, response)
	assert.ErrorIs(t, err, ErrDashboardForbidden)
}

func TestDashboardService_SessionComparisonBFueraDeScopeNoDevuelveA(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, 1)}, nil
	}
	request := sessionComparisonRequest(1, 1)
	request.B.GroupID = 99

	response, err := service.SessionComparison(nil, dashboardOwnerID, request)

	assert.Nil(t, response)
	assert.ErrorIs(t, err, ErrDashboardForbidden)
}

func TestDashboardService_SessionComparisonValidaRangoAntesDeConsultarSeries(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	request := sessionComparisonRequest(1, 1)
	request.From = "2023-01-01"
	request.To = "2026-01-01"

	response, err := service.SessionComparison(nil, dashboardOwnerID, request)

	assert.Nil(t, response)
	assert.Equal(t, constants.ErrorCodeInvalidRange, paramErrorCode(t, err))
	assert.Equal(t, 0, dao.calls, "un rango rechazado no consulta catalogo ni series")
}

func TestDashboardService_SessionComparisonReferenciaSinFeedbackEsNotFound(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	dao.findSeriesFn = func(_ *gin.Context, _ daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		return nil, nil
	}

	response, err := service.SessionComparison(nil, dashboardOwnerID, sessionComparisonRequest(1, 1))

	assert.Nil(t, response)
	assert.ErrorIs(t, err, ErrDashboardNotFound)
}

func TestDashboardService_SessionComparisonRechazaEjercicioQueNoCoincideConLaSesion(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		if *filter.SessionInstanceID == 502 && filter.ExerciseIDs[0] == 9 {
			return nil, nil
		}
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, 1)}, nil
	}
	request := sessionComparisonRequest(1, 1)
	request.B.ExerciseID = 9

	response, err := service.SessionComparison(nil, dashboardOwnerID, request)

	assert.Nil(t, response)
	assert.ErrorIs(t, err, ErrDashboardNotFound)
}

func TestDashboardService_SessionComparisonRechazaSessionIDAjeno(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		if *filter.SessionInstanceID == 999 {
			return nil, nil
		}
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, 1)}, nil
	}
	request := sessionComparisonRequest(1, 1)
	request.B.SessionInstanceID = 999

	response, err := service.SessionComparison(nil, dashboardOwnerID, request)

	assert.Nil(t, response)
	assert.ErrorIs(t, err, ErrDashboardNotFound)
}

func TestDashboardService_SessionComparisonPropagaRangoAInstanciasLegacy(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	var legacyFrom, legacyTo time.Time
	dao.unlinkedFn = func(_ *gin.Context, _ []int64, from, to time.Time) ([]daos.UnlinkedExerciseInstance, error) {
		legacyFrom, legacyTo = from, to
		return nil, nil
	}
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, 1)}, nil
	}

	_, err := service.SessionComparison(nil, dashboardOwnerID, sessionComparisonRequest(1, 1))

	require.NoError(t, err)
	assert.Equal(t, "2026-09-01", legacyFrom.Format("2006-01-02"), "el rango de la comparación llega al DAO de legacy")
	assert.Equal(t, "2026-09-30", legacyTo.Format("2006-01-02"))
}

func configureSessionComparisonDAO(dao *mockDashboardDao) {
	dao.catalogByIDFn = func(_ *gin.Context, id int64) (*daos.DashboardCatalogExercises, error) {
		return &daos.DashboardCatalogExercises{
			ID: id, OwnerID: dashboardOwnerID, Name: "Ritmo", Kind: string(constants.ExerciseKindRitmoContinuo),
		}, nil
	}
	dao.unlinkedFn = func(_ *gin.Context, _ []int64, _, _ time.Time) ([]daos.UnlinkedExerciseInstance, error) {
		return nil, nil
	}
}
func sessionComparisonRequest(athleteA, athleteB int64) dashboard.SessionComparisonRequest {
	return dashboard.SessionComparisonRequest{
		TeamID: 29,
		From:   "2026-09-01",
		To:     "2026-09-30",
		A: &dashboard.SessionExerciseRef{
			GroupID: 39, AthleteUserID: athleteA, SessionInstanceID: 501, ExerciseID: 8,
		},
		B: &dashboard.SessionExerciseRef{
			GroupID: 39, AthleteUserID: athleteB, SessionInstanceID: 502, ExerciseID: 8,
		},
	}
}

func sessionComparisonDAOrow(sessionID, athleteID int64) daos.DashboardSeriesRow {
	distance := 1000.0
	duration := int64(60_000)
	if sessionID == 502 {
		duration = 50_000
	}
	rpe := int16(6)
	return daos.DashboardSeriesRow{
		FeedbackID: sessionID, SessionInstanceID: sessionID, SessionDate: time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC),
		AthleteUserID: athleteID, SetNumber: 1, Kind: string(constants.ExerciseKindRitmoContinuo),
		DurationMs: &duration, ActiveDurationMs: &duration, DistanceMeters: &distance, RPE: &rpe,
		HasRunnerSession: true,
	}
}

// Con el mismo grupo, ejercicio y atleta los dos lados comparten catálogo,
// instancias legacy, membresías y nombre: cada lectura se hace una sola vez.
// Las series siguen siendo una consulta por lado (cada una con su filtro).
func TestDashboardService_SessionComparison_ComparteCargaEntreLados(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	groupUsers := &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	service.groupUserDao = groupUsers
	users := service.userDao.(*mockDashboardUserDao)

	catalogCalls := 0
	dao.catalogByIDFn = func(_ *gin.Context, id int64) (*daos.DashboardCatalogExercises, error) {
		catalogCalls++
		assert.Equal(t, int64(8), id)
		return &daos.DashboardCatalogExercises{
			ID: id, OwnerID: dashboardOwnerID, Name: "Ritmo", Kind: string(constants.ExerciseKindRitmoContinuo),
		}, nil
	}
	unlinkedCalls := 0
	dao.unlinkedFn = func(_ *gin.Context, groupIDs []int64, _, _ time.Time) ([]daos.UnlinkedExerciseInstance, error) {
		unlinkedCalls++
		assert.Equal(t, []int64{39}, groupIDs)
		return nil, nil
	}
	seriesCalls := 0
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		seriesCalls++
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, filter.AthleteUserIDs[0])}, nil
	}

	response, err := service.SessionComparison(nil, dashboardOwnerID, sessionComparisonRequest(1, 1))

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, 2, seriesCalls, "una consulta de series por lado")
	assert.Equal(t, 1, catalogCalls, "el mismo ejercicio se resuelve una sola vez")
	assert.Equal(t, 1, unlinkedCalls, "las instancias legacy se leen una vez por grupos+rango")
	assert.Equal(t, 1, groupUsers.findByGroupIDsCalls, "las membresías se leen una vez")
	assert.Equal(t, 1, users.findNamesByIDsCalls, "el mismo atleta resuelve su nombre una sola vez")
	assert.ElementsMatch(t, []int64{1}, users.lastNameIDs)
	assert.Equal(t, 4, dao.calls, "catálogo + legacy + 2 series")
}

// Cuando A y B usan grupos/ejercicios/atletas distintos no hay nada que reusar:
// cada lado consulta en su paso original (sin prefetch cruzado).
func TestDashboardService_SessionComparison_LadosDistintosNoCompartenLecturas(t *testing.T) {
	service, dao, scopeService := dashboardFixture(t)
	scopeService.scope.Groups[40] = dbs.Group{ID: 40, TeamID: 29, Name: "Grupo B"}
	groupUsers := &mockDashboardGroupUserDao{members: []dbs.GroupUser{
		{GroupID: 39, UserID: 1}, {GroupID: 40, UserID: 2},
	}}
	service.groupUserDao = groupUsers
	users := service.userDao.(*mockDashboardUserDao)
	catalogIDs := []int64{}
	dao.catalogByIDFn = func(_ *gin.Context, id int64) (*daos.DashboardCatalogExercises, error) {
		catalogIDs = append(catalogIDs, id)
		kind := constants.ExerciseKindRitmoContinuo
		if id == 9 {
			kind = constants.ExerciseKindVelocidadDistancia
		}
		return &daos.DashboardCatalogExercises{ID: id, OwnerID: dashboardOwnerID, Name: "Ejercicio", Kind: string(kind)}, nil
	}
	unlinkedCalls := 0
	dao.unlinkedFn = func(_ *gin.Context, _ []int64, _, _ time.Time) ([]daos.UnlinkedExerciseInstance, error) {
		unlinkedCalls++
		return nil, nil
	}
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, filter.AthleteUserIDs[0])}, nil
	}
	request := sessionComparisonRequest(1, 2)
	request.B.GroupID = 40
	request.B.ExerciseID = 9

	response, err := service.SessionComparison(nil, dashboardOwnerID, request)

	require.NoError(t, err)
	assert.Equal(t, int64(39), response.A.GroupID)
	assert.Equal(t, int64(40), response.B.GroupID)
	assert.Equal(t, int64(9), response.B.ExerciseID)
	assert.Equal(t, []int64{8, 9}, catalogIDs)
	assert.Equal(t, 2, unlinkedCalls, "grupos distintos no comparten la lectura legacy")
	assert.Equal(t, 2, groupUsers.findByGroupIDsCalls, "grupos distintos no comparten membresías")
	assert.Equal(t, 2, users.findNamesByIDsCalls, "atletas distintos resuelven su nombre por lado")
	assert.Equal(t, 6, dao.calls, "2 catálogos + 2 legacy + 2 series")
}

// Regresión: A válido y B con error de autorización/validación no debe pagar ni
// propagar una lectura de datos de B que fallaría. El orden es A completo → B
// completo; el cache no adelanta consultas del lado B.
func TestDashboardService_SessionComparison_ErrorDeBNoSeTapaConLecturaDeB(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	catalogIDs := []int64{}
	dao.catalogByIDFn = func(_ *gin.Context, id int64) (*daos.DashboardCatalogExercises, error) {
		catalogIDs = append(catalogIDs, id)
		if id == 9 {
			return nil, errors.New("db caída en catálogo de B")
		}
		return &daos.DashboardCatalogExercises{
			ID: id, OwnerID: dashboardOwnerID, Name: "Ritmo", Kind: string(constants.ExerciseKindRitmoContinuo),
		}, nil
	}
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		return []daos.DashboardSeriesRow{sessionComparisonDAOrow(*filter.SessionInstanceID, filter.AthleteUserIDs[0])}, nil
	}

	t.Run("B fuera de scope", func(t *testing.T) {
		catalogIDs = nil
		request := sessionComparisonRequest(1, 1)
		request.B.ExerciseID = 9
		request.B.GroupID = 99

		response, err := service.SessionComparison(nil, dashboardOwnerID, request)

		assert.Nil(t, response)
		assert.ErrorIs(t, err, ErrDashboardForbidden)
		assert.NotContains(t, err.Error(), "db caída")
		assert.Equal(t, []int64{8}, catalogIDs, "B no llega a consultar su catálogo")
	})

	t.Run("B con parámetro inválido", func(t *testing.T) {
		catalogIDs = nil
		request := sessionComparisonRequest(1, 1)
		request.B.ExerciseID = 9
		request.B.SessionInstanceID = 0

		response, err := service.SessionComparison(nil, dashboardOwnerID, request)

		assert.Nil(t, response)
		assert.Equal(t, constants.ErrorCodeInvalidRange, paramErrorCode(t, err))
		assert.Equal(t, []int64{8}, catalogIDs)
	})

	t.Run("B con atleta fuera del grupo", func(t *testing.T) {
		catalogIDs = nil
		request := sessionComparisonRequest(1, 2)
		request.B.ExerciseID = 9

		response, err := service.SessionComparison(nil, dashboardOwnerID, request)

		assert.Nil(t, response)
		var outOfScope *DashboardAthleteOutOfScope
		require.ErrorAs(t, err, &outOfScope)
		assert.Equal(t, int64(2), outOfScope.AthleteUserID)
		assert.Equal(t, []int64{8}, catalogIDs, "B no llega a consultar su catálogo")
	})
}

// Paridad del payload completo: el service arma cada lado con los mismos
// contextos y filas que la capa de dominio, así que el JSON es idéntico.
func TestDashboardService_SessionComparison_ParidadJSON(t *testing.T) {
	service, dao, _ := dashboardFixture(t)
	service.groupUserDao = &mockDashboardGroupUserDao{members: []dbs.GroupUser{{GroupID: 39, UserID: 1}}}
	configureSessionComparisonDAO(dao)
	rowsA := []daos.DashboardSeriesRow{sessionComparisonDAOrow(501, 1)}
	rowsB := []daos.DashboardSeriesRow{sessionComparisonDAOrow(502, 1)}
	dao.findSeriesFn = func(_ *gin.Context, filter daos.DashboardScopeFilter) ([]daos.DashboardSeriesRow, error) {
		if *filter.SessionInstanceID == 501 {
			return rowsA, nil
		}
		return rowsB, nil
	}

	response, err := service.SessionComparison(nil, dashboardOwnerID, sessionComparisonRequest(1, 1))

	require.NoError(t, err)
	expectedA := dashboard.BuildSessionComparisonSide(dashboard.SessionComparisonContext{
		TeamID: 29, GroupID: 39, GroupName: "Grupo A", AthleteUserID: 1,
		AthleteName: "Ana", AthleteSurname: "Gómez", SessionInstanceID: 501,
		ExerciseID: 8, ExerciseName: "Ritmo",
	}, mapSeriesRows(rowsA))
	expectedB := dashboard.BuildSessionComparisonSide(dashboard.SessionComparisonContext{
		TeamID: 29, GroupID: 39, GroupName: "Grupo A", AthleteUserID: 1,
		AthleteName: "Ana", AthleteSurname: "Gómez", SessionInstanceID: 502,
		ExerciseID: 8, ExerciseName: "Ritmo",
	}, mapSeriesRows(rowsB))
	expected := dashboard.BuildSessionComparison(expectedA, expectedB)
	expectedJSON, err := json.Marshal(expected)
	require.NoError(t, err)
	actualJSON, err := json.Marshal(response)
	require.NoError(t, err)
	assert.JSONEq(t, string(expectedJSON), string(actualJSON))

	require.NotNil(t, response.Delta.SpeedDeltaKph)
	assert.Equal(t, 12.0, *response.Delta.SpeedDeltaKph)
	assert.Equal(t, "b_minus_a", response.Delta.Direction)
	assert.Equal(t, "Ana", response.A.AthleteName)
	assert.Equal(t, "2026-09-15", response.B.SessionDate)
	require.Len(t, response.A.Series, 1)
}
