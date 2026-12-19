package daos

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestNewAdminAuditLogDao(t *testing.T) {
	dao := NewAdminAuditLogDao(&gorm.DB{})
	assert.NotNil(t, dao)
}

func TestAdminAuditLogDao_ImplementsInterface(t *testing.T) {
	dao := NewAdminAuditLogDao(&gorm.DB{})
	var iface AdminAuditLogDaoInterface = dao
	_ = iface
}

func TestAdminAuditLogDao_Create_Success(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminAuditLogDao(db)

	entry := &dbs.AdminAuditLog{ActorID: 1, Action: "role.admin_granted", EntityType: "user", EntityID: 2}
	err := dao.Create(nil, entry)

	require.NoError(t, err)
	assert.NotZero(t, entry.ID)
	assert.False(t, entry.CreatedAt.IsZero())
}

func TestAdminAuditLogDao_List_MostRecentFirst(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminAuditLogDao(db)

	require.NoError(t, dao.Create(nil, &dbs.AdminAuditLog{ActorID: 1, Action: "list_test.first", EntityType: "user", EntityID: 10}))
	require.NoError(t, dao.Create(nil, &dbs.AdminAuditLog{ActorID: 1, Action: "list_test.second", EntityType: "user", EntityID: 10}))

	entries, err := dao.List(nil, 1, "", "", 0)

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(entries), 2)
	assert.Equal(t, "list_test.second", entries[0].Action)
}

func TestAdminAuditLogDao_List_FiltersByAction(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewAdminAuditLogDao(db)

	require.NoError(t, dao.Create(nil, &dbs.AdminAuditLog{ActorID: 2, Action: "filter_test.alpha", EntityType: "user", EntityID: 20}))
	require.NoError(t, dao.Create(nil, &dbs.AdminAuditLog{ActorID: 2, Action: "filter_test.beta", EntityType: "user", EntityID: 20}))

	entries, err := dao.List(nil, 2, "filter_test.alpha", "", 0)

	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "filter_test.alpha", entries[0].Action)
}
