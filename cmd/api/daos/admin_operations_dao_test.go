package daos

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestNewAdminOperationsDao(t *testing.T) {
	dao := NewAdminOperationsDao(&gorm.DB{})
	assert.NotNil(t, dao)
}

func TestAdminOperationsDao_ImplementsInterface(t *testing.T) {
	dao := NewAdminOperationsDao(&gorm.DB{})
	var iface AdminOperationsDaoInterface = dao
	_ = iface
}

func seedAdminOperationsFixture(t *testing.T, db *gorm.DB, lastSeenAt *time.Time, createdAt time.Time) dbs.User {
	t.Helper()
	unique := time.Now().UnixNano()
	user := dbs.User{
		Name: "Ana", Surname: "Lista", Email: fmt.Sprintf("ana-%d@admin-ops-dao-test.com", unique),
		DNI: fmt.Sprintf("D%d", unique), BirthDate: time.Now(), Password: "x", Status: "active",
		LastSeenAt: lastSeenAt,
	}
	require.NoError(t, db.Create(&user).Error)
	if !createdAt.IsZero() {
		require.NoError(t, db.Model(&user).Update("created_at", createdAt).Error)
	}
	return user
}

func TestAdminOperationsDao_CountOnlineSince_OnlyCountsWithinWindow(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminOperationsDao(db)

	now := time.Now()
	recentlySeen := now.Add(-1 * time.Minute)
	longAgoSeen := now.Add(-1 * time.Hour)
	seedAdminOperationsFixture(t, db, &recentlySeen, time.Time{})
	seedAdminOperationsFixture(t, db, &longAgoSeen, time.Time{})
	seedAdminOperationsFixture(t, db, nil, time.Time{})

	since := now.Add(-5 * time.Minute)
	countBefore, err := dao.CountOnlineSince(nil, since)
	require.NoError(t, err)

	moreRecentlySeen := now
	seedAdminOperationsFixture(t, db, &moreRecentlySeen, time.Time{})

	countAfter, err := dao.CountOnlineSince(nil, since)
	require.NoError(t, err)
	assert.Equal(t, countBefore+1, countAfter)
}

func TestAdminOperationsDao_ListOnlineSince_ReturnsRowsAndTotal(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminOperationsDao(db)

	now := time.Now()
	user := seedAdminOperationsFixture(t, db, &now, time.Time{})

	rows, total, err := dao.ListOnlineSince(nil, now.Add(-time.Minute), 10, 0)
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(1))

	var found *OnlineUserRow
	for i := range rows {
		if rows[i].ID == user.ID {
			found = &rows[i]
		}
	}
	require.NotNil(t, found)
	assert.Equal(t, user.Email, found.Email)
}

func TestAdminOperationsDao_CountSignupsSince_FiltersByCreatedAt(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminOperationsDao(db)

	since := time.Now().Add(-time.Hour)
	countBefore, err := dao.CountSignupsSince(nil, since)
	require.NoError(t, err)

	seedAdminOperationsFixture(t, db, nil, time.Time{})

	countAfter, err := dao.CountSignupsSince(nil, since)
	require.NoError(t, err)
	assert.Equal(t, countBefore+1, countAfter)

	oldCreatedAt := time.Now().Add(-48 * time.Hour)
	seedAdminOperationsFixture(t, db, nil, oldCreatedAt)

	countStillAfter, err := dao.CountSignupsSince(nil, since)
	require.NoError(t, err)
	assert.Equal(t, countAfter, countStillAfter)
}
