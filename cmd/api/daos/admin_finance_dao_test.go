package daos

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/testutils"
)

func TestNewAdminFinanceDao(t *testing.T) {
	assert.NotNil(t, NewAdminFinanceDao(&gorm.DB{}))
}

func TestAdminFinanceDao_ImplementsInterface(t *testing.T) {
	var iface AdminFinanceDaoInterface = NewAdminFinanceDao(&gorm.DB{})
	_ = iface
}

func TestAdminFinanceDao_ListReceivedAllAllSellers_SpansAllTrainers(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminFinanceDao(db)
	a := seedReceived(db, "900001")
	b := seedReceived(db, "900002")
	now := time.Now().UTC().Truncate(time.Second)

	persistPayment(db, teamPayment(a, "mp-admin-1", "approved", nil, now))
	persistPayment(db, teamPayment(b, "mp-admin-2", "approved", nil, now))

	rows, err := dao.ListReceivedAllAllSellers(nil)

	require.NoError(t, err)
	byMPID := map[string]ReceivedPaymentRow{}
	for _, r := range rows {
		byMPID[r.MPPaymentID] = r
	}
	require.Contains(t, byMPID, "mp-admin-1")
	require.Contains(t, byMPID, "mp-admin-2")

	rowA := byMPID["mp-admin-1"]
	require.NotNil(t, rowA.TrainerID)
	assert.Equal(t, a.trainer.ID, *rowA.TrainerID)
	require.NotNil(t, rowA.TrainerName)
	assert.Equal(t, a.trainer.Name, *rowA.TrainerName)

	rowB := byMPID["mp-admin-2"]
	require.NotNil(t, rowB.TrainerID)
	assert.Equal(t, b.trainer.ID, *rowB.TrainerID)
}

func TestAdminFinanceDao_ListAllFeeMemberships_SpansAllTrainers(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminFinanceDao(db)
	trainerA := persistUser(db, "af-trainer-a@test.com", "44000001")
	trainerB := persistUser(db, "af-trainer-b@test.com", "44000002")
	payerA := persistUser(db, "af-payer-a@test.com", "44000003")
	payerB := persistUser(db, "af-payer-b@test.com", "44000004")
	teamA := testTeam(db, "Equipo A admin finance", trainerA.ID)
	teamB := testTeam(db, "Equipo B admin finance", trainerB.ID)

	persistMembership(db, teamA.ID, payerA.ID, string(constants.TeamUserRoleCorredor), 1500, 1, false)
	persistMembership(db, teamB.ID, payerB.ID, string(constants.TeamUserRoleCorredor), 2000, 0, false)

	rows, err := dao.ListAllFeeMemberships(nil)

	require.NoError(t, err)
	byUserID := map[int64]FeeMembershipRow{}
	for _, r := range rows {
		byUserID[r.UserID] = r
	}
	require.Contains(t, byUserID, payerA.ID)
	require.Contains(t, byUserID, payerB.ID)

	rowA := byUserID[payerA.ID]
	require.NotNil(t, rowA.TrainerID)
	assert.Equal(t, trainerA.ID, *rowA.TrainerID)

	rowB := byUserID[payerB.ID]
	require.NotNil(t, rowB.TrainerID)
	assert.Equal(t, trainerB.ID, *rowB.TrainerID)
}
