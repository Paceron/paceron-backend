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

func TestTeamDAO_UpdateOpensAndClosesTheFreePeriod(t *testing.T) {
	db := testutils.SetupTestDB(t)
	fx := newCompetitionFixture(t, db, "free01")
	dao := NewTeamDao(db)
	var member dbs.TeamUser
	require.NoError(t, db.Where("team_id = ? AND user_id = ?", fx.team.ID, fx.runnerA.ID).
		Attrs(dbs.TeamUser{TeamID: fx.team.ID, UserID: fx.runnerA.ID, RoleInTeam: "corredor", Status: "active", AssignmentDate: time.Now().AddDate(0, -3, 0)}).
		FirstOrCreate(&member).Error)
	require.NoError(t, db.Model(&member).Update("init_amount", 1500).Error)
	installment := func(n int, due time.Time) *dbs.Installment {
		ins := &dbs.Installment{TeamID: &fx.team.ID, UserID: fx.runnerA.ID, InstallmentNumber: n, Status: string(constants.InstallmentStatusPending), Amount: 1500, DueDate: &due}
		require.NoError(t, db.Create(ins).Error)
		return ins
	}
	late := installment(2, time.Now().AddDate(0, -1, 0))
	future := installment(3, time.Now().AddDate(0, 0, 10))
	reload := func() {
		member = dbs.TeamUser{}
		require.NoError(t, db.Where("team_id = ? AND user_id = ?", fx.team.ID, fx.runnerA.ID).First(&member).Error)
		require.NoError(t, db.First(late, late.ID).Error)
		require.NoError(t, db.First(future, future.ID).Error)
	}

	fx.team.MembershipFee = 0
	require.NoError(t, dao.Update(nil, fx.team))
	require.NoError(t, dao.Update(nil, fx.team)) // editar otra cosa no abre un segundo tramo
	reload()
	require.Len(t, member.FreePeriods, 1)
	assert.Nil(t, member.FreePeriods[0].To)
	assert.Equal(t, string(constants.InstallmentStatusPending), late.Status, "lo vencido se sigue debiendo")
	assert.Equal(t, string(constants.InstallmentStatusCanceled), future.Status, "lo que no venció no es deuda")

	fx.team.MembershipFee = 1800
	require.NoError(t, dao.Update(nil, fx.team))
	reload()
	require.Len(t, member.FreePeriods, 1)
	assert.NotNil(t, member.FreePeriods[0].To)

	// La fila de la próxima cuota se crea una sola vez.
	insDao := NewInstallmentDao(db)
	require.NoError(t, db.Model(late).Update("status", string(constants.InstallmentStatusPaid)).Error)
	next := func() *dbs.Installment {
		got, err := insDao.EnsurePendingForTeam(nil, &dbs.Installment{TeamID: &fx.team.ID, UserID: fx.runnerA.ID, InstallmentNumber: 3, Status: string(constants.InstallmentStatusPending), Amount: 1800})
		require.NoError(t, err)
		return got
	}
	assert.Equal(t, next().ID, next().ID)

	rows, err := NewPaymentHistoryDao(db).ListUserFeeMemberships(nil, fx.runnerA.ID)
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	assert.Len(t, rows[0].FreePeriods, 1, "el cálculo de lo adeudado recibe los tramos")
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
