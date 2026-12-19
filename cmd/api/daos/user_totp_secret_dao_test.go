package daos

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestNewUserTotpSecretDao(t *testing.T) {
	dao := NewUserTotpSecretDao(&gorm.DB{})
	assert.NotNil(t, dao)
}

func TestUserTotpSecretDao_ImplementsInterface(t *testing.T) {
	dao := NewUserTotpSecretDao(&gorm.DB{})
	var iface UserTotpSecretDaoInterface = dao
	_ = iface
}

func TestUserTotpSecretDao_FindByUserID_NotFound(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserTotpSecretDao(db)

	secret, err := dao.FindByUserID(nil, 999999)

	require.NoError(t, err)
	assert.Nil(t, secret)
}

func TestUserTotpSecretDao_Upsert_CreatesWhenMissing(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserTotpSecretDao(db)

	secret := &dbs.UserTotpSecret{UserID: 101, SecretEncrypted: "enc(abc)"}
	require.NoError(t, dao.Upsert(nil, secret))

	found, err := dao.FindByUserID(nil, 101)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "enc(abc)", found.SecretEncrypted)
	assert.False(t, found.Active)
}

// Un re-enroll (upsert sobre una fila existente) siempre vuelve a dejar el
// secreto pendiente, incluso si el reemplazado ya estaba activo -- D9: hay
// que confirmar el nuevo secreto con Verify antes de que cuente.
func TestUserTotpSecretDao_Upsert_ReplacesAndResetsActive(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserTotpSecretDao(db)

	require.NoError(t, dao.Upsert(nil, &dbs.UserTotpSecret{UserID: 102, SecretEncrypted: "enc(old)"}))
	require.NoError(t, dao.Activate(nil, 102))

	require.NoError(t, dao.Upsert(nil, &dbs.UserTotpSecret{UserID: 102, SecretEncrypted: "enc(new)"}))

	found, err := dao.FindByUserID(nil, 102)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "enc(new)", found.SecretEncrypted)
	assert.False(t, found.Active)
	assert.Nil(t, found.ActivatedAt)
}

func TestUserTotpSecretDao_Activate_SetsActiveAndTimestamp(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewUserTotpSecretDao(db)

	require.NoError(t, dao.Upsert(nil, &dbs.UserTotpSecret{UserID: 103, SecretEncrypted: "enc(abc)"}))
	require.NoError(t, dao.Activate(nil, 103))

	found, err := dao.FindByUserID(nil, 103)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.True(t, found.Active)
	require.NotNil(t, found.ActivatedAt)
	assert.False(t, found.ActivatedAt.IsZero())
}
