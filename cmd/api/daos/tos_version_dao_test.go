package daos

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/testutils"
)

func TestNewTosVersionDao(t *testing.T) {
	assert.NotNil(t, NewTosVersionDao(&gorm.DB{}))
}

func TestTosVersionDao_ImplementsInterface(t *testing.T) {
	var iface TosVersionDaoInterface = NewTosVersionDao(&gorm.DB{})
	_ = iface
}

func TestTosVersionDao_CreateAndGetByID(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewTosVersionDao(db)
	publisher := persistUser(db, "tos-publisher-1@test.com", "45000001")

	version := &dbs.TosVersion{VersionLabel: "v1", Content: "contenido v1", PublishedBy: publisher.ID}
	require.NoError(t, dao.Create(nil, version))
	require.NotZero(t, version.ID)

	got, err := dao.GetByID(nil, version.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "v1", got.VersionLabel)
	assert.Equal(t, "contenido v1", got.Content)
}

func TestTosVersionDao_GetByID_NotFound(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewTosVersionDao(db)

	got, err := dao.GetByID(nil, 999999)

	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestTosVersionDao_GetLatest_NoneYet(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewTosVersionDao(db)

	got, err := dao.GetLatest(nil)

	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestTosVersionDao_ListAll_NewestFirst(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewTosVersionDao(db)
	publisher := persistUser(db, "tos-publisher-2@test.com", "45000002")

	v1 := &dbs.TosVersion{VersionLabel: "v1", Content: "c1", PublishedBy: publisher.ID}
	require.NoError(t, dao.Create(nil, v1))
	v2 := &dbs.TosVersion{VersionLabel: "v2", Content: "c2", PublishedBy: publisher.ID}
	require.NoError(t, dao.Create(nil, v2))

	versions, err := dao.ListAll(nil)

	require.NoError(t, err)
	require.Len(t, versions, 2)
	// Más reciente primero. Con el mismo PublishedAt (creadas en la misma
	// transacción de test, resolución del timestamp de Postgres), ID desc
	// desempata de forma estable hacia el último creado.
	assert.Equal(t, v2.ID, versions[0].ID)
	assert.Equal(t, v1.ID, versions[1].ID)

	latest, err := dao.GetLatest(nil)
	require.NoError(t, err)
	require.NotNil(t, latest)
	assert.Equal(t, v2.ID, latest.ID)
}

func TestTosVersionDao_AcceptanceFlow(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewTosVersionDao(db)
	publisher := persistUser(db, "tos-publisher-3@test.com", "45000003")
	userA := persistUser(db, "tos-user-a@test.com", "45000004")
	userB := persistUser(db, "tos-user-b@test.com", "45000005")

	version := &dbs.TosVersion{VersionLabel: "v1", Content: "c1", PublishedBy: publisher.ID}
	require.NoError(t, dao.Create(nil, version))

	hasAccepted, err := dao.HasAccepted(nil, userA.ID, version.ID)
	require.NoError(t, err)
	assert.False(t, hasAccepted)

	require.NoError(t, dao.RecordAcceptance(nil, userA.ID, version.ID))
	// Idempotente: aceptar de nuevo no duplica ni falla.
	require.NoError(t, dao.RecordAcceptance(nil, userA.ID, version.ID))

	hasAccepted, err = dao.HasAccepted(nil, userA.ID, version.ID)
	require.NoError(t, err)
	assert.True(t, hasAccepted)

	hasAccepted, err = dao.HasAccepted(nil, userB.ID, version.ID)
	require.NoError(t, err)
	assert.False(t, hasAccepted)

	counts, err := dao.CountAcceptancesByVersion(nil, []int64{version.ID})
	require.NoError(t, err)
	assert.Equal(t, int64(1), counts[version.ID])

	total, err := dao.CountAllUsers(nil)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, int64(3)) // publisher + userA + userB, al menos
}

func TestTosVersionDao_CountAcceptancesByVersion_EmptyIDs(t *testing.T) {
	db := testutils.SetupTestDB(t)
	dao := NewTosVersionDao(db)

	counts, err := dao.CountAcceptancesByVersion(nil, nil)

	require.NoError(t, err)
	assert.Empty(t, counts)
}
