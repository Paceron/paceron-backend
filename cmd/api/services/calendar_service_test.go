package services

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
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

type mockGroupCalendarDao struct {
	// writeFn intercepta la escritura de UNA fila, sea inserción o update: los
	// tests que solo capturan "la fila guardada" no necesitan distinguirlas.
	writeFn                    func(ctx *gin.Context, day *dbs.GroupAssignment) error
	insertManyFn               func(ctx *gin.Context, rows []*dbs.GroupAssignment) ([]*dbs.GroupAssignment, error)
	updateByIDFn               func(ctx *gin.Context, row *dbs.GroupAssignment) error
	getByIDFn                  func(ctx *gin.Context, id int64) (*dbs.GroupAssignment, error)
	maxPositionFn              func(ctx *gin.Context, groupID int64, date time.Time) (int, error)
	deleteByIDFn               func(ctx *gin.Context, id int64) error
	findByGroupAndDateFn       func(ctx *gin.Context, groupID int64, date time.Time) (*dbs.GroupAssignment, error)
	findByGroupAndRangeFn      func(ctx *gin.Context, groupID int64, from, to time.Time) ([]dbs.GroupAssignment, error)
	findForGroupsInRangeFn     func(ctx *gin.Context, groupIDs []int64, from, to time.Time) ([]dbs.GroupAssignment, error)
	findPresencialForGroupsFn  func(ctx *gin.Context, groupIDs []int64, dates []time.Time) ([]dbs.GroupAssignment, error)
	deleteFn                   func(ctx *gin.Context, groupID int64, date time.Time) error
	deleteByDatesFn            func(ctx *gin.Context, groupID int64, dates []time.Time) error
	findNextForGroupsByKindFn  func(ctx *gin.Context, groupIDs []int64, kind string, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error)
	findNextForGroupsByKindsFn func(ctx *gin.Context, groupIDs []int64, kinds []string, today time.Time, nowHHMM string) ([]dbs.GroupAssignment, error)
	findNextPresencialFn       func(ctx *gin.Context, groupIDs []int64, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error)
	clearSourcePlanFn          func(ctx *gin.Context, planID int64) error
	updateDatesForShiftFn      func(ctx *gin.Context, groupID int64, oldDate, newDate time.Time) error
	findBySessionInstanceIDFn  func(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, error)
	findWithTeamOwnerFn        func(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error)
	findWithTeamFn             func(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error)
	setPresencialOpenedAtFn    func(ctx *gin.Context, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error)
	setPresencialClosedAtFn    func(ctx *gin.Context, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error)
}

func (m *mockGroupCalendarDao) InsertMany(ctx *gin.Context, rows []*dbs.GroupAssignment) ([]*dbs.GroupAssignment, error) {
	if m.insertManyFn != nil {
		return m.insertManyFn(ctx, rows)
	}
	for i, row := range rows {
		if m.writeFn != nil {
			if err := m.writeFn(ctx, row); err != nil {
				return nil, err
			}
		}
		if row.ID == 0 {
			row.ID = int64(i + 1)
		}
	}
	return rows, nil
}
func (m *mockGroupCalendarDao) UpdateByID(ctx *gin.Context, row *dbs.GroupAssignment) error {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(ctx, row)
	}
	if m.writeFn != nil {
		return m.writeFn(ctx, row)
	}
	return nil
}
func (m *mockGroupCalendarDao) GetByID(ctx *gin.Context, id int64) (*dbs.GroupAssignment, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *mockGroupCalendarDao) MaxPosition(ctx *gin.Context, groupID int64, date time.Time) (int, error) {
	if m.maxPositionFn != nil {
		return m.maxPositionFn(ctx, groupID, date)
	}
	return 0, nil
}
func (m *mockGroupCalendarDao) DeleteByID(ctx *gin.Context, id int64) error {
	if m.deleteByIDFn != nil {
		return m.deleteByIDFn(ctx, id)
	}
	return nil
}
func (m *mockGroupCalendarDao) FindByGroupAndDate(ctx *gin.Context, groupID int64, date time.Time) (*dbs.GroupAssignment, error) {
	if m.findByGroupAndDateFn != nil {
		return m.findByGroupAndDateFn(ctx, groupID, date)
	}
	return nil, nil
}
func (m *mockGroupCalendarDao) FindByGroupAndRange(ctx *gin.Context, groupID int64, from, to time.Time) ([]dbs.GroupAssignment, error) {
	if m.findByGroupAndRangeFn != nil {
		return m.findByGroupAndRangeFn(ctx, groupID, from, to)
	}
	return nil, nil
}
func (m *mockGroupCalendarDao) FindForGroupsInRange(ctx *gin.Context, groupIDs []int64, from, to time.Time) ([]dbs.GroupAssignment, error) {
	if m.findForGroupsInRangeFn != nil {
		return m.findForGroupsInRangeFn(ctx, groupIDs, from, to)
	}
	return nil, nil
}
func (m *mockGroupCalendarDao) FindPresencialForGroupsInRange(ctx *gin.Context, groupIDs []int64, dates []time.Time) ([]dbs.GroupAssignment, error) {
	if m.findPresencialForGroupsFn != nil {
		return m.findPresencialForGroupsFn(ctx, groupIDs, dates)
	}
	return nil, nil
}

func (m *mockGroupCalendarDao) Delete(ctx *gin.Context, groupID int64, date time.Time) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, groupID, date)
	}
	return nil
}
func (m *mockGroupCalendarDao) DeleteByDates(ctx *gin.Context, groupID int64, dates []time.Time) error {
	if m.deleteByDatesFn != nil {
		return m.deleteByDatesFn(ctx, groupID, dates)
	}
	return nil
}
func (m *mockGroupCalendarDao) FindNextForGroupsByKind(ctx *gin.Context, groupIDs []int64, kind string, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error) {
	if m.findNextForGroupsByKindFn != nil {
		return m.findNextForGroupsByKindFn(ctx, groupIDs, kind, today, nowHHMM)
	}
	return nil, nil
}
func (m *mockGroupCalendarDao) FindNextForGroupsByKinds(ctx *gin.Context, groupIDs []int64, kinds []string, today time.Time, nowHHMM string) ([]dbs.GroupAssignment, error) {
	if m.findNextForGroupsByKindsFn != nil {
		return m.findNextForGroupsByKindsFn(ctx, groupIDs, kinds, today, nowHHMM)
	}
	var days []dbs.GroupAssignment
	for _, kind := range kinds {
		if m.findNextForGroupsByKindFn == nil {
			continue
		}
		day, err := m.findNextForGroupsByKindFn(ctx, groupIDs, kind, today, nowHHMM)
		if err != nil {
			return nil, err
		}
		if day != nil {
			days = append(days, *day)
		}
	}
	return days, nil
}

func (m *mockGroupCalendarDao) FindNextPresencialForGroups(ctx *gin.Context, groupIDs []int64, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error) {
	if m.findNextPresencialFn != nil {
		return m.findNextPresencialFn(ctx, groupIDs, today, nowHHMM)
	}
	return nil, nil
}
func (m *mockGroupCalendarDao) ClearSourcePlan(ctx *gin.Context, planID int64) error {
	if m.clearSourcePlanFn != nil {
		return m.clearSourcePlanFn(ctx, planID)
	}
	return nil
}
func (m *mockGroupCalendarDao) UpdateDatesForShift(ctx *gin.Context, groupID int64, oldDate, newDate time.Time) error {
	if m.updateDatesForShiftFn != nil {
		return m.updateDatesForShiftFn(ctx, groupID, oldDate, newDate)
	}
	return nil
}
func (m *mockGroupCalendarDao) UpdateDatesForShiftBatch(_ *gin.Context, _ int64, _ []daos.GroupAssignmentShift) error {
	return nil
}
func (m *mockGroupCalendarDao) FindBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, error) {
	if m.findBySessionInstanceIDFn != nil {
		return m.findBySessionInstanceIDFn(ctx, sessionInstanceID)
	}
	return nil, nil
}
func (m *mockGroupCalendarDao) FindWithTeamOwnerBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error) {
	if m.findWithTeamOwnerFn != nil {
		return m.findWithTeamOwnerFn(ctx, sessionInstanceID)
	}
	day, err := m.FindBySessionInstanceID(ctx, sessionInstanceID)
	return day, nil, err
}
func (m *mockGroupCalendarDao) FindWithTeamBySessionInstanceID(ctx *gin.Context, sessionInstanceID int64) (*dbs.GroupAssignment, *int64, error) {
	if m.findWithTeamFn != nil {
		return m.findWithTeamFn(ctx, sessionInstanceID)
	}
	day, err := m.FindBySessionInstanceID(ctx, sessionInstanceID)
	return day, nil, err
}
func (m *mockGroupCalendarDao) FindByGroupAndDates(_ *gin.Context, _ int64, _ []time.Time) ([]dbs.GroupAssignment, error) {
	return nil, nil
}
func (m *mockGroupCalendarDao) SetPresencialOpenedAt(ctx *gin.Context, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error) {
	if m.setPresencialOpenedAtFn != nil {
		return m.setPresencialOpenedAtFn(ctx, dayID, at)
	}
	return nil, false, nil
}
func (m *mockGroupCalendarDao) SetPresencialClosedAt(ctx *gin.Context, dayID int64, at time.Time) (*dbs.GroupAssignment, bool, error) {
	if m.setPresencialClosedAtFn != nil {
		return m.setPresencialClosedAtFn(ctx, dayID, at)
	}
	return nil, false, nil
}

// mockGroupDao and mockGroupUserDao are already declared in
// group_service_test.go / group_user_service_test.go (same package,
// functionally identical shape) — reused here, not redeclared.

func TestCalendarService_GetRange_OwnerAllowed(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	calDao := &mockGroupCalendarDao{}
	svc := NewCalendarService(calDao, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	_, err := svc.GetRange(nil, 1, 7, time.Now(), time.Now())

	require.NoError(t, err)
}

func TestCalendarService_GetRange_ForbiddenForOutsider(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	groupUserDao := &mockGroupUserDao{findByGroupAndUserFn: func(ctx *gin.Context, groupID, userID int64) (*dbs.GroupUser, error) { return nil, nil }}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, groupUserDao, nil, nil, nil, nil, nil)

	_, err := svc.GetRange(nil, 1, 99, time.Now(), time.Now())

	assert.ErrorIs(t, err, ErrCalendarForbidden)
}

func TestCalendarService_CreateAssignment_NonOwnerForbidden(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	_, err := svc.CreateAssignment(nil, 1, 99, withDate(time.Now(), calendar.CalendarDayRequest{Kind: "rest"}))

	assert.ErrorIs(t, err, ErrCalendarForbidden)
}

func TestCalendarService_CreateAssignment_OtherRequiresOtherName(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(time.Now(), calendar.CalendarDayRequest{Kind: "other"}))

	assert.ErrorIs(t, err, ErrCalendarFieldMismatch)
}

func TestCalendarService_CreateAssignment_CancelFromRestRejected(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	calDao := &mockGroupCalendarDao{findByGroupAndDateFn: func(ctx *gin.Context, groupID int64, date time.Time) (*dbs.GroupAssignment, error) {
		return &dbs.GroupAssignment{GroupID: groupID, Date: date, Kind: "rest"}, nil
	}}
	svc := NewCalendarService(calDao, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	reason := "lluvia"

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(time.Now(), calendar.CalendarDayRequest{Kind: "cancelled", CancelledReason: &reason}))

	assert.ErrorIs(t, err, ErrCalendarInvalidCancelTransition)
}

func TestCalendarService_UpdateAssignment_CancelFromTrainingAccepted(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	sessionID := int64(3)
	// cancelled solo es alcanzable EDITANDO una asignación que está en
	// training: por eso el caso vive en UpdateAssignment, no en la creación.
	calDao := &mockGroupCalendarDao{getByIDFn: func(ctx *gin.Context, id int64) (*dbs.GroupAssignment, error) {
		return &dbs.GroupAssignment{ID: id, GroupID: 1, Date: time.Now(), Kind: "training", SessionInstanceID: &sessionID}, nil
	}}
	svc := NewCalendarService(calDao, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	reason := "lluvia"

	resp, err := svc.UpdateAssignment(nil, 55, 7, calendar.CalendarDayRequest{Kind: "cancelled", CancelledReason: &reason})

	require.NoError(t, err)
	assert.Equal(t, "cancelled", resp.Kind)
}

func TestCalendarService_ClearDay_NonOwnerForbidden(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	err := svc.ClearDay(nil, 1, 99, time.Now())

	assert.ErrorIs(t, err, ErrCalendarForbidden)
}

// TestCalendarService_Stamp_Success prueba contra Postgres real: el loop de
// escritura de Stamp corre dentro de s.db.Transaction (ver Fix 1 del audit de
// calidad final), así que pasar un *gorm.DB nil (como hacían las versiones
// mockeadas de este test) haría panic en gorm.(*DB).Transaction.
func TestCalendarService_Stamp_Success(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupDao := daos.NewGroupDao(db)
	teamDao := daos.NewTeamDao(db)
	groupUserDao := daos.NewGroupUserDao(db)
	trainingPlanDao := daos.NewTrainingPlanDao(db)
	planActivityDao := daos.NewPlanActivityDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, groupDao, teamDao, groupUserDao, nil, trainingPlanDao, planActivityDao, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-stamp-owner@test.com", DNI: "50000100", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo stamp", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo stamp", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	exercise := &dbs.Exercise{OwnerID: owner.ID, Name: "Ejercicio stamp", Kind: "running"}
	require.NoError(t, db.Create(exercise).Error)
	session := &dbs.Session{OwnerID: owner.ID, Name: "Sesión stamp"}
	require.NoError(t, db.Create(session).Error)
	require.NoError(t, db.Create(&dbs.SessionExercise{SessionID: session.ID, ExerciseID: exercise.ID, Role: "main"}).Error)

	plan := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "Plan stamp"}
	require.NoError(t, db.Create(plan).Error)
	sessionID := session.ID
	planDays := []dbs.PlanActivity{
		{PlanID: plan.ID, SequenceNo: 1, Kind: "other", OtherName: strPtr("Descanso activo")},
		{PlanID: plan.ID, SequenceNo: 2, Kind: "training", SessionID: &sessionID},
	}
	require.NoError(t, db.Create(&planDays).Error)

	resp, err := svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{PlanID: plan.ID, StartDate: "2099-10-01"})

	require.NoError(t, err)
	assert.Len(t, resp.Days, 2)

	stampedDays, err := calendarDao.FindByGroupAndRange(nil, group.ID, time.Date(2099, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2099, 10, 2, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Len(t, stampedDays, 2, "las 2 filas del plan deben haber quedado commiteadas por la transacción")
}

// TestCalendarService_Stamp_EmptySlotProducesNoPhantomRow: la pregunta
// central de la Tarea 9 (ver task-9-brief.md). Un plan de day_count:3 con
// actividad SOLO en sequence_no 2 (1 y 3 quedan sin ninguna fila de
// PlanActivity, el ex "rest") debe estampar EXACTAMENTE 1 fila de
// calendario — nunca una fila fantasma de algún otro kind para los
// sequence_no vacíos. Stamp.idx/targetDates/rows se construyen iterando
// sobre `planDays` (las filas reales de PlanActivity, ver calendar_service.go
// Stamp) — un slot sin fila nunca entra a esos arrays, así que no hay forma
// de que produzca contenido.
func TestCalendarService_Stamp_EmptySlotProducesNoPhantomRow(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupDao := daos.NewGroupDao(db)
	teamDao := daos.NewTeamDao(db)
	groupUserDao := daos.NewGroupUserDao(db)
	trainingPlanDao := daos.NewTrainingPlanDao(db)
	planActivityDao := daos.NewPlanActivityDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, groupDao, teamDao, groupUserDao, nil, trainingPlanDao, planActivityDao, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-stamp-emptyslot@test.com", DNI: "50000103", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo stamp empty slot", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo stamp empty slot", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)

	plan := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "Plan con slot vacio", DayCount: 3}
	require.NoError(t, db.Create(plan).Error)
	// Solo sequence_no 2 tiene fila — 1 y 3 quedan sin ninguna actividad.
	planDays := []dbs.PlanActivity{
		{PlanID: plan.ID, SequenceNo: 2, Kind: "other", OtherName: strPtr("Elongación")},
	}
	require.NoError(t, db.Create(&planDays).Error)

	resp, err := svc.Stamp(nil, group.ID, owner.ID, calendar.StampRequest{PlanID: plan.ID, StartDate: "2099-11-01"})

	require.NoError(t, err)
	require.Len(t, resp.Days, 1, "day_count:3 con una sola actividad estampa exactamente 1 fila, no 3")
	assert.Equal(t, "2099-11-02", resp.Days[0].Date, "sequence_no 2 cae en start+1")

	stampedDays, err := calendarDao.FindByGroupAndRange(nil, group.ID,
		time.Date(2099, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2099, 11, 3, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Len(t, stampedDays, 1, "ninguna fila fantasma para los sequence_no 1 y 3, vacíos")
	assert.Equal(t, "2099-11-02", stampedDays[0].Date.Format("2006-01-02"))

	day1, err := calendarDao.FindByGroupAndDate(nil, group.ID, time.Date(2099, 11, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Nil(t, day1, "sequence_no 1 vacío no genera ninguna fila para start")

	day3, err := calendarDao.FindByGroupAndDate(nil, group.ID, time.Date(2099, 11, 3, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Nil(t, day3, "sequence_no 3 vacío no genera ninguna fila para start+2")
}

func TestCalendarService_Stamp_PlanFromOtherOwnerForbidden(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) {
		return &dbs.TrainingPlan{ID: id, OwnerID: 99}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, &mockGroupUserDao{}, nil, planDao, &mockPlanDayDao{}, nil, nil)

	_, err := svc.Stamp(nil, 1, 7, calendar.StampRequest{PlanID: 1, StartDate: "2099-10-01"})

	assert.ErrorIs(t, err, ErrCalendarPlanForbidden)
}

// TestCalendarService_Bulk_Success prueba contra Postgres real: el loop de
// escritura de Bulk corre dentro de s.db.Transaction (ver Fix 1 del audit de
// calidad final), así que pasar un *gorm.DB nil haría panic en
// gorm.(*DB).Transaction.
func TestCalendarService_Bulk_Success(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupDao := daos.NewGroupDao(db)
	teamDao := daos.NewTeamDao(db)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, groupDao, teamDao, groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-bulk-owner@test.com", DNI: "50000101", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo bulk", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo bulk", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)

	resp, err := svc.Bulk(nil, group.ID, owner.ID, calendar.BulkRequest{Dates: []string{"2099-10-01", "2099-10-02"}, Kind: "other", OtherName: strPtr("Descanso activo")})

	require.NoError(t, err)
	assert.Len(t, resp.Days, 2)

	rows, err := calendarDao.FindByGroupAndRange(nil, group.ID, time.Date(2099, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2099, 10, 2, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Len(t, rows, 2, "las 2 fechas del bulk deben haber quedado commiteadas por la transacción")
}

// TestCalendarService_Bulk_FechasDuplicadasEscribenUna: la misma fecha dos
// veces en Dates escribe UNA sola asignación NUEVA, última ocurrencia gana
// para decidir el contenido — sin este dedupe, el write path aditivo (Tarea
// 17, §8.3: InsertMany sin DeleteByDates) escribiría dos filas nuevas
// silenciosamente para lo que el caller casi seguro quiso como una sola
// (doble click, bug de un date-picker multi-select). Se prueba contra una
// fecha que YA tenía una asignación preexistente: bulk es aditivo, así que
// esa fila preexistente queda intacta — el resultado final es 2 filas (la
// vieja + la nueva deduplicada), no 1. Antes del cambio a aditivo (comentario
// histórico, ya resuelto) este mismo test esperaba que el bulk reemplazara la
// fila vieja; esa es justo la semántica que la Tarea 17 descartó.
func TestCalendarService_Bulk_FechasDuplicadasEscribenUna(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupDao := daos.NewGroupDao(db)
	teamDao := daos.NewTeamDao(db)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, groupDao, teamDao, groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-bulk-dup-owner@test.com", DNI: "50000102", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo bulk dup", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo bulk dup", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)

	dupDate := time.Date(2099, 11, 1, 0, 0, 0, 0, time.UTC)
	preExisting := &dbs.GroupAssignment{GroupID: group.ID, Date: dupDate, Kind: "other", OtherName: strPtr("preexistente")}
	require.NoError(t, insertAssignment(calendarDao, preExisting))

	otherName := "Carrera duplicada"
	resp, err := svc.Bulk(nil, group.ID, owner.ID, calendar.BulkRequest{
		Dates: []string{"2099-11-01", "2099-11-01"}, Kind: "other", OtherName: &otherName,
	})

	require.NoError(t, err)
	require.Len(t, resp.Days, 1, "una sola fecha deduplicada en la respuesta, no dos")
	assert.Equal(t, "other", resp.Days[0].Kind)

	rows, err := calendarDao.FindByGroupAndRange(nil, group.ID, dupDate, dupDate)
	require.NoError(t, err)
	require.Len(t, rows, 2, "aditivo: la fila preexistente + la nueva deduplicada del bulk, ninguna reemplazada")
	var newRow *dbs.GroupAssignment
	for i := range rows {
		if rows[i].ID != preExisting.ID {
			newRow = &rows[i]
		}
	}
	require.NotNil(t, newRow, "debe haber una fila distinta de la preexistente")
	assert.Equal(t, "other", newRow.Kind)
	require.NotNil(t, newRow.OtherName)
	assert.Equal(t, otherName, *newRow.OtherName, "la última ocurrencia (contenido del bulk) define el contenido de la fila nueva")
}

func TestCalendarService_BulkClear_Success(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	deleted := false
	calDao := &mockGroupCalendarDao{deleteByDatesFn: func(ctx *gin.Context, groupID int64, dates []time.Time) error {
		deleted = true
		return nil
	}}
	svc := NewCalendarService(calDao, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	err := svc.BulkClear(nil, 1, 7, calendar.BulkClearRequest{Dates: []string{"2099-10-01"}})

	require.NoError(t, err)
	assert.True(t, deleted)
}

// TestCalendarService_Shift_NoCollision prueba contra Postgres real: el loop
// de escritura de Shift corre dentro de s.db.Transaction (ver Fix 1 del audit
// de calidad final), así que pasar un *gorm.DB nil haría panic en
// gorm.(*DB).Transaction.
func TestCalendarService_Shift_NoCollision(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupDao := daos.NewGroupDao(db)
	teamDao := daos.NewTeamDao(db)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, groupDao, teamDao, groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-shift-owner@test.com", DNI: "50000102", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo shift", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo shift", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)

	fromDate, _ := time.Parse("2006-01-02", "2099-10-01")
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: fromDate, Kind: "rest"}))

	resp, err := svc.Shift(nil, group.ID, owner.ID, calendar.ShiftRequest{FromDate: "2099-10-01", Days: 2})

	require.NoError(t, err)
	assert.Len(t, resp.Days, 1)

	shiftedDate := fromDate.AddDate(0, 0, 2)
	shifted, err := calendarDao.FindByGroupAndDate(nil, group.ID, shiftedDate)
	require.NoError(t, err)
	require.NotNil(t, shifted, "la fila debe haber quedado commiteada en la nueva fecha por la transacción")

	original, err := calendarDao.FindByGroupAndDate(nil, group.ID, fromDate)
	require.NoError(t, err)
	assert.Nil(t, original, "la fila original debe haberse movido, no duplicado")
}

func TestCalendarService_Stamp_ConflictWithoutForce(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	planDao := &mockTrainingPlanDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.TrainingPlan, error) {
		return &dbs.TrainingPlan{ID: id, OwnerID: 7}, nil
	}}
	dayDao := &mockPlanDayDao{findByPlanFn: func(ctx *gin.Context, planID int64) ([]dbs.PlanActivity, error) {
		return []dbs.PlanActivity{{SequenceNo: 1, Kind: "other", OtherName: strPtr("Descanso activo")}}, nil
	}}
	occupiedDate, _ := time.Parse("2006-01-02", "2099-10-01")
	calDao := &mockGroupCalendarDao{findByGroupAndRangeFn: func(ctx *gin.Context, groupID int64, from, to time.Time) ([]dbs.GroupAssignment, error) {
		return []dbs.GroupAssignment{{GroupID: groupID, Date: occupiedDate, Kind: "rest"}}, nil
	}}
	svc := NewCalendarService(calDao, groupDao, teamDao, &mockGroupUserDao{}, nil, planDao, dayDao, nil, nil)

	_, err := svc.Stamp(nil, 1, 7, calendar.StampRequest{PlanID: 1, StartDate: "2099-10-01"})

	assert.ErrorIs(t, err, ErrCalendarStampConflict)
}

func TestCalendarService_NextSession_BothBanners(t *testing.T) {
	groupUserDao := &mockGroupUserDao{findByUserIDFn: func(ctx *gin.Context, userID int64) ([]dbs.GroupUser, error) {
		return []dbs.GroupUser{{GroupID: 1, UserID: userID}}, nil
	}}
	groupDao := &mockGroupDao{findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Group, error) {
		return []dbs.Group{{ID: 1, Name: "Grupo 1"}}, nil
	}}
	nextDate, _ := time.Parse("2006-01-02", "2099-10-10")
	var capturedKinds []string
	var capturedToday time.Time
	calDao := &mockGroupCalendarDao{findNextForGroupsByKindFn: func(ctx *gin.Context, groupIDs []int64, kind string, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error) {
		capturedKinds = append(capturedKinds, kind)
		capturedToday = today
		if kind == "cancelled" {
			return &dbs.GroupAssignment{GroupID: 1, Date: nextDate, Kind: "cancelled"}, nil
		}
		return &dbs.GroupAssignment{GroupID: 1, Date: nextDate, Kind: "training"}, nil
	}}
	svc := NewCalendarService(calDao, groupDao, &mockTeamDao{}, groupUserDao, nil, nil, nil, nil, nil)

	resp, err := svc.NextSession(nil, 42)

	require.NoError(t, err)
	require.NotNil(t, resp.NextCancelled)
	require.NotNil(t, resp.NextTraining)
	assert.Equal(t, "Grupo 1", resp.NextCancelled.GroupName)
	assert.Equal(t, "Grupo 1", resp.NextTraining.GroupName)
	assert.ElementsMatch(t, []string{"cancelled", "training"}, capturedKinds)

	// Regression para el bug de truncado: time.Now().Truncate(24*time.Hour)
	// trunca a medianoche UTC/epoch, no a medianoche local — en un huso
	// horario negativo (ej. America/Argentina/Cordoba, UTC-3) eso corre la
	// comparación un día. La fecha pasada a la DAO debe ser exactamente
	// medianoche en la zona horaria local (mismo patrón que isCalendarDayClosed
	// en calendar_service.go), no un truncado UTC.
	now := time.Now()
	expectedToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	assert.True(t, capturedToday.Equal(expectedToday), "today debe ser medianoche local, no un truncado UTC/epoch")
	assert.Equal(t, now.Location(), capturedToday.Location(), "today debe conservar la zona horaria local")
}

func TestCalendarService_NextSession_OnlyTraining(t *testing.T) {
	groupUserDao := &mockGroupUserDao{findByUserIDFn: func(ctx *gin.Context, userID int64) ([]dbs.GroupUser, error) {
		return []dbs.GroupUser{{GroupID: 1, UserID: userID}}, nil
	}}
	groupDao := &mockGroupDao{findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Group, error) {
		return []dbs.Group{{ID: 1, Name: "Grupo 1"}}, nil
	}}
	nextDate, _ := time.Parse("2006-01-02", "2099-10-10")
	calDao := &mockGroupCalendarDao{findNextForGroupsByKindFn: func(ctx *gin.Context, groupIDs []int64, kind string, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error) {
		if kind == "training" {
			return &dbs.GroupAssignment{GroupID: 1, Date: nextDate, Kind: "training", SessionInstanceID: nil}, nil
		}
		return nil, nil
	}}
	svc := NewCalendarService(calDao, groupDao, &mockTeamDao{}, groupUserDao, nil, nil, nil, nil, nil)

	resp, err := svc.NextSession(nil, 42)

	require.NoError(t, err)
	assert.Nil(t, resp.NextCancelled)
	require.NotNil(t, resp.NextTraining)
}

func TestCalendarService_NextSession_NoneReturnsBothNull(t *testing.T) {
	groupUserDao := &mockGroupUserDao{findByUserIDFn: func(ctx *gin.Context, userID int64) ([]dbs.GroupUser, error) {
		return []dbs.GroupUser{{GroupID: 1, UserID: userID}}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, &mockGroupDao{}, &mockTeamDao{}, groupUserDao, nil, nil, nil, nil, nil)

	resp, err := svc.NextSession(nil, 42)

	require.NoError(t, err)
	require.NotNil(t, resp, "siempre responde — nunca nil/204")
	assert.Nil(t, resp.NextCancelled)
	assert.Nil(t, resp.NextTraining)
}

// TestCalendarService_NextSession_FindsTodaysSession prueba contra Postgres
// real que una sesión programada para HOY se encuentra — regresión directa
// del bug de time.Now().Truncate(24*time.Hour), que trunca a medianoche
// UTC/epoch en vez de medianoche local (America/Argentina/Cordoba, UTC-3 en
// este repo) y podía excluir la sesión de hoy dependiendo de la hora del día
// en que corriera la request.
func TestCalendarService_NextSession_FindsTodaysSession(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, daos.NewGroupDao(db), daos.NewTeamDao(db), groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-nextsession-today@test.com", DNI: "50000103", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo next-session hoy", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo next-session hoy", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	groupUser := &dbs.GroupUser{GroupID: group.ID, UserID: owner.ID, DateStart: time.Now()}
	require.NoError(t, db.Create(groupUser).Error)

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: today, Kind: "training"}))

	resp, err := svc.NextSession(nil, owner.ID)

	require.NoError(t, err)
	require.NotNil(t, resp, "la sesión de hoy debe encontrarse, no excluirse por el truncado a UTC")
	require.NotNil(t, resp.NextTraining)
	assert.Equal(t, group.ID, resp.NextTraining.GroupID)
	assert.Equal(t, today.Format("2006-01-02"), resp.NextTraining.Date)
	assert.Equal(t, group.Name, resp.NextTraining.GroupName)
}

// La membresía inactiva (date_end ya pasado) no participa del banner.
func TestCalendarService_NextSession_InactiveMembershipExcluded(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, daos.NewGroupDao(db), daos.NewTeamDao(db), groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-nextsession-expired@test.com", DNI: "50000104", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo next-session expirada", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo next-session expirada", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	expiredEnd := time.Now().AddDate(0, 0, -1)
	groupUser := &dbs.GroupUser{GroupID: group.ID, UserID: owner.ID, DateStart: time.Now().AddDate(0, 0, -10), DateEnd: &expiredEnd}
	require.NoError(t, db.Create(groupUser).Error)

	future := time.Now().AddDate(0, 0, 5)
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: future, Kind: "training"}))

	resp, err := svc.NextSession(nil, owner.ID)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Nil(t, resp.NextTraining, "la membresía con date_end vencido no debe aportar banner")
	assert.Nil(t, resp.NextCancelled)
}

// La membresía SOFT-DELETED (deleted_at seteado) no participa del banner —
// complementa el caso date_end vencido: FindByUserID filtra ambas vías de
// inactividad, este test cubre la de deleted_at end-to-end contra Postgres real.
func TestCalendarService_NextSession_SoftDeletedMembershipExcluded(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, daos.NewGroupDao(db), daos.NewTeamDao(db), groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-nextsession-softdeleted@test.com", DNI: "50000106", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo next-session soft-deleted", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo next-session soft-deleted", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	groupUser := &dbs.GroupUser{GroupID: group.ID, UserID: owner.ID, DateStart: time.Now().AddDate(0, 0, -10)}
	require.NoError(t, db.Create(groupUser).Error)
	require.NoError(t, db.Delete(groupUser).Error)

	future := time.Now().AddDate(0, 0, 5)
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: future, Kind: "training"}))

	resp, err := svc.NextSession(nil, owner.ID)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Nil(t, resp.NextTraining, "la membresía soft-deleted no debe aportar banner")
	assert.Nil(t, resp.NextCancelled)
}

// "Hoy cuenta" end-to-end contra Postgres real (mismo criterio que
// isCalendarDayClosed): hoy presencial ya arrancado NO aparece; hoy presencial
// por arrancar y hoy asincrónico SÍ.
func TestCalendarService_NextSession_TodayCounts(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, daos.NewGroupDao(db), daos.NewTeamDao(db), groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-nextsession-todaycounts@test.com", DNI: "50000105", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo next-session hoy-counts", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo next-session hoy-counts", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: group.ID, UserID: owner.ID, DateStart: time.Now()}).Error)

	now := time.Now()
	// El presencial "por arrancar" es fijo 23:59 UTC; si ya es el último
	// minuto del día no hay horario por arrancar posible.
	if now.Hour() == 23 && now.Minute() == 59 {
		t.Skip("último minuto del día local")
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	// Caso 1: hoy presencial ya arrancado → no cuenta.
	startedFrom := utcTimeHHMM("00:00")
	startedTo := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 0, 0, time.UTC)
	seeded, err := calendarDao.InsertMany(nil, []*dbs.GroupAssignment{{GroupID: group.ID, Date: today, Kind: "training", IsPresencial: true, TimeFrom: startedFrom, TimeTo: &startedTo}})
	require.NoError(t, err)
	assignmentID := seeded[0].ID
	resp, err := svc.NextSession(nil, owner.ID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Nil(t, resp.NextTraining, "hoy presencial ya arrancado no cuenta")

	// Caso 2: hoy presencial por arrancar → cuenta.
	pendingFrom := utcTimeHHMM("23:59")
	pendingTo := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 0, 0, time.UTC)
	// Se reescribe LA MISMA asignación (antes lo hacía el upsert por
	// (group_id, date)): insertar otra dejaría el día con las dos y el caso
	// dejaría de ser "hoy es presencial por arrancar".
	require.NoError(t, calendarDao.UpdateByID(nil, &dbs.GroupAssignment{ID: assignmentID, GroupID: group.ID, Date: today, Kind: "training", IsPresencial: true, TimeFrom: pendingFrom, TimeTo: &pendingTo}))
	resp, err = svc.NextSession(nil, owner.ID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, resp.NextTraining, "hoy presencial por arrancar cuenta")
	require.NotNil(t, resp.NextTraining.PresencialTimeFrom)
	assert.Equal(t, pendingFrom.UTC().Format("15:04"), *resp.NextTraining.PresencialTimeFrom)
	assert.True(t, resp.NextTraining.IsPresencial)

	// Caso 3: hoy asincrónico → cuenta.
	require.NoError(t, calendarDao.UpdateByID(nil, &dbs.GroupAssignment{ID: assignmentID, GroupID: group.ID, Date: today, Kind: "training"}))
	resp, err = svc.NextSession(nil, owner.ID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, resp.NextTraining, "hoy asincrónico cuenta")
	assert.False(t, resp.NextTraining.IsPresencial)
	assert.Nil(t, resp.NextTraining.PresencialTimeFrom)
}

// utcTimeHHMM arma un *time.Time de HOY a la HH:MM dada, en UTC (convención
// de persistencia de los horarios presenciales, ver dbs.GroupAssignment).
func utcTimeHHMM(hhmm string) *time.Time {
	hm, err := time.Parse("15:04", hhmm)
	if err != nil {
		return nil
	}
	now := time.Now().UTC()
	t := time.Date(now.Year(), now.Month(), now.Day(), hm.Hour(), hm.Minute(), 0, 0, time.UTC)
	return &t
}

// Banner del entrenador (design.md D7): administra grupos de 2 equipos; solo
// el grupo de un equipo tiene presencial próximo → ese día, con team_id/team_name
// de su equipo (batch de teams, no N+1).
func TestCalendarService_NextPresencialSession_NearestAcrossTeams(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, daos.NewGroupDao(db), daos.NewTeamDao(db), groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-nextpresencial-multiteam@test.com", DNI: "50000107", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	teamA := &dbs.Team{Name: "Equipo A presencial", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(teamA).Error)
	teamB := &dbs.Team{Name: "Equipo B presencial", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(teamB).Error)
	groupA := &dbs.Group{Name: "Grupo A presencial", TeamID: teamA.ID, IsMain: true}
	require.NoError(t, db.Create(groupA).Error)
	groupB := &dbs.Group{Name: "Grupo B presencial", TeamID: teamB.ID, IsMain: true}
	require.NoError(t, db.Create(groupB).Error)

	far := time.Now().AddDate(0, 0, 7)
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: groupA.ID, Date: far, Kind: "training", IsPresencial: true, TimeFrom: utcTimeHHMM("09:00"), TimeTo: utcTimeHHMM("10:00")}))
	near := time.Now().AddDate(0, 0, 2)
	location := `{"lat":-31.4,"lng":-64.2,"label":"pista"}`
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: groupB.ID, Date: near, Kind: "training", IsPresencial: true, TimeFrom: utcTimeHHMM("08:00"), TimeTo: utcTimeHHMM("09:00"), Location: &location}))

	resp, err := svc.NextPresencialSession(nil, owner.ID)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, groupB.ID, resp.GroupID, "elige la más cercana sin importar equipo")
	assert.Equal(t, groupB.Name, resp.GroupName)
	assert.Equal(t, teamB.ID, resp.TeamID)
	assert.Equal(t, teamB.Name, resp.TeamName)
	assert.Equal(t, near.Format("2006-01-02"), resp.Date)
	require.NotNil(t, resp.PresencialTimeFrom)
	assert.Equal(t, "08:00", *resp.PresencialTimeFrom)
	require.NotNil(t, resp.PresencialLocation)
	require.NotNil(t, resp.PresencialLocation.Label)
	assert.Equal(t, "pista", *resp.PresencialLocation.Label)
}

// Solo training+presencial es candidato: async y cancelled quedan fuera
// (mock del DAO — el filtro por kind/presencial vive en la query).
func TestCalendarService_NextPresencialSession_OnlyTrainingPresencial(t *testing.T) {
	var requestedGroupIDs []int64
	groupDao := &mockGroupDao{findByOwnerIDFn: func(ctx *gin.Context, ownerID int64) ([]dbs.Group, error) {
		return []dbs.Group{{ID: 1, Name: "Grupo 1", TeamID: 10}, {ID: 2, Name: "Grupo 2", TeamID: 11}}, nil
	}}
	teamDao := &mockTeamDao{findByIDsFn: func(ctx *gin.Context, ids []int64) ([]dbs.Team, error) {
		return []dbs.Team{{ID: 10, Name: "Equipo 10"}, {ID: 11, Name: "Equipo 11"}}, nil
	}}
	calDao := &mockGroupCalendarDao{findNextPresencialFn: func(ctx *gin.Context, groupIDs []int64, today time.Time, nowHHMM string) (*dbs.GroupAssignment, error) {
		requestedGroupIDs = groupIDs
		return &dbs.GroupAssignment{GroupID: 2, Date: today.AddDate(0, 0, 1), Kind: "training", IsPresencial: true}, nil
	}}
	svc := NewCalendarService(calDao, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	resp, err := svc.NextPresencialSession(nil, 42)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, []int64{1, 2}, requestedGroupIDs, "busca entre todos los grupos administrados")
	assert.Equal(t, int64(2), resp.GroupID)
	assert.Equal(t, "Grupo 2", resp.GroupName)
	assert.Equal(t, int64(11), resp.TeamID)
	assert.Equal(t, "Equipo 11", resp.TeamName)
}

// Owner sin grupos administrados → nil (controller responde 204).
func TestCalendarService_NextPresencialSession_NoGroupsReturnsNil(t *testing.T) {
	groupDao := &mockGroupDao{findByOwnerIDFn: func(ctx *gin.Context, ownerID int64) ([]dbs.Group, error) {
		return nil, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, &mockTeamDao{}, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	resp, err := svc.NextPresencialSession(nil, 42)

	require.NoError(t, err)
	assert.Nil(t, resp)
}

// "Hoy cuenta" end-to-end contra Postgres real: hoy presencial ya arrancado NO
// aparece; hoy presencial por arrancar SÍ; async/cancelled nunca son candidatos.
func TestCalendarService_NextPresencialSession_TodayCounts(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, daos.NewGroupDao(db), daos.NewTeamDao(db), groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "calendar-nextpresencial-todaycounts@test.com", DNI: "50000108", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo presencial hoy-counts", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo presencial hoy-counts", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)

	now := time.Now()
	if now.Hour() == 23 && now.Minute() == 59 {
		t.Skip("último minuto del día local")
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	future := today.AddDate(0, 0, 3)

	// Caso 1: hoy presencial ya arrancado → no cuenta.
	startedFrom := utcTimeHHMM("00:00")
	startedTo := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 0, 0, time.UTC)
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: today, Kind: "training", IsPresencial: true, TimeFrom: startedFrom, TimeTo: &startedTo}))
	resp, err := svc.NextPresencialSession(nil, owner.ID)
	require.NoError(t, err)
	assert.Nil(t, resp, "hoy presencial ya arrancado no cuenta")

	// Caso 2: hoy presencial por arrancar → cuenta.
	pendingFrom := utcTimeHHMM("23:59")
	pendingTo := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 0, 0, time.UTC)
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: today, Kind: "training", IsPresencial: true, TimeFrom: pendingFrom, TimeTo: &pendingTo}))
	resp, err = svc.NextPresencialSession(nil, owner.ID)
	require.NoError(t, err)
	require.NotNil(t, resp, "hoy presencial por arrancar cuenta")
	assert.Equal(t, today.Format("2006-01-02"), resp.Date)

	// Caso 3: el presencial futuro más cercano pierde contra el de hoy; un
	// async y un cancelled en la misma fecha no desplazan al candidato válido.
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: future, Kind: "training"}))
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: today.AddDate(0, 0, 1), Kind: "cancelled", IsPresencial: true, TimeFrom: pendingFrom, TimeTo: &pendingTo}))
	resp, err = svc.NextPresencialSession(nil, owner.ID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, today.Format("2006-01-02"), resp.Date, "ni async ni cancelled son candidatos")
}

// MemberCalendar con mocks (D8): memberships de 2 grupos → 1 query de días
// con AMBOS group_ids; los nombres salen de una sola query con JOIN a teams;
// sin días el resultado es un slice vacío no-nil.
func TestCalendarService_MemberCalendar_MergesBothGroups(t *testing.T) {
	groupUserDao := &mockGroupUserDao{findByUserIDFn: func(ctx *gin.Context, userID int64) ([]dbs.GroupUser, error) {
		return []dbs.GroupUser{{GroupID: 1, UserID: userID}, {GroupID: 2, UserID: userID}}, nil
	}}
	groupDao := &mockGroupDao{findWithTeamNameByIDsFn: func(ctx *gin.Context, ids []int64) ([]daos.GroupWithTeamName, error) {
		return []daos.GroupWithTeamName{
			{ID: 1, Name: "Grupo 1", TeamID: 10, TeamName: "Equipo 10"},
			{ID: 2, Name: "Grupo 2", TeamID: 11, TeamName: "Equipo 11"},
		}, nil
	}}
	var capturedGroupIDs []int64
	from, _ := time.Parse("2006-01-02", "2099-10-01")
	to, _ := time.Parse("2006-01-02", "2099-10-31")
	d1, _ := time.Parse("2006-01-02", "2099-10-05")
	d2, _ := time.Parse("2006-01-02", "2099-10-06")
	calDao := &mockGroupCalendarDao{findForGroupsInRangeFn: func(ctx *gin.Context, groupIDs []int64, from, to time.Time) ([]dbs.GroupAssignment, error) {
		capturedGroupIDs = groupIDs
		return []dbs.GroupAssignment{
			{GroupID: 1, Date: d1, Kind: "training"},
			{GroupID: 2, Date: d2, Kind: "rest"},
		}, nil
	}}
	svc := NewCalendarService(calDao, groupDao, &mockTeamDao{}, groupUserDao, nil, nil, nil, nil, nil)

	resp, err := svc.MemberCalendar(nil, 42, from, to)

	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2}, capturedGroupIDs, "consulta los días con todos los group_ids de las membresías activas")
	require.Len(t, resp, 2)
	assert.Equal(t, "2099-10-05", resp[0].Date)
	assert.Equal(t, int64(1), resp[0].GroupID)
	assert.Equal(t, "Grupo 1", resp[0].GroupName)
	assert.Equal(t, int64(10), resp[0].TeamID)
	assert.Equal(t, "Equipo 10", resp[0].TeamName)
	assert.Equal(t, "2099-10-06", resp[1].Date)
	assert.Equal(t, int64(2), resp[1].GroupID)
	assert.Equal(t, "Grupo 2", resp[1].GroupName)
	assert.Equal(t, int64(11), resp[1].TeamID)
	assert.Equal(t, "Equipo 11", resp[1].TeamName)
}

func TestCalendarService_MemberCalendar_EmptyRangeReturnsEmptySlice(t *testing.T) {
	groupUserDao := &mockGroupUserDao{findByUserIDFn: func(ctx *gin.Context, userID int64) ([]dbs.GroupUser, error) {
		return []dbs.GroupUser{{GroupID: 1, UserID: userID}}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, &mockGroupDao{}, &mockTeamDao{}, groupUserDao, nil, nil, nil, nil, nil)

	resp, err := svc.MemberCalendar(nil, 42, time.Now(), time.Now().AddDate(0, 0, 7))

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Empty(t, resp)
}

func TestCalendarService_MemberCalendar_NoMembershipsReturnsEmptySlice(t *testing.T) {
	groupUserDao := &mockGroupUserDao{findByUserIDFn: func(ctx *gin.Context, userID int64) ([]dbs.GroupUser, error) {
		return nil, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, &mockGroupDao{}, &mockTeamDao{}, groupUserDao, nil, nil, nil, nil, nil)

	resp, err := svc.MemberCalendar(nil, 42, time.Now(), time.Now().AddDate(0, 0, 7))

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Empty(t, resp)
}

// MemberCalendar end-to-end contra Postgres real (escenario de la spec
// "Calendario agregado del corredor"): usuario miembro de 2 grupos en 2
// equipos con días en el mismo rango → un solo response con los días de
// ambos, nombres de grupo y equipo resueltos server-side, ordenado por fecha;
// los días fuera del rango y de memberships inactivas quedan fuera.
func TestCalendarService_MemberCalendar_TwoGroupsSameRange(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, daos.NewGroupDao(db), daos.NewTeamDao(db), groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "member-calendar-owner@test.com", DNI: "50000109", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	runner := &dbs.User{Name: "Test", Surname: "Runner", Email: "member-calendar-runner@test.com", DNI: "50000110", BirthDate: time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	require.NoError(t, db.Create(runner).Error)
	teamA := &dbs.Team{Name: "Equipo A member-cal", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(teamA).Error)
	teamB := &dbs.Team{Name: "Equipo B member-cal", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(teamB).Error)
	groupA := &dbs.Group{Name: "Grupo A member-cal", TeamID: teamA.ID, IsMain: true}
	require.NoError(t, db.Create(groupA).Error)
	groupB := &dbs.Group{Name: "Grupo B member-cal", TeamID: teamB.ID, IsMain: true}
	require.NoError(t, db.Create(groupB).Error)
	groupOther := &dbs.Group{Name: "Grupo other member-cal", TeamID: teamB.ID, IsMain: false}
	require.NoError(t, db.Create(groupOther).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: groupA.ID, UserID: runner.ID, DateStart: time.Now()}).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: groupB.ID, UserID: runner.ID, DateStart: time.Now()}).Error)
	// Membresía del tercer grupo, inactiva (date_end vencido): sus días no cuentan.
	expiredEnd := time.Now().AddDate(0, 0, -1)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: groupOther.ID, UserID: runner.ID, DateStart: time.Now().AddDate(0, 0, -10), DateEnd: &expiredEnd}).Error)

	inRange := time.Now().AddDate(0, 0, 3)
	inRange2 := time.Now().AddDate(0, 0, 4)
	outOfRange := time.Now().AddDate(0, 0, 40)
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: groupA.ID, Date: inRange, Kind: "training"}))
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: groupB.ID, Date: inRange2, Kind: "rest"}))
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: groupOther.ID, Date: inRange, Kind: "training"}))

	from := time.Now().AddDate(0, 0, 1)
	to := time.Now().AddDate(0, 0, 10)
	resp, err := svc.MemberCalendar(nil, runner.ID, from, to)

	require.NoError(t, err)
	require.Len(t, resp, 2, "solo los días de las 2 membresías activas, en el rango")
	assert.Equal(t, inRange.Format("2006-01-02"), resp[0].Date, "ordenado por fecha")
	assert.Equal(t, groupA.ID, resp[0].GroupID)
	assert.Equal(t, groupA.Name, resp[0].GroupName)
	assert.Equal(t, teamA.ID, resp[0].TeamID)
	assert.Equal(t, teamA.Name, resp[0].TeamName)
	assert.Equal(t, inRange2.Format("2006-01-02"), resp[1].Date)
	assert.Equal(t, groupB.ID, resp[1].GroupID)
	assert.Equal(t, groupB.Name, resp[1].GroupName)
	assert.Equal(t, teamB.ID, resp[1].TeamID)
	assert.Equal(t, teamB.Name, resp[1].TeamName)
	_ = outOfRange
}

// Rango sin días en Postgres real → 200 [] (slice vacío, no null).
func TestCalendarService_MemberCalendar_EmptyRangePostgres(t *testing.T) {
	db := testutils.SetupTestDB(t)
	groupUserDao := daos.NewGroupUserDao(db)
	calendarDao := daos.NewGroupAssignmentDao(db)
	svc := NewCalendarService(calendarDao, daos.NewGroupDao(db), daos.NewTeamDao(db), groupUserDao, nil, nil, nil, nil, db)

	owner := &dbs.User{Name: "Test", Surname: "Owner", Email: "member-calendar-empty@test.com", DNI: "50000111", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Equipo member-cal empty", MaxMembers: 10, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)
	group := &dbs.Group{Name: "Grupo member-cal empty", TeamID: team.ID, IsMain: true}
	require.NoError(t, db.Create(group).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: group.ID, UserID: owner.ID, DateStart: time.Now()}).Error)
	require.NoError(t, insertAssignment(calendarDao, &dbs.GroupAssignment{GroupID: group.ID, Date: time.Now().AddDate(0, 0, 60), Kind: "training"}))

	resp, err := svc.MemberCalendar(nil, owner.ID, time.Now().AddDate(0, 0, 1), time.Now().AddDate(0, 0, 10))

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Empty(t, resp)
}

func TestCalendarService_CalendarSummary_ListsGroups(t *testing.T) {
	groupUserDao := &mockGroupUserDao{findActiveWithGroupByUserIDFn: func(ctx *gin.Context, userID int64) ([]daos.GroupMembershipGroup, error) {
		return []daos.GroupMembershipGroup{
			{GroupID: 1, GroupName: "Grupo 1"},
			{GroupID: 2, GroupName: "Grupo 2"},
		}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, &mockGroupDao{}, &mockTeamDao{}, groupUserDao, nil, nil, nil, nil, nil)

	resp, err := svc.CalendarSummary(nil, 42)

	require.NoError(t, err)
	assert.Len(t, resp, 2)
}

func TestCalendarService_ClearDay_OwnerSuccess(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	deleted := false
	calDao := &mockGroupCalendarDao{deleteFn: func(ctx *gin.Context, groupID int64, date time.Time) error {
		deleted = true
		return nil
	}}
	svc := NewCalendarService(calDao, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	err := svc.ClearDay(nil, 1, 7, time.Now())

	require.NoError(t, err)
	assert.True(t, deleted)
}

func TestCalendarService_ClearDay_DaoErrorWrapped(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	calDao := &mockGroupCalendarDao{deleteFn: func(ctx *gin.Context, groupID int64, date time.Time) error {
		return fmt.Errorf("boom")
	}}
	svc := NewCalendarService(calDao, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)

	err := svc.ClearDay(nil, 1, 7, time.Now())

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrCalendarForbidden)
}

func TestCalendarService_CreateAssignment_PresencialSuccessRoundTrip(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	isPresencial := true
	timeFrom := "18:30"
	timeTo := "19:30"
	req := calendar.CalendarDayRequest{
		Kind: "other", OtherName: strPtr("Descanso activo"), IsPresencial: &isPresencial, TimeFrom: &timeFrom, TimeTo: &timeTo,
		Location: &trainingplan.Location{Lat: -34.6, Lng: -58.4},
	}

	resp, err := svc.CreateAssignment(nil, 1, 7, withDate(time.Now().AddDate(0, 0, 1), req))

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.IsPresencial)
	require.NotNil(t, resp.TimeFrom)
	assert.Equal(t, "18:30", *resp.TimeFrom)
	require.NotNil(t, resp.TimeTo)
	assert.Equal(t, "19:30", *resp.TimeTo)
	require.NotNil(t, resp.Location)
	assert.Equal(t, -34.6, resp.Location.Lat)
}

func TestCalendarService_CreateAssignment_PresencialInvalidTimeFormat(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	isPresencial := true
	timeFrom := "not-a-time"
	timeTo := "19:30"
	req := calendar.CalendarDayRequest{
		Kind: "other", OtherName: strPtr("Descanso activo"), IsPresencial: &isPresencial, TimeFrom: &timeFrom, TimeTo: &timeTo,
		Location: &trainingplan.Location{Lat: -34.6, Lng: -58.4},
	}

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(time.Now(), req))

	require.Error(t, err)
}

func TestCalendarService_CreateAssignment_PresencialTimeToBeforeFrom(t *testing.T) {
	groupDao := &mockGroupDao{findWithTeamOwnerByIDFn: func(ctx *gin.Context, id int64) (*daos.GroupWithTeamOwner, error) {
		ownerID := int64(7)
		return &daos.GroupWithTeamOwner{ID: id, TeamID: 1, OwnerID: &ownerID}, nil
	}}
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: id, OwnerID: 7}, nil
	}}
	svc := NewCalendarService(&mockGroupCalendarDao{}, groupDao, teamDao, &mockGroupUserDao{}, nil, nil, nil, nil, nil)
	isPresencial := true
	timeFrom := "19:30"
	timeTo := "18:30"
	req := calendar.CalendarDayRequest{
		Kind: "other", OtherName: strPtr("Descanso activo"), IsPresencial: &isPresencial, TimeFrom: &timeFrom, TimeTo: &timeTo,
		Location: &trainingplan.Location{Lat: -34.6, Lng: -58.4},
	}

	_, err := svc.CreateAssignment(nil, 1, 7, withDate(time.Now(), req))

	assert.ErrorIs(t, err, ErrCalendarInvalidTimeRange)
}

// recordingConnPool registra el texto de cada query que pasa por s.db para
// poder contar round trips por tabla (no por total, que incluye guards).
type recordingConnPool struct {
	underlying gorm.ConnPool
	queries    *[]string
}

func (p *recordingConnPool) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return p.underlying.PrepareContext(ctx, query)
}

func (p *recordingConnPool) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	*p.queries = append(*p.queries, query)
	return p.underlying.ExecContext(ctx, query, args...)
}

func (p *recordingConnPool) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	*p.queries = append(*p.queries, query)
	return p.underlying.QueryContext(ctx, query, args...)
}

func (p *recordingConnPool) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	*p.queries = append(*p.queries, query)
	return p.underlying.QueryRowContext(ctx, query, args...)
}

func (p *recordingConnPool) BeginTx(ctx context.Context, opt *sql.TxOptions) (*sql.Tx, error) {
	return nil, gorm.ErrInvalidTransaction
}

func recordingDB(t *testing.T, db *gorm.DB, queries *[]string) *gorm.DB {
	t.Helper()
	sess := db.Session(&gorm.Session{Context: db.Statement.Context, NewDB: true})
	sess.Statement.ConnPool = &recordingConnPool{underlying: db.Statement.ConnPool, queries: queries}
	return sess
}

// Task 6.1: el detalle lee la instancia UNA vez y reutiliza la fila en el
// builder; antes hacía FindByID + otro FindByID dentro de sessionInstanceResponse.
func TestCalendarService_Task6_SessionInstanceDetail_SingleFindByID(t *testing.T) {
	db := testutils.SetupTestDB(t)
	f := detailFixtureSetup(t, db, "T6D")
	exerciseDao := daos.NewExerciseInstanceDao(db)
	linkDao := daos.NewSessionExerciseInstanceDao(db)
	ex := &dbs.ExerciseInstance{Name: "detalle ex", Kind: "running"}
	require.NoError(t, exerciseDao.Create(nil, ex))
	require.NoError(t, linkDao.Create(nil, &dbs.SessionExerciseInstance{SessionInstanceID: f.instDay.ID, ExerciseInstanceID: ex.ID, Role: "main"}))

	queries := make([]string, 0, 8)
	sess := recordingDB(t, db, &queries)
	svc := NewCalendarService(daos.NewGroupAssignmentDao(sess), daos.NewGroupDao(sess), daos.NewTeamDao(sess), daos.NewGroupUserDao(sess), nil, nil, nil, nil, sess)

	resp, err := svc.SessionInstanceDetail(nil, f.instDay.ID, f.athlete.ID)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, f.instDay.ID, resp.ID)
	require.Len(t, resp.Exercises, 1)

	instanceReads := 0
	for _, query := range queries {
		if strings.Contains(query, `"session_instances"`) {
			instanceReads++
		}
	}
	assert.Equal(t, 1, instanceReads, "una sola lectura de session_instances, sin FindByID duplicado")
}

// Task 6.2: UpsertDay instancia en batch; el número de round trips no crece
// con la cantidad de ejercicios de la sesión de catálogo.
func TestCalendarService_Task6_CreateAssignment_BatchQueriesConstantes(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "t6up")
	exercise := &dbs.Exercise{OwnerID: owner.ID, Name: "t6 ex", Kind: "running"}
	require.NoError(t, db.Create(exercise).Error)

	small := &dbs.Session{OwnerID: owner.ID, Name: "t6 small"}
	require.NoError(t, db.Create(small).Error)
	require.NoError(t, db.Create(&dbs.SessionExercise{SessionID: small.ID, ExerciseID: exercise.ID, Role: "main"}).Error)

	big := &dbs.Session{OwnerID: owner.ID, Name: "t6 big"}
	require.NoError(t, db.Create(big).Error)
	for i := 0; i < 3; i++ {
		require.NoError(t, db.Create(&dbs.SessionExercise{SessionID: big.ID, ExerciseID: exercise.ID, Role: "main", RepeatCount: i + 1, RestMinutes: 1}).Error)
	}

	counter := 0
	counting := txCountingDB(t, db, &counter)
	svc := NewCalendarService(
		daos.NewGroupAssignmentDao(counting), daos.NewGroupDao(counting), daos.NewTeamDao(counting),
		daos.NewGroupUserDao(counting), nil, nil, nil, nil, counting,
	)

	dateSmall := time.Now().AddDate(0, 0, 60)
	resp, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(dateSmall, calendar.CalendarDayRequest{Kind: "training", SessionID: &small.ID}))
	require.NoError(t, err)
	require.NotNil(t, resp.SessionInstance)
	require.Len(t, resp.SessionInstance.Exercises, 1)
	smallQueries := counter

	counter = 0
	dateBig := time.Now().AddDate(0, 0, 61)
	resp, err = svc.CreateAssignment(nil, group.ID, owner.ID, withDate(dateBig, calendar.CalendarDayRequest{Kind: "training", SessionID: &big.ID}))
	require.NoError(t, err)
	require.NotNil(t, resp.SessionInstance)
	require.Len(t, resp.SessionInstance.Exercises, 3)
	bigQueries := counter

	assert.Equal(t, smallQueries, bigQueries, "instanciación batch: mismo round trip con 1 o 3 ejercicios")
}

// Task 6.2 + D10: reasignar un día borra la instancia superada, salvo que un
// feedback activo la proteja (integración real de UpsertDay con el batch).
func TestCalendarService_Task6_CreateAssignment_PreservesSupersededWithFeedback(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "t6d10")
	protected := createSupersededInstance(t, db, "t6 protegida", "ex protegido")
	createSupersedeFeedback(t, db, protected.instance.ID, protected.exercises[0].ID, false)
	session, _ := referenciaCatalogSession(t, db, owner.ID, "t6d10")

	date := time.Now().AddDate(0, 0, 70)
	oldID := protected.instance.ID
	require.NoError(t, insertAssignment(daos.NewGroupAssignmentDao(db), &dbs.GroupAssignment{
		GroupID: group.ID, Date: date, Kind: "training", SessionInstanceID: &oldID,
	}))

	svc := NewCalendarService(daos.NewGroupAssignmentDao(db), daos.NewGroupDao(db), daos.NewTeamDao(db), daos.NewGroupUserDao(db), nil, nil, nil, nil, db)
	resp, err := svc.CreateAssignment(nil, group.ID, owner.ID, withDate(date, calendar.CalendarDayRequest{Kind: "training", SessionID: &session.ID}))
	require.NoError(t, err)
	require.NotNil(t, resp.SessionInstance)
	assert.NotEqual(t, oldID, resp.SessionInstance.ID, "el día apunta a la instancia nueva")

	assertInstanceIntact(t, db, protected)
}

// Task 6.3: Shift lee los destinos en batch y actualiza en batch; el número de
// round trips es constante y las filas consecutivas se corren sin colisión
// transitoria del unique.
func TestCalendarService_Task6_Shift_BatchQueriesConstantes(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner, group := task3OwnerGroup(t, db, "t6shift")
	setupDao := daos.NewGroupAssignmentDao(db)

	base := time.Now().AddDate(0, 0, 80)
	for i := 0; i < 2; i++ {
		require.NoError(t, insertAssignment(setupDao, &dbs.GroupAssignment{GroupID: group.ID, Date: base.AddDate(0, 0, i), Kind: "rest"}))
	}

	counter := 0
	counting := txCountingDB(t, db, &counter)
	svc := NewCalendarService(
		daos.NewGroupAssignmentDao(counting), daos.NewGroupDao(counting), daos.NewTeamDao(counting),
		daos.NewGroupUserDao(counting), nil, nil, nil, nil, counting,
	)

	resp, err := svc.Shift(nil, group.ID, owner.ID, calendar.ShiftRequest{FromDate: base.Format("2006-01-02"), Days: 1})
	require.NoError(t, err)
	require.Len(t, resp.Days, 2)
	smallQueries := counter

	secondBase := base.AddDate(0, 0, 10)
	for i := 0; i < 5; i++ {
		require.NoError(t, insertAssignment(setupDao, &dbs.GroupAssignment{GroupID: group.ID, Date: secondBase.AddDate(0, 0, i), Kind: "rest"}))
	}
	counter = 0
	resp, err = svc.Shift(nil, group.ID, owner.ID, calendar.ShiftRequest{FromDate: secondBase.Format("2006-01-02"), Days: 1})
	require.NoError(t, err)
	require.Len(t, resp.Days, 5)
	bigQueries := counter

	assert.Equal(t, smallQueries, bigQueries, "shift batch: round trips constantes, sin término lineal por fila")

	for i := 0; i < 2; i++ {
		moved, ferr := setupDao.FindByGroupAndDate(nil, group.ID, base.AddDate(0, 0, i+1))
		require.NoError(t, ferr)
		require.NotNil(t, moved, "fila %d movida a +1 día", i)
	}
	for i := 0; i < 5; i++ {
		moved, ferr := setupDao.FindByGroupAndDate(nil, group.ID, secondBase.AddDate(0, 0, i+1))
		require.NoError(t, ferr)
		require.NotNil(t, moved, "fila %d movida a +1 día", i)
	}
}
