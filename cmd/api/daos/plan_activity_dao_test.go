package daos

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestPlanDayDao_ImplementsInterface(t *testing.T) {
	dao := NewPlanActivityDao(&gorm.DB{})
	var iface PlanActivityDaoInterface = dao
	_ = iface
}

func TestPlanDayDao_ReplaceForPlan_OrderedBySequence(t *testing.T) {
	db := testutils.SetupTestDB(t)
	planDao := NewTrainingPlanDao(db)
	dao := NewPlanActivityDao(db)
	owner := persistUser(db, "planday-owner-1@test.com", "64000001")
	p := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "Con días"}
	require.NoError(t, planDao.Create(nil, p))

	err := dao.ReplaceForPlan(nil, p.ID, []dbs.PlanActivity{
		{SequenceNo: 2, Kind: "other", OtherName: strPtr("Elongación")},
		{SequenceNo: 1, Kind: "other", OtherName: strPtr("Descanso activo")},
	})

	require.NoError(t, err)
	days, findErr := dao.FindByPlan(nil, p.ID)
	require.NoError(t, findErr)
	require.Len(t, days, 2)
	assert.Equal(t, 1, days[0].SequenceNo)
	assert.Equal(t, 2, days[1].SequenceNo)
}

// TestPlanDayDao_FindByPlan_OrderedByPositionWithinSequence: con dos
// actividades en el MISMO sequence_no (design.md §7.5), FindByPlan las
// devuelve ordenadas por position, no en el orden en que se insertaron.
func TestPlanDayDao_FindByPlan_OrderedByPositionWithinSequence(t *testing.T) {
	db := testutils.SetupTestDB(t)
	planDao := NewTrainingPlanDao(db)
	dao := NewPlanActivityDao(db)
	owner := persistUser(db, "planday-owner-3@test.com", "64000003")
	p := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "Con dos actividades el mismo día"}
	require.NoError(t, planDao.Create(nil, p))

	require.NoError(t, dao.ReplaceForPlan(nil, p.ID, []dbs.PlanActivity{
		{SequenceNo: 1, Position: 2, Kind: "other", OtherName: strPtr("Segunda")},
		{SequenceNo: 1, Position: 1, Kind: "other", OtherName: strPtr("Primera")},
	}))

	days, findErr := dao.FindByPlan(nil, p.ID)
	require.NoError(t, findErr)
	require.Len(t, days, 2)
	assert.Equal(t, 1, days[0].Position)
	assert.Equal(t, "Primera", *days[0].OtherName)
	assert.Equal(t, 2, days[1].Position)
	assert.Equal(t, "Segunda", *days[1].OtherName)
}

func TestPlanDayDao_ReplaceForPlan_ReplacesEntireSet(t *testing.T) {
	db := testutils.SetupTestDB(t)
	planDao := NewTrainingPlanDao(db)
	dao := NewPlanActivityDao(db)
	owner := persistUser(db, "planday-owner-2@test.com", "64000002")
	p := &dbs.TrainingPlan{OwnerID: owner.ID, Name: "A reemplazar"}
	require.NoError(t, planDao.Create(nil, p))
	require.NoError(t, dao.ReplaceForPlan(nil, p.ID, []dbs.PlanActivity{
		{SequenceNo: 1, Kind: "other", OtherName: strPtr("Uno")},
		{SequenceNo: 2, Kind: "other", OtherName: strPtr("Dos")},
		{SequenceNo: 3, Kind: "other", OtherName: strPtr("Tres")},
	}))

	err := dao.ReplaceForPlan(nil, p.ID, []dbs.PlanActivity{
		{SequenceNo: 1, Kind: "other", OtherName: strPtr("Uno")},
	})

	require.NoError(t, err)
	days, findErr := dao.FindByPlan(nil, p.ID)
	require.NoError(t, findErr)
	assert.Len(t, days, 1)
}

func strPtr(s string) *string { return &s }
