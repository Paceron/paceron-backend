package controllers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/trainingplan"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/testutils"
	"simple-arq-golang/cmd/api/utils"
	"simple-arq-golang/cmd/api/utils/gametime"
)

// ---------------------------------------------------------------------------
// Finding 1 del review de la Tarea 4: la evidencia de "tres POST en el mismo
// día coexisten con position 1/2/3" vivía solo a nivel servicio
// (TestCreateAssignment_TresEnElMismoDia, calendar_service_multi_test.go) o
// detrás de un mock en el controller (TestPostAssignment_201, un solo POST,
// position=1 hardcodeado en el stub). Ninguna de las dos prueba que la capa
// HTTP de este task plomea correctamente múltiples creates.
//
// Este archivo monta un calendarController REAL sobre un calendarService REAL
// (misma fábrica multiDBService que ya usa calendar_service_multi_db_test.go
// para sus tests de integración) contra Postgres de test real, con las rutas
// registradas en el mismo orden que url_mappings.go, y dispara tres POST
// secuenciales por HTTP contra la misma fecha.
//
// Se modela igual que calendar_service_multi_db_test.go: usa
// testutils.SetupTestDB (skip limpio sin TEST_DB_HOST) y task3OwnerGroup /
// calendarTestDate / multiDBService, todos ya definidos en el paquete
// services — por eso este archivo vive en controllers/ pero importa services
// para reusar esas piezas en vez de duplicarlas.
// ---------------------------------------------------------------------------

// dbRouter monta un calendarController real (sin mocks) sobre el service real
// pasado, con el mismo orden de registro de rutas que url_mappings.go.
func dbRouter(svc services.CalendarServiceInterface, authUserID int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(utils.AuthUserIDKey, authUserID)
		c.Next()
	})
	ctrl := NewCalendarController(svc)
	r.GET("/groups/:id/calendar", ctrl.GetRange)
	r.POST("/groups/:id/calendar", ctrl.PostAssignment)
	r.PUT("/groups/:id/calendar/assignments/:assignmentId", ctrl.PutAssignment)
	r.DELETE("/groups/:id/calendar/assignments/:assignmentId", ctrl.DeleteAssignment)
	r.DELETE("/groups/:id/calendar/:date", ctrl.ClearDay)
	return r
}

// dbOwnerGroup crea un owner+team+group reales contra la DB de test. Mismo
// shape que task3OwnerGroup (services package) pero vive acá para no exportar
// ese helper fuera de services sólo para este test.
func dbOwnerGroup(t *testing.T, db *gorm.DB, tag string) (*dbs.User, *dbs.Group) {
	t.Helper()
	owner := &dbs.User{Name: "Task4Multi", Surname: tag, Email: "task4-multi-" + tag + "@test.com", DNI: "60990" + tag}
	owner.BirthDate = gametime.Today().AddDate(-30, 0, 0)
	owner.Password = "hashed"
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Task4Multi " + tag + " team", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Task4Multi " + tag + " group", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	return owner, group
}

// dbSession crea una sesión de catálogo instanciable (con un ejercicio), que
// es lo que un POST kind=training necesita para no fallar por falta de
// instancia. Mismo shape que multiDBSession en services, reimplementado acá
// porque ese helper no está exportado.
func dbSession(t *testing.T, db *gorm.DB, ownerID int64, name string) *dbs.Session {
	t.Helper()
	exercise := &dbs.Exercise{OwnerID: ownerID, Name: name + " ej", Kind: "running"}
	require.NoError(t, db.Create(exercise).Error)
	session := &dbs.Session{OwnerID: ownerID, Name: name}
	require.NoError(t, db.Create(session).Error)
	require.NoError(t, db.Create(&dbs.SessionExercise{SessionID: session.ID, ExerciseID: exercise.ID, Role: "main"}).Error)
	return session
}

// multiHTTPFixtureBodies son los tres POST a emitir, en orden. Mismo shape
// que multiFixtureRequests() de calendar_service_multi_test.go (deliberado:
// one `other` sin horario, one `training` async sin horario, one `training`
// presencial 18:00-19:30) — NO dos presenciales superpuestas, porque una
// tarea posterior en este plan agrega un rechazo duro a presenciales
// superpuestas dentro de un mismo grupo y fixtures superpuestas harían
// fallar este test recién cuando esa tarea aterrice.
func multiHTTPFixtureBodies(sessionAsyncID, sessionPresencialID int64) []calendar.CalendarDayRequest {
	charla := "charla de nutrición"
	presencial := true
	from, to := "18:00", "19:30"
	return []calendar.CalendarDayRequest{
		{Kind: "other", OtherName: &charla},
		{Kind: "training", SessionID: &sessionAsyncID},
		{
			Kind: "training", SessionID: &sessionPresencialID, IsPresencial: &presencial,
			TimeFrom: &from, TimeTo: &to,
			Location: &trainingplan.Location{Lat: -31.42, Lng: -64.19, Label: calStrPtrCtrl("Pista municipal")},
		},
	}
}

func calStrPtrCtrl(s string) *string { return &s }

// TestPostAssignment_TresEnElMismoDia_DB es la evidencia que faltaba (Finding
// 1 del review): tres POST /groups/:id/calendar HTTP reales, contra un
// controller real + service real + Postgres de test real, en la misma fecha,
// y una lectura por GET que confirma que las tres coexisten con position
// 1/2/3 e ids distintos, en el orden sin-horario-primero que GetRange
// garantiza (§8.5).
func TestPostAssignment_TresEnElMismoDia_DB(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := dbOwnerGroup(t, db, "post3")
	sessionAsync := dbSession(t, db, owner.ID, "async post3")
	sessionPresencial := dbSession(t, db, owner.ID, "presencial post3")
	svc := multiDBServiceCtrl(db)
	router := dbRouter(svc, owner.ID)
	date := gametime.Today().AddDate(0, 0, 10).Format("2006-01-02")

	var createdIDs []int64
	for i, fixture := range multiHTTPFixtureBodies(sessionAsync.ID, sessionPresencial.ID) {
		fixture.Date = &date
		payload, err := json.Marshal(fixture)
		require.NoError(t, err, "fixture %d", i)
		req := httptest.NewRequest(http.MethodPost, "/groups/"+strconv.FormatInt(group.ID, 10)+"/calendar", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusCreated, rec.Code, "POST %d: body=%s", i, rec.Body.String())
		var parsed calendar.CalendarDayResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &parsed), "POST %d", i)
		require.NotZero(t, parsed.ID, "POST %d debe devolver un id real", i)
		createdIDs = append(createdIDs, parsed.ID)
	}

	// Tres ids distintos devueltos por los tres POST.
	require.Len(t, createdIDs, 3)
	assert.NotEqual(t, createdIDs[0], createdIDs[1])
	assert.NotEqual(t, createdIDs[1], createdIDs[2])
	assert.NotEqual(t, createdIDs[0], createdIDs[2])

	// La prueba real de multiplicidad: un GET del rango devuelve las tres
	// filas, con position exactamente 1/2/3 e ids que coinciden con los
	// devueltos por cada POST, en el orden sin-horario-primero que GetRange
	// garantiza (los dos primeros POST no llevan horario, el tercero sí).
	getReq := httptest.NewRequest(http.MethodGet, "/groups/"+strconv.FormatInt(group.ID, 10)+"/calendar?from="+date+"&to="+date, nil)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)

	require.Equal(t, http.StatusOK, getRec.Code, "GET body=%s", getRec.Body.String())
	var listado []calendar.CalendarDayResponse
	require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &listado))
	require.Len(t, listado, 3, "las tres asignaciones del día deben coexistir")

	gotIDs := map[int64]bool{}
	for _, item := range listado {
		assert.False(t, gotIDs[item.ID], "id %d repetido en el GET", item.ID)
		gotIDs[item.ID] = true
	}
	assert.Len(t, gotIDs, 3, "tres ids distintos en el GET")
	for _, wantID := range createdIDs {
		assert.True(t, gotIDs[wantID], "id %d devuelto por un POST no aparece en el GET", wantID)
	}

	// Position exactamente 1, 2, 3 en el orden devuelto por el GET.
	require.Len(t, listado, 3)
	assert.Equal(t, 1, listado[0].Position)
	assert.Equal(t, 2, listado[1].Position)
	assert.Equal(t, 3, listado[2].Position)

	// Orden sin-horario-primero (§8.5): los dos primeros (other, training
	// async) no llevan horario; el tercero (training presencial) sí.
	assert.Nil(t, listado[0].TimeFrom)
	assert.Nil(t, listado[1].TimeFrom)
	require.NotNil(t, listado[2].TimeFrom)
	assert.Equal(t, "18:00", *listado[2].TimeFrom)

	// Y los tres ids del GET, en ese mismo orden posicional, son exactamente
	// los ids devueltos por cada POST en el orden en que se emitieron
	// (other=1er POST, training async=2do POST, presencial=3er POST) — la
	// posición asignada por el servicio (MaxPosition+1) coincide con el
	// orden de creación real vía HTTP, no sólo a nivel servicio.
	assert.Equal(t, createdIDs[0], listado[0].ID)
	assert.Equal(t, createdIDs[1], listado[1].ID)
	assert.Equal(t, createdIDs[2], listado[2].ID)
}

// multiDBServiceCtrl es la misma fábrica que multiDBService en
// calendar_service_multi_db_test.go (package services), reimplementada acá
// porque ese helper no está exportado fuera de su paquete.
func multiDBServiceCtrl(db *gorm.DB) services.CalendarServiceInterface {
	return services.NewCalendarService(
		daos.NewGroupAssignmentDao(db), daos.NewGroupDao(db), daos.NewTeamDao(db),
		daos.NewGroupUserDao(db), nil, daos.NewTrainingPlanDao(db), daos.NewPlanActivityDao(db),
		daos.NewSessionDao(db), db)
}
