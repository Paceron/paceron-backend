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
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/trainingplan"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/testutils"
	"simple-arq-golang/cmd/api/utils"
	"simple-arq-golang/cmd/api/utils/gametime"
)

type mockTrainingPlanService struct {
	createFn func(ctx *gin.Context, callerID int64, req trainingplan.TrainingPlanRequest) (*trainingplan.TrainingPlanResponse, error)
	getFn    func(ctx *gin.Context, id int64) (*trainingplan.TrainingPlanResponse, error)
	listFn   func(ctx *gin.Context, ownerID int64) ([]trainingplan.TrainingPlanResponse, error)
	updateFn func(ctx *gin.Context, id, callerID int64, req trainingplan.TrainingPlanUpdateRequest) (*trainingplan.TrainingPlanResponse, error)
	deleteFn func(ctx *gin.Context, id, callerID int64) error
	cloneFn  func(ctx *gin.Context, id, callerID int64) (*trainingplan.TrainingPlanResponse, error)
}

func (m *mockTrainingPlanService) Create(ctx *gin.Context, callerID int64, req trainingplan.TrainingPlanRequest) (*trainingplan.TrainingPlanResponse, error) {
	return m.createFn(ctx, callerID, req)
}
func (m *mockTrainingPlanService) Get(ctx *gin.Context, id int64) (*trainingplan.TrainingPlanResponse, error) {
	return m.getFn(ctx, id)
}
func (m *mockTrainingPlanService) List(ctx *gin.Context, ownerID int64) ([]trainingplan.TrainingPlanResponse, error) {
	return m.listFn(ctx, ownerID)
}
func (m *mockTrainingPlanService) Update(ctx *gin.Context, id, callerID int64, req trainingplan.TrainingPlanUpdateRequest) (*trainingplan.TrainingPlanResponse, error) {
	return m.updateFn(ctx, id, callerID, req)
}
func (m *mockTrainingPlanService) Delete(ctx *gin.Context, id, callerID int64) error {
	return m.deleteFn(ctx, id, callerID)
}
func (m *mockTrainingPlanService) Clone(ctx *gin.Context, id, callerID int64) (*trainingplan.TrainingPlanResponse, error) {
	return m.cloneFn(ctx, id, callerID)
}

func setupTrainingPlanRouter(svc services.TrainingPlanServiceInterface, authUserID int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(utils.AuthUserIDKey, authUserID)
		c.Next()
	})
	ctrl := NewTrainingPlanController(svc)
	r.POST("/training-plans", ctrl.Create)
	r.GET("/training-plans/:id", ctrl.Get)
	r.GET("/training-plans", ctrl.List)
	r.PUT("/training-plans/:id", ctrl.Update)
	r.DELETE("/training-plans/:id", ctrl.Delete)
	r.POST("/training-plans/:id/clone", ctrl.Clone)
	return r
}

func TestTrainingPlanController_Create_Success(t *testing.T) {
	svc := &mockTrainingPlanService{createFn: func(ctx *gin.Context, callerID int64, req trainingplan.TrainingPlanRequest) (*trainingplan.TrainingPlanResponse, error) {
		return &trainingplan.TrainingPlanResponse{ID: 1, Name: req.Name}, nil
	}}
	router := setupTrainingPlanRouter(svc, 7)
	body, _ := json.Marshal(trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 2, Days: []trainingplan.PlanDaySlot{
		oneActivitySlotTPController(2, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTPController("Elongación")}),
	}})
	req := httptest.NewRequest(http.MethodPost, "/training-plans", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)
}

func TestTrainingPlanController_Create_InvalidDayCount(t *testing.T) {
	svc := &mockTrainingPlanService{createFn: func(ctx *gin.Context, callerID int64, req trainingplan.TrainingPlanRequest) (*trainingplan.TrainingPlanResponse, error) {
		return nil, services.ErrPlanInvalidDayCount
	}}
	router := setupTrainingPlanRouter(svc, 7)
	body, _ := json.Marshal(trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 1, Days: []trainingplan.PlanDaySlot{
		oneActivitySlotTPController(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTPController("Elongación")}),
	}})
	req := httptest.NewRequest(http.MethodPost, "/training-plans", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestTrainingPlanController_Update_Partial(t *testing.T) {
	svc := &mockTrainingPlanService{updateFn: func(ctx *gin.Context, id, callerID int64, req trainingplan.TrainingPlanUpdateRequest) (*trainingplan.TrainingPlanResponse, error) {
		return &trainingplan.TrainingPlanResponse{ID: id, Name: *req.Name}, nil
	}}
	router := setupTrainingPlanRouter(svc, 7)
	body, _ := json.Marshal(trainingplan.TrainingPlanUpdateRequest{Name: strPtrTPController("Nuevo nombre")})
	req := httptest.NewRequest(http.MethodPut, "/training-plans/1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

// ErrCatalogForbidden = el guard owner del service (audit authz task 6).
func TestTrainingPlanController_Create_Forbidden(t *testing.T) {
	svc := &mockTrainingPlanService{createFn: func(ctx *gin.Context, callerID int64, req trainingplan.TrainingPlanRequest) (*trainingplan.TrainingPlanResponse, error) {
		return nil, services.ErrCatalogForbidden
	}}
	router := setupTrainingPlanRouter(svc, 7)
	body, _ := json.Marshal(trainingplan.TrainingPlanRequest{OwnerID: 99, Name: "Plan ajeno", DayCount: 2, Days: []trainingplan.PlanDaySlot{
		oneActivitySlotTPController(2, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTPController("Elongación")}),
	}})
	req := httptest.NewRequest(http.MethodPost, "/training-plans", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestTrainingPlanController_Update_Forbidden(t *testing.T) {
	svc := &mockTrainingPlanService{updateFn: func(ctx *gin.Context, id, callerID int64, req trainingplan.TrainingPlanUpdateRequest) (*trainingplan.TrainingPlanResponse, error) {
		return nil, services.ErrCatalogForbidden
	}}
	router := setupTrainingPlanRouter(svc, 7)
	body, _ := json.Marshal(trainingplan.TrainingPlanUpdateRequest{Name: strPtrTPController("X")})
	req := httptest.NewRequest(http.MethodPut, "/training-plans/1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestTrainingPlanController_Delete_Forbidden(t *testing.T) {
	svc := &mockTrainingPlanService{deleteFn: func(ctx *gin.Context, id, callerID int64) error {
		return services.ErrCatalogForbidden
	}}
	router := setupTrainingPlanRouter(svc, 7)
	req := httptest.NewRequest(http.MethodDelete, "/training-plans/1", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestTrainingPlanController_Delete_Success(t *testing.T) {
	svc := &mockTrainingPlanService{deleteFn: func(ctx *gin.Context, id, callerID int64) error { return nil }}
	router := setupTrainingPlanRouter(svc, 7)
	req := httptest.NewRequest(http.MethodDelete, "/training-plans/1", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestTrainingPlanController_Get_Success(t *testing.T) {
	svc := &mockTrainingPlanService{getFn: func(ctx *gin.Context, id int64) (*trainingplan.TrainingPlanResponse, error) {
		return &trainingplan.TrainingPlanResponse{ID: id, Name: "Plan"}, nil
	}}
	router := setupTrainingPlanRouter(svc, 7)
	req := httptest.NewRequest(http.MethodGet, "/training-plans/1", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestTrainingPlanController_Get_NotFound(t *testing.T) {
	svc := &mockTrainingPlanService{getFn: func(ctx *gin.Context, id int64) (*trainingplan.TrainingPlanResponse, error) {
		return nil, services.ErrPlanNotFound
	}}
	router := setupTrainingPlanRouter(svc, 7)
	req := httptest.NewRequest(http.MethodGet, "/training-plans/1", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestTrainingPlanController_List_Success(t *testing.T) {
	svc := &mockTrainingPlanService{listFn: func(ctx *gin.Context, ownerID int64) ([]trainingplan.TrainingPlanResponse, error) {
		return []trainingplan.TrainingPlanResponse{{ID: 1, OwnerID: ownerID, Name: "Plan"}}, nil
	}}
	router := setupTrainingPlanRouter(svc, 7)
	req := httptest.NewRequest(http.MethodGet, "/training-plans?owner_id=7", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestTrainingPlanController_List_InvalidOwnerID(t *testing.T) {
	svc := &mockTrainingPlanService{}
	router := setupTrainingPlanRouter(svc, 7)
	req := httptest.NewRequest(http.MethodGet, "/training-plans?owner_id=abc", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestTrainingPlanController_Clone_Success(t *testing.T) {
	svc := &mockTrainingPlanService{cloneFn: func(ctx *gin.Context, id, callerID int64) (*trainingplan.TrainingPlanResponse, error) {
		return &trainingplan.TrainingPlanResponse{ID: id + 1, Name: "Plan (copia)"}, nil
	}}
	router := setupTrainingPlanRouter(svc, 7)
	req := httptest.NewRequest(http.MethodPost, "/training-plans/1/clone", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)
}

func TestTrainingPlanController_Clone_Forbidden(t *testing.T) {
	svc := &mockTrainingPlanService{cloneFn: func(ctx *gin.Context, id, callerID int64) (*trainingplan.TrainingPlanResponse, error) {
		return nil, services.ErrCatalogForbidden
	}}
	router := setupTrainingPlanRouter(svc, 7)
	req := httptest.NewRequest(http.MethodPost, "/training-plans/1/clone", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func strPtrTPController(s string) *string { return &s }

// oneActivitySlotTPController: mismo azúcar que oneActivitySlot en el
// paquete services, reimplementado acá porque no está exportado.
func oneActivitySlotTPController(seq int, activity trainingplan.PlanActivityPayload) trainingplan.PlanDaySlot {
	return trainingplan.PlanDaySlot{SequenceNo: seq, Activities: []trainingplan.PlanActivityPayload{activity}}
}

// ---------------------------------------------------------------------------
// Tarea 10 (asignaciones-multiples-por-dia) — days anidado end-to-end:
// controller real + service real + DAOs reales contra Postgres de test.
// Esto es deliberado: un mockTrainingPlanService (como el resto de este
// archivo) solo prueba el ruteo HTTP, nunca el bind+validate+persist+leer
// del shape anidado en sí — que es justo lo que design.md §8.6 fija. Mismo
// patrón que calendar_controller_multi_db_test.go (dbRouter real sobre
// SetupTestDB).
// ---------------------------------------------------------------------------

// trainingPlanDBRouter monta un trainingPlanController real (sin mocks)
// sobre un trainingPlanService real, mismas rutas que url_mappings.go.
func trainingPlanDBRouter(svc services.TrainingPlanServiceInterface, authUserID int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(utils.AuthUserIDKey, authUserID)
		c.Next()
	})
	ctrl := NewTrainingPlanController(svc)
	r.POST("/training-plans", ctrl.Create)
	r.GET("/training-plans/:id", ctrl.Get)
	r.PUT("/training-plans/:id", ctrl.Update)
	return r
}

// tpOwner crea un User mínimo para los tests DB-backed de este archivo.
func tpOwner(t *testing.T, db *gorm.DB, tag string) *dbs.User {
	t.Helper()
	owner := &dbs.User{Name: "Task10", Surname: tag, Email: "task10-" + tag + "@test.com", DNI: "61010" + tag}
	owner.BirthDate = gametime.Today().AddDate(-30, 0, 0)
	owner.Password = "hashed"
	require.NoError(t, db.Create(owner).Error)
	return owner
}

// tpSession crea una Session de catálogo mínima, suficiente para que
// kind:"training" la encuentre vía SessionDao.FindByIDs.
func tpSession(t *testing.T, db *gorm.DB, ownerID int64, name string) *dbs.Session {
	t.Helper()
	session := &dbs.Session{OwnerID: ownerID, Name: name}
	require.NoError(t, db.Create(session).Error)
	return session
}

// newTrainingPlanDBService arma un trainingPlanService real con DAOs reales
// contra db.
func newTrainingPlanDBService(db *gorm.DB) services.TrainingPlanServiceInterface {
	return services.NewTrainingPlanService(
		daos.NewTrainingPlanDao(db),
		daos.NewPlanActivityDao(db),
		daos.NewSessionDao(db),
		daos.NewGroupAssignmentDao(db),
	)
}

// TestPostPlan_DaysAnidado_201: el body de §8.6 de la spec, textual en su
// shape (slots con sequence_no+activities, la segunda actividad del día 1
// con default_location), contra un POST real. 201, y el shape de vuelta
// tiene que ser el mismo anidado (Ruling A, Tarea 10) — nunca el array
// plano de antes.
func TestPostPlan_DaysAnidado_201(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := tpOwner(t, db, "postanidado")
	sessionA := tpSession(t, db, owner.ID, "Sesión A")
	sessionB := tpSession(t, db, owner.ID, "Sesión B")
	svc := newTrainingPlanDBService(db)
	router := trainingPlanDBRouter(svc, owner.ID)

	bodyJSON := `{
		"owner_id": ` + strconv.FormatInt(owner.ID, 10) + `,
		"name": "Base 4 semanas",
		"description": "plan de prueba",
		"day_count": 7,
		"days": [
			{ "sequence_no": 1, "activities": [
				{ "position": 1, "kind": "training", "session_id": ` + strconv.FormatInt(sessionA.ID, 10) + `,
				  "default_presencial": false, "default_time_from": "08:00", "default_time_to": "09:00" },
				{ "position": 2, "kind": "training", "session_id": ` + strconv.FormatInt(sessionB.ID, 10) + `,
				  "default_presencial": true, "default_time_from": "18:00", "default_time_to": "19:30",
				  "default_location": { "lat": -31.4, "lng": -64.2, "label": "Pista municipal" } }
			] },
			{ "sequence_no": 3, "activities": [] }
		]
	}`
	req := httptest.NewRequest(http.MethodPost, "/training-plans", bytes.NewReader([]byte(bodyJSON)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var resp trainingplan.TrainingPlanResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, 7, resp.DayCount, "day_count autoritativo, no derivado de las filas")
	// El slot vacío (sequence_no 3) no genera fila — Ruling C: equivalente a
	// omitirlo. Solo sequence_no 1 tiene contenido.
	require.Len(t, resp.Days, 1, "solo el día 1 tiene actividades; el slot vacío del día 3 no agrega una fila")
	assert.Equal(t, 1, resp.Days[0].SequenceNo)
	require.Len(t, resp.Days[0].Activities, 2, "las dos actividades del mismo slot viajan agrupadas, no aplanadas")
	assert.Equal(t, 1, resp.Days[0].Activities[0].Position)
	assert.Equal(t, 2, resp.Days[0].Activities[1].Position)
	assert.True(t, resp.Days[0].Activities[1].DefaultPresencial)
	require.NotNil(t, resp.Days[0].Activities[1].DefaultLocation)
	assert.Equal(t, "Pista municipal", *resp.Days[0].Activities[1].DefaultLocation.Label)
}

// TestGetPlan_DevuelveSlotsVacios: un plan de day_count:7 con actividades
// solo en el día 2 (día 3 queda sin ninguna fila) se lee con day_count:7 —
// el slot vacío del día 3 puede venir omitido o con activities:[] en la
// respuesta, las dos formas son equivalentes por contrato (Ruling C). Este
// test, igual que el brief, solo exige que si aparece sea con
// activities:[], y que el día 3 nunca contenga una actividad fantasma.
func TestGetPlan_DevuelveSlotsVacios(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := tpOwner(t, db, "getslotsvacios")
	svc := newTrainingPlanDBService(db)
	router := trainingPlanDBRouter(svc, owner.ID)

	createBody, _ := json.Marshal(trainingplan.TrainingPlanRequest{
		OwnerID: owner.ID, Name: "Plan con día 3 vacío", DayCount: 7,
		Days: []trainingplan.PlanDaySlot{
			oneActivitySlotTPController(2, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTPController("Elongación")}),
		},
	})
	createReq := httptest.NewRequest(http.MethodPost, "/training-plans", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var created trainingplan.TrainingPlanResponse
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))

	getReq := httptest.NewRequest(http.MethodGet, "/training-plans/"+strconv.FormatInt(created.ID, 10), nil)
	getRec := httptest.NewRecorder()

	router.ServeHTTP(getRec, getReq)

	require.Equal(t, http.StatusOK, getRec.Code, getRec.Body.String())
	var got trainingplan.TrainingPlanResponse
	require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &got))
	assert.Equal(t, 7, got.DayCount, "day_count sigue siendo 7, nunca derivado de las filas")
	for _, slot := range got.Days {
		if slot.SequenceNo == 3 {
			assert.Empty(t, slot.Activities, "si el día 3 aparece, tiene que ser con activities:[] — nunca una actividad fantasma")
		}
	}
	// El día 2 (el único con contenido real) tiene que seguir presente.
	found := false
	for _, slot := range got.Days {
		if slot.SequenceNo == 2 {
			found = true
			require.Len(t, slot.Activities, 1)
			assert.Equal(t, "Elongación", *slot.Activities[0].OtherName)
		}
	}
	assert.True(t, found, "el día 2, el único con actividades reales, tiene que aparecer en la respuesta")
}

// TestPutPlan_ReemplazaTodo: un PUT con un solo slot deja el plan con esa
// única actividad — Ruling D, el PUT es reemplazo de set completo, no
// parcial por actividad. El plan se crea con 2 actividades en 2 días
// distintos y el PUT lo reduce a una sola actividad en un día nuevo.
func TestPutPlan_ReemplazaTodo(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := tpOwner(t, db, "putreemplaza")
	svc := newTrainingPlanDBService(db)
	router := trainingPlanDBRouter(svc, owner.ID)

	createBody, _ := json.Marshal(trainingplan.TrainingPlanRequest{
		OwnerID: owner.ID, Name: "Plan a reemplazar", DayCount: 5,
		Days: []trainingplan.PlanDaySlot{
			oneActivitySlotTPController(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTPController("Elongación")}),
			oneActivitySlotTPController(4, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTPController("Núcleo")}),
		},
	})
	createReq := httptest.NewRequest(http.MethodPost, "/training-plans", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var created trainingplan.TrainingPlanResponse
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	require.Len(t, created.Days, 2, "arranca con actividades en 2 días distintos")

	newDayCount := 3
	otherName := "Yoga"
	updateBody, _ := json.Marshal(trainingplan.TrainingPlanUpdateRequest{
		DayCount: &newDayCount,
		Days: &[]trainingplan.PlanDaySlot{
			oneActivitySlotTPController(2, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: &otherName}),
		},
	})
	putReq := httptest.NewRequest(http.MethodPut, "/training-plans/"+strconv.FormatInt(created.ID, 10), bytes.NewReader(updateBody))
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()

	router.ServeHTTP(putRec, putReq)

	require.Equal(t, http.StatusOK, putRec.Code, putRec.Body.String())
	var updated trainingplan.TrainingPlanResponse
	require.NoError(t, json.Unmarshal(putRec.Body.Bytes(), &updated))
	assert.Equal(t, 3, updated.DayCount)
	require.Len(t, updated.Days, 1, "el PUT reemplaza el set entero: las dos actividades viejas desaparecen")
	assert.Equal(t, 2, updated.Days[0].SequenceNo)
	require.Len(t, updated.Days[0].Activities, 1)
	assert.Equal(t, "Yoga", *updated.Days[0].Activities[0].OtherName)

	// Confirmar también vía GET que el reemplazo quedó persistido, no solo
	// en la respuesta del PUT.
	getReq := httptest.NewRequest(http.MethodGet, "/training-plans/"+strconv.FormatInt(created.ID, 10), nil)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)
	require.Equal(t, http.StatusOK, getRec.Code)
	var got trainingplan.TrainingPlanResponse
	require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &got))
	require.Len(t, got.Days, 1)
	assert.Equal(t, 2, got.Days[0].SequenceNo)
}
