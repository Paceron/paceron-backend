package daos

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

// Contra Postgres real (se skipea sin TEST_DB_HOST): cambiar el precio lleva
// lo que falta pagar al precio vigente y deja lo pagado como estaba.

func TestTeamDAO_UpdateRepricesUnpaidInstallments(t *testing.T) {
	db := testutils.SetupTestDB(t)
	fx := newCompetitionFixture(t, db, "reprice01")
	dao := NewTeamDao(db)

	member := func(userID int64, amount float64) *dbs.TeamUser {
		var tu dbs.TeamUser
		require.NoError(t, db.Where("team_id = ? AND user_id = ?", fx.team.ID, userID).
			Attrs(dbs.TeamUser{TeamID: fx.team.ID, UserID: userID, RoleInTeam: "corredor", Status: "active", AssignmentDate: time.Now()}).
			FirstOrCreate(&tu).Error)
		require.NoError(t, db.Model(&tu).Update("init_amount", amount).Error)
		return &tu
	}
	paying := member(fx.runnerA.ID, 1500)
	free := member(fx.runnerB.ID, 0)

	installment := func(n int, status constants.InstallmentStatus) *dbs.Installment {
		ins := &dbs.Installment{TeamID: &fx.team.ID, UserID: fx.runnerA.ID, InstallmentNumber: n, Status: string(status), Amount: 1500}
		require.NoError(t, db.Create(ins).Error)
		return ins
	}
	paid := installment(1, constants.InstallmentStatusPaid)
	pending := installment(2, constants.InstallmentStatusPending)

	amounts := func() (float64, float64, float64, float64) {
		require.NoError(t, db.First(paying, paying.ID).Error)
		require.NoError(t, db.First(free, free.ID).Error)
		require.NoError(t, db.First(paid, paid.ID).Error)
		require.NoError(t, db.First(pending, pending.ID).Error)
		return paying.InitAmount, free.InitAmount, paid.Amount, pending.Amount
	}

	fx.team.MembershipFee = 2000
	require.NoError(t, dao.Update(nil, fx.team))
	cycle, freeCycle, paidAmount, pendingAmount := amounts()
	assert.Equal(t, 2000.0, cycle, "la cuota N+1 sale con el precio nuevo")
	assert.Equal(t, 2000.0, pendingAmount, "la cuota ya creada sin pagar también")
	assert.Equal(t, 1500.0, paidAmount, "lo pagado no cambia")
	assert.Zero(t, freeCycle, "quien entró gratis sigue sin cuotas")

	fx.team.MembershipFee = 0
	require.NoError(t, dao.Update(nil, fx.team))
	cycle, _, _, pendingAmount = amounts()
	assert.Equal(t, 2000.0, cycle, "pasar a gratis no borra lo que se debe")
	assert.Equal(t, 2000.0, pendingAmount)
}

func TestTierDAO_UpdateRepricesLiveSubscriptions(t *testing.T) {
	db := testutils.SetupTestDB(t)
	fx := newCompetitionFixture(t, db, "reprice02")
	dao := NewTierDao(db)

	role := &dbs.Role{Name: "reprice-role"}
	require.NoError(t, db.Create(role).Error)
	tier := &dbs.Tier{Name: "premium reprice", RoleID: role.ID, RoleName: role.Name, Hierarchy: 3, PaymentRequired: true, TierAmount: 10000}
	require.NoError(t, db.Create(tier).Error)

	subscription := func(userID int64, status constants.SubscriptionStatus) (*dbs.UserRoleTierSubscription, *dbs.Installment) {
		sub := &dbs.UserRoleTierSubscription{UserID: userID, RoleID: role.ID, TierID: tier.ID, Status: string(status), InitAmount: 10000, StartDate: time.Now()}
		require.NoError(t, db.Create(sub).Error)
		ins := &dbs.Installment{SubscriptionID: &sub.ID, UserID: userID, InstallmentNumber: 2, Status: string(constants.InstallmentStatusPending), Amount: 10000}
		require.NoError(t, db.Create(ins).Error)
		return sub, ins
	}
	active, activeIns := subscription(fx.runnerA.ID, constants.SubscriptionStatusActive)
	ended, endedIns := subscription(fx.runnerB.ID, constants.SubscriptionStatusEnded)

	tier.TierAmount = 12000
	require.NoError(t, dao.Update(nil, tier))
	require.NoError(t, db.First(active, active.ID).Error)
	require.NoError(t, db.First(activeIns, activeIns.ID).Error)
	require.NoError(t, db.First(ended, ended.ID).Error)
	require.NoError(t, db.First(endedIns, endedIns.ID).Error)
	assert.Equal(t, 12000.0, active.InitAmount)
	assert.Equal(t, 12000.0, activeIns.Amount)
	assert.Equal(t, 10000.0, ended.InitAmount, "una suscripción terminada no cambia")
	assert.Equal(t, 10000.0, endedIns.Amount)
}
