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

func TestNewPresenceDao(t *testing.T) {
	dao := NewPresenceDao(&gorm.DB{})
	assert.NotNil(t, dao)
}

func TestPresenceDao_ImplementsInterface(t *testing.T) {
	dao := NewPresenceDao(&gorm.DB{})
	var iface PresenceDaoInterface = dao
	_ = iface
}

func TestPresenceDao_TouchLastSeen_SetsTimestamp(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewPresenceDao(db)

	unique := time.Now().UnixNano()
	user := dbs.User{
		Name: "Pepe", Surname: "Lota", Email: fmt.Sprintf("pepe-%d@presence-dao-test.com", unique),
		DNI: fmt.Sprintf("D%d", unique), BirthDate: time.Now(), Password: "x", Status: "active",
	}
	require.NoError(t, db.Create(&user).Error)
	require.Nil(t, user.LastSeenAt)

	at := time.Now().Truncate(time.Second)
	require.NoError(t, dao.TouchLastSeen(nil, user.ID, at))

	var reloaded dbs.User
	require.NoError(t, db.First(&reloaded, user.ID).Error)
	require.NotNil(t, reloaded.LastSeenAt)
	assert.WithinDuration(t, at, *reloaded.LastSeenAt, time.Second)
}
