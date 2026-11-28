package services

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/trainingplan"
	"simple-arq-golang/cmd/api/testutils"
)

type mockTrainingPlanDao struct {
	createFn      func(ctx *gin.Context, p *dbs.TrainingPlan) error
	findByIDFn    func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error)
	findByOwnerFn func(ctx *gin.Context, ownerID int64) ([]dbs.TrainingPlan, error)
	updateFn      func(ctx *gin.Context, p *dbs.TrainingPlan) error
	deleteFn      func(ctx *gin.Context, id int64) error
}

func (m *mockTrainingPlanDao) Create(ctx *gin.Context, p *dbs.TrainingPlan) error {
	if m.createFn != nil {
		return m.createFn(ctx, p)
	}
	p.ID = 1
	return nil
}
func (m *mockTrainingPlanDao) FindByID(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *mockTrainingPlanDao) FindByOwner(ctx *gin.Context, ownerID int64) ([]dbs.TrainingPlan, error) {
	if m.findByOwnerFn != nil {
		return m.findByOwnerFn(ctx, ownerID)
	}
	return nil, nil
}
func (m *mockTrainingPlanDao) Update(ctx *gin.Context, p *dbs.TrainingPlan) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, p)
	}
	return nil
}
func (m *mockTrainingPlanDao) Delete(ctx *gin.Context, id int64) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

type mockPlanDayDao struct {
	findByPlanFn     func(ctx *gin.Context, planID int64) ([]dbs.PlanActivity, error)
	findByPlanIDsFn  func(ctx *gin.Context, planIDs []int64) ([]dbs.PlanActivity, error)
	replaceForPlanFn func(ctx *gin.Context, planID int64, rows []dbs.PlanActivity) error
}

func (m *mockPlanDayDao) FindByPlan(ctx *gin.Context, planID int64) ([]dbs.PlanActivity, error) {
	if m.findByPlanFn != nil {
		return m.findByPlanFn(ctx, planID)
	}
	return nil, nil
}
func (m *mockPlanDayDao) FindByPlanIDs(ctx *gin.Context, planIDs []int64) ([]dbs.PlanActivity, error) {
	if m.findByPlanIDsFn != nil {
		return m.findByPlanIDsFn(ctx, planIDs)
	}
	return nil, nil
}
func (m *mockPlanDayDao) ReplaceForPlan(ctx *gin.Context, planID int64, rows []dbs.PlanActivity) error {
	if m.replaceForPlanFn != nil {
		return m.replaceForPlanFn(ctx, planID, rows)
	}
	return nil
}

// validPlanDays: una actividad, día 2 ("Elongación") — ya no incluye ningún
// slot "rest": un plan válido de 2 días con UNA sola actividad (día 2) y el
// día 1 vacío es exactamente lo que design.md §7.3 describe como el caso
// normal, así que este helper ya no necesita rellenar el slot que no tiene
// contenido.
func validPlanDays() []trainingplan.PlanDaySlot {
	return []trainingplan.PlanDaySlot{
		oneActivitySlot(2, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")}),
	}
}

// oneActivitySlot: azúcar para el caso más común de estos tests (Tarea 10,
// shape anidado design.md §8.6) — un slot con una sola actividad.
func oneActivitySlot(seq int, activity trainingplan.PlanActivityPayload) trainingplan.PlanDaySlot {
	return trainingplan.PlanDaySlot{SequenceNo: seq, Activities: []trainingplan.PlanActivityPayload{activity}}
}

func strPtrTP(s string) *string { return &s }

func TestTrainingPlanService_Create_Success(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	resp, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 2, Days: validPlanDays()})

	require.NoError(t, err)
	assert.Equal(t, "Plan", resp.Name)
}

func TestTrainingPlanService_Create_TooFewDays(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 1, Days: []trainingplan.PlanDaySlot{
		oneActivitySlot(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")}),
	}})

	assert.ErrorIs(t, err, ErrPlanInvalidDayCount)
}

// TestTrainingPlanService_Create_SequenceGap: con day_count explícito,
// sequence_no puede tener huecos (design.md §7.3/Ruling D del plan) — un
// día de descanso ya no necesita ningún slot. 1 y 3 son válidos dentro de
// un plan de day_count:3; el día 2 simplemente no tiene actividades.
func TestTrainingPlanService_Create_SequenceGap(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 3, Days: []trainingplan.PlanDaySlot{
		oneActivitySlot(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")}),
		oneActivitySlot(3, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")}),
	}})

	require.NoError(t, err)
}

func TestTrainingPlanService_Create_TrainingWithoutSessionID(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 2, Days: []trainingplan.PlanDaySlot{
		oneActivitySlot(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "training"}),
	}})

	assert.ErrorIs(t, err, ErrPlanDayFieldMismatch)
}

func TestTrainingPlanService_Create_TrainingSessionNotFound(t *testing.T) {
	sessionDao := &mockSessionDao{findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Session, error) { return nil, nil }}
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, sessionDao, &mockGroupCalendarDao{})
	sessionID := int64(5)

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 2, Days: []trainingplan.PlanDaySlot{
		oneActivitySlot(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "training", SessionID: &sessionID}),
	}})

	assert.ErrorIs(t, err, ErrPlanSessionNotFound)
}

func TestTrainingPlanService_Create_OwnerMismatch(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 99, Name: "Plan", DayCount: 2, Days: validPlanDays()})

	assert.ErrorIs(t, err, ErrCatalogForbidden)
}

func TestTrainingPlanService_Update_PartialWithoutDays(t *testing.T) {
	existing := &dbs.TrainingPlan{ID: 1, OwnerID: 7, Name: "Viejo"}
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) { return existing, nil }}
	dayDaoCalled := false
	dayDao := &mockPlanDayDao{replaceForPlanFn: func(ctx *gin.Context, planID int64, rows []dbs.PlanActivity) error {
		dayDaoCalled = true
		return nil
	}}
	svc := NewTrainingPlanService(planDao, dayDao, &mockSessionDao{}, &mockGroupCalendarDao{})
	newName := "Nuevo"

	_, err := svc.Update(nil, 1, 7, trainingplan.TrainingPlanUpdateRequest{Name: &newName})

	require.NoError(t, err)
	assert.False(t, dayDaoCalled, "no debería tocar los días si no vinieron en el body")
}

func TestTrainingPlanService_Delete_Forbidden(t *testing.T) {
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) {
		return &dbs.TrainingPlan{ID: id, OwnerID: 99}, nil
	}}
	svc := NewTrainingPlanService(planDao, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	err := svc.Delete(nil, 1, 7)

	assert.ErrorIs(t, err, ErrCatalogForbidden)
}

func TestTrainingPlanService_Delete_ClearsSourcePlan(t *testing.T) {
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) {
		return &dbs.TrainingPlan{ID: id, OwnerID: 7}, nil
	}}
	cleared := false
	calDao := &mockGroupCalendarDao{clearSourcePlanFn: func(ctx *gin.Context, planID int64) error {
		cleared = true
		return nil
	}}
	svc := NewTrainingPlanService(planDao, &mockPlanDayDao{}, &mockSessionDao{}, calDao)

	err := svc.Delete(nil, 1, 7)

	require.NoError(t, err)
	assert.True(t, cleared)
}

func TestTrainingPlanService_Create_InvalidDayKind(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 2, Days: []trainingplan.PlanDaySlot{
		oneActivitySlot(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "not-a-kind"}),
	}})

	assert.ErrorIs(t, err, ErrPlanInvalidDayKind)
}

func TestTrainingPlanService_Create_InvalidTimeFormat(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})
	presencial := true
	badTime := "25:99"
	validTime := "20:00"
	loc := &trainingplan.Location{Lat: 1, Lng: 2}

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 2, Days: []trainingplan.PlanDaySlot{
		oneActivitySlot(2, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación"), DefaultPresencial: &presencial, DefaultTimeFrom: &badTime, DefaultTimeTo: &validTime, DefaultLocation: loc}),
	}})

	assert.ErrorIs(t, err, ErrPlanInvalidTimeFormat)
}

func TestTrainingPlanService_Create_TimeToBeforeFrom(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})
	presencial := true
	timeFrom := "20:00"
	timeTo := "19:00"
	loc := &trainingplan.Location{Lat: 1, Lng: 2}

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 2, Days: []trainingplan.PlanDaySlot{
		oneActivitySlot(2, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación"), DefaultPresencial: &presencial, DefaultTimeFrom: &timeFrom, DefaultTimeTo: &timeTo, DefaultLocation: loc}),
	}})

	assert.ErrorIs(t, err, ErrPlanInvalidTimeRange)
}

func TestTrainingPlanService_Create_DefaultPresencialSuccess_RoundTripsThroughGet(t *testing.T) {
	var stored []dbs.PlanActivity
	var createdPlan *dbs.TrainingPlan
	planDao := &mockTrainingPlanDao{
		createFn: func(ctx *gin.Context, p *dbs.TrainingPlan) error {
			p.ID = 1
			createdPlan = p
			return nil
		},
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) {
			return createdPlan, nil
		},
	}
	dayDao := &mockPlanDayDao{
		replaceForPlanFn: func(ctx *gin.Context, planID int64, rows []dbs.PlanActivity) error {
			// simulate DB assigning IDs and persisting rows
			for i := range rows {
				rows[i].ID = int64(i + 1)
				rows[i].PlanID = planID
			}
			stored = rows
			return nil
		},
		findByPlanFn: func(ctx *gin.Context, planID int64) ([]dbs.PlanActivity, error) {
			return stored, nil
		},
	}
	svc := NewTrainingPlanService(planDao, dayDao, &mockSessionDao{}, &mockGroupCalendarDao{})
	presencial := true
	validTimeFrom := "07:30"
	validTimeTo := "08:30"
	label := "Plaza Central"
	loc := &trainingplan.Location{Lat: -34.6, Lng: -58.4, Label: &label}

	resp, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{OwnerID: 7, Name: "Plan", DayCount: 2, Days: []trainingplan.PlanDaySlot{
		oneActivitySlot(2, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación"), DefaultPresencial: &presencial, DefaultTimeFrom: &validTimeFrom, DefaultTimeTo: &validTimeTo, DefaultLocation: loc}),
	}})

	require.NoError(t, err)
	require.Len(t, resp.Days, 1)
	require.Len(t, resp.Days[0].Activities, 1)
	presencialDay := resp.Days[0].Activities[0]
	assert.True(t, presencialDay.DefaultPresencial)
	require.NotNil(t, presencialDay.DefaultTimeFrom)
	assert.Equal(t, validTimeFrom, *presencialDay.DefaultTimeFrom)
	require.NotNil(t, presencialDay.DefaultTimeTo)
	assert.Equal(t, validTimeTo, *presencialDay.DefaultTimeTo)
	require.NotNil(t, presencialDay.DefaultLocation)
	assert.Equal(t, loc.Lat, presencialDay.DefaultLocation.Lat)
	assert.Equal(t, loc.Lng, presencialDay.DefaultLocation.Lng)
	require.NotNil(t, presencialDay.DefaultLocation.Label)
	assert.Equal(t, label, *presencialDay.DefaultLocation.Label)

	// Confirm the same data round-trips through Get too.
	got, err := svc.Get(nil, resp.ID)
	require.NoError(t, err)
	require.Len(t, got.Days, 1)
	require.Len(t, got.Days[0].Activities, 1)
	assert.True(t, got.Days[0].Activities[0].DefaultPresencial)
	require.NotNil(t, got.Days[0].Activities[0].DefaultTimeFrom)
	assert.Equal(t, validTimeFrom, *got.Days[0].Activities[0].DefaultTimeFrom)
	require.NotNil(t, got.Days[0].Activities[0].DefaultTimeTo)
	assert.Equal(t, validTimeTo, *got.Days[0].Activities[0].DefaultTimeTo)
}

func TestTrainingPlanService_Get_NotFound(t *testing.T) {
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) { return nil, nil }}
	svc := NewTrainingPlanService(planDao, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Get(nil, 1)

	assert.ErrorIs(t, err, ErrPlanNotFound)
}

func TestTrainingPlanService_Get_Success(t *testing.T) {
	existing := &dbs.TrainingPlan{ID: 1, OwnerID: 7, Name: "Plan", DayCount: 1}
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) { return existing, nil }}
	dayDao := &mockPlanDayDao{findByPlanFn: func(ctx *gin.Context, planID int64) ([]dbs.PlanActivity, error) {
		return []dbs.PlanActivity{{ID: 1, PlanID: planID, SequenceNo: 1, Kind: "other", OtherName: strPtrTP("Elongación")}}, nil
	}}
	svc := NewTrainingPlanService(planDao, dayDao, &mockSessionDao{}, &mockGroupCalendarDao{})

	resp, err := svc.Get(nil, 1)

	require.NoError(t, err)
	assert.Equal(t, "Plan", resp.Name)
	assert.Equal(t, 1, resp.DayCount)
	require.Len(t, resp.Days, 1)
	require.Len(t, resp.Days[0].Activities, 1)
	assert.Equal(t, "other", resp.Days[0].Activities[0].Kind)
}

func TestTrainingPlanService_List_Success(t *testing.T) {
	plans := []dbs.TrainingPlan{
		{ID: 1, OwnerID: 7, Name: "Plan A"},
		{ID: 2, OwnerID: 7, Name: "Plan B"},
	}
	planDao := &mockTrainingPlanDao{findByOwnerFn: func(ctx *gin.Context, ownerID int64) ([]dbs.TrainingPlan, error) { return plans, nil }}
	dayDao := &mockPlanDayDao{findByPlanIDsFn: func(ctx *gin.Context, planIDs []int64) ([]dbs.PlanActivity, error) {
		days := make([]dbs.PlanActivity, 0, len(planIDs))
		for _, planID := range planIDs {
			days = append(days, dbs.PlanActivity{ID: planID, PlanID: planID, SequenceNo: 1, Kind: "other", OtherName: strPtrTP("Elongación")})
		}
		return days, nil
	}}
	svc := NewTrainingPlanService(planDao, dayDao, &mockSessionDao{}, &mockGroupCalendarDao{})

	resp, err := svc.List(nil, 7)

	require.NoError(t, err)
	require.Len(t, resp, 2)
	assert.Equal(t, "Plan A", resp[0].Name)
	assert.Equal(t, "Plan B", resp[1].Name)
}

func TestTrainingPlanService_List_Empty(t *testing.T) {
	planDao := &mockTrainingPlanDao{findByOwnerFn: func(ctx *gin.Context, ownerID int64) ([]dbs.TrainingPlan, error) { return nil, nil }}
	svc := NewTrainingPlanService(planDao, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	resp, err := svc.List(nil, 7)

	require.NoError(t, err)
	assert.Empty(t, resp)
}

func TestTrainingPlanService_Clone_Success_DoesNotAffectOriginal(t *testing.T) {
	original := &dbs.TrainingPlan{ID: 1, OwnerID: 7, Name: "Plan Original", DayCount: 2}
	originalDays := []dbs.PlanActivity{
		{ID: 10, PlanID: 1, SequenceNo: 1, Kind: "other", OtherName: strPtrTP("Descanso activo")},
		{ID: 11, PlanID: 1, SequenceNo: 2, Kind: "other", OtherName: strPtr("Elongación")},
	}
	var createdClone *dbs.TrainingPlan
	var clonedRows []dbs.PlanActivity
	planDao := &mockTrainingPlanDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) {
			if id == 1 {
				return original, nil
			}
			return createdClone, nil
		},
		createFn: func(ctx *gin.Context, p *dbs.TrainingPlan) error {
			p.ID = 2
			createdClone = p
			return nil
		},
	}
	dayDao := &mockPlanDayDao{
		findByPlanFn: func(ctx *gin.Context, planID int64) ([]dbs.PlanActivity, error) {
			if planID == 1 {
				return originalDays, nil
			}
			return clonedRows, nil
		},
		replaceForPlanFn: func(ctx *gin.Context, planID int64, rows []dbs.PlanActivity) error {
			for i := range rows {
				rows[i].ID = int64(100 + i)
				rows[i].PlanID = planID
			}
			clonedRows = rows
			return nil
		},
	}
	svc := NewTrainingPlanService(planDao, dayDao, &mockSessionDao{}, &mockGroupCalendarDao{})

	resp, err := svc.Clone(nil, 1, 7)

	require.NoError(t, err)
	assert.Equal(t, "Plan Original (copia)", resp.Name)
	assert.NotEqual(t, original.ID, resp.ID)
	assert.Equal(t, 2, resp.DayCount, "el clon conserva el day_count del original, no lo deriva de las filas")
	require.Len(t, resp.Days, 2)

	// Original plan/days remain untouched.
	assert.Equal(t, "Plan Original", original.Name)
	assert.Len(t, originalDays, 2)
	assert.Equal(t, int64(10), originalDays[0].ID)
}

func TestTrainingPlanService_Clone_NotFound(t *testing.T) {
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) { return nil, nil }}
	svc := NewTrainingPlanService(planDao, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Clone(nil, 1, 7)

	assert.ErrorIs(t, err, ErrPlanNotFound)
}

func TestTrainingPlanService_Clone_Forbidden(t *testing.T) {
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) {
		return &dbs.TrainingPlan{ID: id, OwnerID: 99}, nil
	}}
	svc := NewTrainingPlanService(planDao, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Clone(nil, 1, 7)

	assert.ErrorIs(t, err, ErrCatalogForbidden)
}

// ---------------------------------------------------------------------------
// Tarea 9 (asignaciones-multiples-por-dia): sin "rest", plan_activities y
// day_count. Los 6 tests del brief.
// ---------------------------------------------------------------------------

// persistUserTP crea un User mínimo para los tests DB-backed de este
// archivo — mismo patrón que calendar_service_test.go (cada archivo de test
// de este paquete arma el suyo, no hay un helper compartido todavía).
func persistUserTP(t *testing.T, db *gorm.DB, email, dni string) *dbs.User {
	t.Helper()
	user := &dbs.User{
		Name: "Test", Surname: "Owner", Email: email, DNI: dni,
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
	}
	require.NoError(t, db.Create(user).Error)
	return user
}

// TestValidateKind_RestRechazado: "rest" ya no es un kind válido — un
// CreateAssignment con ese kind devuelve error de validación.
func TestValidateKind_RestRechazado(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(time.Now(), calendar.CalendarDayRequest{Kind: "rest"}))

	assert.ErrorIs(t, err, ErrCalendarInvalidKind)
}

// TestPlanActivity_DosEnElMismoSequenceNo: un plan con dos actividades en el
// MISMO sequence_no (un solo slot, dos elementos en Activities, design.md
// §8.6) se guarda y se lee con las dos (design.md §7.5 — sequence_no ya no
// es único por plan).
func TestPlanActivity_DosEnElMismoSequenceNo(t *testing.T) {
	db := testutils.SetupTestDB(t)
	planDao := daos.NewTrainingPlanDao(db)
	dayDao := daos.NewPlanActivityDao(db)
	owner := persistUserTP(t, db, "plan-activity-dos@test.com", "70000001")
	svc := NewTrainingPlanService(planDao, dayDao, &mockSessionDao{}, &mockGroupCalendarDao{})

	resp, err := svc.Create(nil, owner.ID, trainingplan.TrainingPlanRequest{
		OwnerID: owner.ID, Name: "Plan con dos actividades el día 1", DayCount: 2,
		Days: []trainingplan.PlanDaySlot{
			{SequenceNo: 1, Activities: []trainingplan.PlanActivityPayload{
				{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")},
				{Position: 2, Kind: "other", OtherName: strPtrTP("Núcleo")},
			}},
		},
	})

	require.NoError(t, err)
	require.Len(t, resp.Days, 1, "un solo slot (sequence_no 1), con las dos actividades agrupadas")
	assert.Equal(t, 1, resp.Days[0].SequenceNo)
	require.Len(t, resp.Days[0].Activities, 2)

	got, err := svc.Get(nil, resp.ID)
	require.NoError(t, err)
	require.Len(t, got.Days, 1)
	require.Len(t, got.Days[0].Activities, 2, "las dos actividades del mismo sequence_no se leen de vuelta")
}

// TestPlanActivity_SequenceNoConHuecos: un plan de day_count:7 con
// actividades solo en 1 y 3 se guarda; los días 2 y 4-7 quedan sin slot.
func TestPlanActivity_SequenceNoConHuecos(t *testing.T) {
	db := testutils.SetupTestDB(t)
	planDao := daos.NewTrainingPlanDao(db)
	dayDao := daos.NewPlanActivityDao(db)
	owner := persistUserTP(t, db, "plan-activity-huecos@test.com", "70000002")
	svc := NewTrainingPlanService(planDao, dayDao, &mockSessionDao{}, &mockGroupCalendarDao{})

	resp, err := svc.Create(nil, owner.ID, trainingplan.TrainingPlanRequest{
		OwnerID: owner.ID, Name: "Plan con huecos", DayCount: 7,
		Days: []trainingplan.PlanDaySlot{
			oneActivitySlot(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")}),
			oneActivitySlot(3, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Núcleo")}),
		},
	})

	require.NoError(t, err)
	require.Len(t, resp.Days, 2, "solo hay slot para 1 y 3 — 2 y 4..7 quedan sin slot, no con uno 'rest'")
	assert.Equal(t, 1, resp.Days[0].SequenceNo)
	assert.Equal(t, 3, resp.Days[1].SequenceNo)
	assert.Equal(t, 7, resp.DayCount)
}

// TestDayCount_NoSeDerivaDeLasFilas: un plan con day_count:7 y actividades
// solo hasta sequence_no:5 se lee con day_count:7, no 5. Es el bug que la
// columna existe para evitar (design.md §7.5).
func TestDayCount_NoSeDerivaDeLasFilas(t *testing.T) {
	db := testutils.SetupTestDB(t)
	planDao := daos.NewTrainingPlanDao(db)
	dayDao := daos.NewPlanActivityDao(db)
	owner := persistUserTP(t, db, "plan-daycount-norow@test.com", "70000003")
	svc := NewTrainingPlanService(planDao, dayDao, &mockSessionDao{}, &mockGroupCalendarDao{})

	resp, err := svc.Create(nil, owner.ID, trainingplan.TrainingPlanRequest{
		OwnerID: owner.ID, Name: "Plan de 7 días, última fila en 5", DayCount: 7,
		Days: []trainingplan.PlanDaySlot{
			oneActivitySlot(5, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")}),
		},
	})

	require.NoError(t, err)
	assert.Equal(t, 7, resp.DayCount, "day_count tiene que seguir siendo 7, no max(sequence_no)=5")

	got, err := svc.Get(nil, resp.ID)
	require.NoError(t, err)
	assert.Equal(t, 7, got.DayCount, "el Get también tiene que devolver el day_count autoritativo, no derivado")
}

// TestDayCount_FueraDeRango_422: day_count:1 y day_count:32 se rechazan.
func TestDayCount_FueraDeRango_422(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, errTooFew := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{
		OwnerID: 7, Name: "Plan muy corto", DayCount: 1,
		Days: []trainingplan.PlanDaySlot{oneActivitySlot(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")})},
	})
	assert.ErrorIs(t, errTooFew, ErrPlanInvalidDayCount)

	_, errTooMany := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{
		OwnerID: 7, Name: "Plan muy largo", DayCount: 32,
		Days: []trainingplan.PlanDaySlot{oneActivitySlot(1, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")})},
	})
	assert.ErrorIs(t, errTooMany, ErrPlanInvalidDayCount)
}

// TestSequenceNoMayorQueDayCount_422: un sequence_no fuera de 1..day_count
// se rechaza, aunque day_count en sí sea válido.
func TestSequenceNoMayorQueDayCount_422(t *testing.T) {
	svc := NewTrainingPlanService(&mockTrainingPlanDao{}, &mockPlanDayDao{}, &mockSessionDao{}, &mockGroupCalendarDao{})

	_, err := svc.Create(nil, 7, trainingplan.TrainingPlanRequest{
		OwnerID: 7, Name: "Plan con sequence_no fuera de rango", DayCount: 5,
		Days: []trainingplan.PlanDaySlot{oneActivitySlot(6, trainingplan.PlanActivityPayload{Position: 1, Kind: "other", OtherName: strPtrTP("Elongación")})},
	})

	assert.ErrorIs(t, err, ErrPlanInvalidSequence)
}
