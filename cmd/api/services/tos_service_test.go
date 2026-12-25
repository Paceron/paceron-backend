package services

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/tos"
)

const tosTestActorID = int64(1)
const tosTestUserID = int64(42)

type mockTosVersionDao struct {
	createFn                    func(ctx *gin.Context, version *dbs.TosVersion) error
	listAllFn                   func(ctx *gin.Context) ([]dbs.TosVersion, error)
	getLatestFn                 func(ctx *gin.Context) (*dbs.TosVersion, error)
	getByIDFn                   func(ctx *gin.Context, id int64) (*dbs.TosVersion, error)
	countAcceptancesByVersionFn func(ctx *gin.Context, versionIDs []int64) (map[int64]int64, error)
	hasAcceptedFn               func(ctx *gin.Context, userID, versionID int64) (bool, error)
	recordAcceptanceFn          func(ctx *gin.Context, userID, versionID int64) error
	countAllUsersFn             func(ctx *gin.Context) (int64, error)
	recordedAcceptances         []struct{ userID, versionID int64 }
}

func (m *mockTosVersionDao) Create(ctx *gin.Context, version *dbs.TosVersion) error {
	if m.createFn != nil {
		return m.createFn(ctx, version)
	}
	version.ID = 1
	return nil
}

func (m *mockTosVersionDao) ListAll(ctx *gin.Context) ([]dbs.TosVersion, error) {
	if m.listAllFn != nil {
		return m.listAllFn(ctx)
	}
	return nil, nil
}

func (m *mockTosVersionDao) GetLatest(ctx *gin.Context) (*dbs.TosVersion, error) {
	if m.getLatestFn != nil {
		return m.getLatestFn(ctx)
	}
	return nil, nil
}

func (m *mockTosVersionDao) GetByID(ctx *gin.Context, id int64) (*dbs.TosVersion, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockTosVersionDao) CountAcceptancesByVersion(ctx *gin.Context, versionIDs []int64) (map[int64]int64, error) {
	if m.countAcceptancesByVersionFn != nil {
		return m.countAcceptancesByVersionFn(ctx, versionIDs)
	}
	return map[int64]int64{}, nil
}

func (m *mockTosVersionDao) HasAccepted(ctx *gin.Context, userID, versionID int64) (bool, error) {
	if m.hasAcceptedFn != nil {
		return m.hasAcceptedFn(ctx, userID, versionID)
	}
	return false, nil
}

func (m *mockTosVersionDao) RecordAcceptance(ctx *gin.Context, userID, versionID int64) error {
	m.recordedAcceptances = append(m.recordedAcceptances, struct{ userID, versionID int64 }{userID, versionID})
	if m.recordAcceptanceFn != nil {
		return m.recordAcceptanceFn(ctx, userID, versionID)
	}
	return nil
}

func (m *mockTosVersionDao) CountAllUsers(ctx *gin.Context) (int64, error) {
	if m.countAllUsersFn != nil {
		return m.countAllUsersFn(ctx)
	}
	return 0, nil
}

var _ daos.TosVersionDaoInterface = (*mockTosVersionDao)(nil)

func newTosService(dao *mockTosVersionDao, auditDao *mockAdminAuditLogDao) *tosService {
	roleDao, userRoleDao := adminAuthzMocks(tosTestActorID)
	return NewTosService(roleDao, userRoleDao, dao, auditDao).(*tosService)
}

func TestTosService_PublishVersion_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewTosService(&mockRoleDao{}, &mockUserRoleDao{}, &mockTosVersionDao{}, &mockAdminAuditLogDao{})

	_, err := svc.PublishVersion(ctx, tosTestActorID, tos.PublishVersionRequest{VersionLabel: "v1", Content: "c"})

	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestTosService_PublishVersion_MissingFields(t *testing.T) {
	ctx := &gin.Context{}
	auditDao := &mockAdminAuditLogDao{}
	svc := newTosService(&mockTosVersionDao{}, auditDao)

	_, err := svc.PublishVersion(ctx, tosTestActorID, tos.PublishVersionRequest{VersionLabel: "", Content: "c"})

	assert.EqualError(t, err, "version_label y content son obligatorios")
	assert.Empty(t, auditDao.created)
}

func TestTosService_PublishVersion_Success(t *testing.T) {
	ctx := &gin.Context{}
	auditDao := &mockAdminAuditLogDao{}
	dao := &mockTosVersionDao{
		countAllUsersFn: func(ctx *gin.Context) (int64, error) { return 10, nil },
	}
	svc := newTosService(dao, auditDao)

	resp, err := svc.PublishVersion(ctx, tosTestActorID, tos.PublishVersionRequest{VersionLabel: "v1", Content: "contenido"})

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "v1", resp.VersionLabel)
	assert.Equal(t, "contenido", resp.Content)
	assert.Equal(t, int64(0), resp.AcceptedCount)
	assert.Equal(t, int64(10), resp.TotalUsers)
	require.Len(t, auditDao.created, 1)
	assert.Equal(t, "tos.version_published", auditDao.created[0].Action)
	assert.Equal(t, "tos_version", auditDao.created[0].EntityType)
}

func TestTosService_ListVersions_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewTosService(&mockRoleDao{}, &mockUserRoleDao{}, &mockTosVersionDao{}, &mockAdminAuditLogDao{})

	_, err := svc.ListVersions(ctx, tosTestActorID)

	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestTosService_ListVersions_IncludesStatsPerVersion(t *testing.T) {
	ctx := &gin.Context{}
	v1 := dbs.TosVersion{ID: 1, VersionLabel: "v1", Content: "c1", PublishedBy: tosTestActorID}
	v2 := dbs.TosVersion{ID: 2, VersionLabel: "v2", Content: "c2", PublishedBy: tosTestActorID}
	dao := &mockTosVersionDao{
		listAllFn: func(ctx *gin.Context) ([]dbs.TosVersion, error) { return []dbs.TosVersion{v2, v1}, nil },
		countAcceptancesByVersionFn: func(ctx *gin.Context, versionIDs []int64) (map[int64]int64, error) {
			return map[int64]int64{1: 3, 2: 1}, nil
		},
		countAllUsersFn: func(ctx *gin.Context) (int64, error) { return 5, nil },
	}
	svc := newTosService(dao, &mockAdminAuditLogDao{})

	resp, err := svc.ListVersions(ctx, tosTestActorID)

	require.NoError(t, err)
	require.Len(t, resp.Versions, 2)
	assert.Equal(t, int64(2), resp.Versions[0].ID)
	assert.Equal(t, int64(1), resp.Versions[0].AcceptedCount)
	assert.Equal(t, int64(5), resp.Versions[0].TotalUsers)
	assert.Equal(t, int64(1), resp.Versions[1].ID)
	assert.Equal(t, int64(3), resp.Versions[1].AcceptedCount)
}

func TestTosService_GetAcceptanceStats_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewTosService(&mockRoleDao{}, &mockUserRoleDao{}, &mockTosVersionDao{}, &mockAdminAuditLogDao{})

	_, err := svc.GetAcceptanceStats(ctx, tosTestActorID, 1)

	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestTosService_GetAcceptanceStats_VersionNotFound(t *testing.T) {
	ctx := &gin.Context{}
	dao := &mockTosVersionDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.TosVersion, error) { return nil, nil },
	}
	svc := newTosService(dao, &mockAdminAuditLogDao{})

	_, err := svc.GetAcceptanceStats(ctx, tosTestActorID, 1)

	assert.EqualError(t, err, "versión no encontrada")
}

func TestTosService_GetAcceptanceStats_Success(t *testing.T) {
	ctx := &gin.Context{}
	dao := &mockTosVersionDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.TosVersion, error) {
			return &dbs.TosVersion{ID: id, VersionLabel: "v1"}, nil
		},
		countAcceptancesByVersionFn: func(ctx *gin.Context, versionIDs []int64) (map[int64]int64, error) {
			return map[int64]int64{1: 7}, nil
		},
		countAllUsersFn: func(ctx *gin.Context) (int64, error) { return 20, nil },
	}
	svc := newTosService(dao, &mockAdminAuditLogDao{})

	resp, err := svc.GetAcceptanceStats(ctx, tosTestActorID, 1)

	require.NoError(t, err)
	assert.Equal(t, int64(1), resp.VersionID)
	assert.Equal(t, int64(7), resp.AcceptedCount)
	assert.Equal(t, int64(20), resp.TotalUsers)
}

func TestTosService_GetCurrent_NoVersionPublishedYet(t *testing.T) {
	ctx := &gin.Context{}
	dao := &mockTosVersionDao{
		getLatestFn: func(ctx *gin.Context) (*dbs.TosVersion, error) { return nil, nil },
	}
	svc := newTosService(dao, &mockAdminAuditLogDao{})

	resp, err := svc.GetCurrent(ctx, tosTestUserID)

	require.NoError(t, err)
	assert.Nil(t, resp.Version)
	assert.True(t, resp.Accepted)
}

// TestTosService_GetCurrent_OldAcceptedVersionShowsNotAccepted cubre 8.5 de
// tasks.md del backend: un usuario que aceptó una versión vieja ve
// accepted:false para la nueva hasta que la acepte explícitamente.
func TestTosService_GetCurrent_OldAcceptedVersionShowsNotAccepted(t *testing.T) {
	ctx := &gin.Context{}
	latest := &dbs.TosVersion{ID: 2, VersionLabel: "v2", Content: "c2"}
	dao := &mockTosVersionDao{
		getLatestFn: func(ctx *gin.Context) (*dbs.TosVersion, error) { return latest, nil },
		hasAcceptedFn: func(ctx *gin.Context, userID, versionID int64) (bool, error) {
			// El usuario aceptó la v1 (no está en el mock), nunca la v2 (latest).
			return false, nil
		},
	}
	svc := newTosService(dao, &mockAdminAuditLogDao{})

	resp, err := svc.GetCurrent(ctx, tosTestUserID)

	require.NoError(t, err)
	require.NotNil(t, resp.Version)
	assert.Equal(t, int64(2), resp.Version.ID)
	assert.False(t, resp.Accepted)
}

func TestTosService_GetCurrent_AcceptedLatest(t *testing.T) {
	ctx := &gin.Context{}
	latest := &dbs.TosVersion{ID: 2, VersionLabel: "v2"}
	dao := &mockTosVersionDao{
		getLatestFn:   func(ctx *gin.Context) (*dbs.TosVersion, error) { return latest, nil },
		hasAcceptedFn: func(ctx *gin.Context, userID, versionID int64) (bool, error) { return true, nil },
	}
	svc := newTosService(dao, &mockAdminAuditLogDao{})

	resp, err := svc.GetCurrent(ctx, tosTestUserID)

	require.NoError(t, err)
	assert.True(t, resp.Accepted)
}

func TestTosService_Accept_VersionNotFound(t *testing.T) {
	ctx := &gin.Context{}
	dao := &mockTosVersionDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.TosVersion, error) { return nil, nil },
	}
	svc := newTosService(dao, &mockAdminAuditLogDao{})

	err := svc.Accept(ctx, tosTestUserID, 99)

	assert.EqualError(t, err, "versión no encontrada")
	assert.Empty(t, dao.recordedAcceptances)
}

// TestTosService_Accept_DoesNotWriteAuditLog confirma el criterio del spec:
// aceptar ToS no es una acción administrativa, no deja audit log.
func TestTosService_Accept_DoesNotWriteAuditLog(t *testing.T) {
	ctx := &gin.Context{}
	auditDao := &mockAdminAuditLogDao{}
	dao := &mockTosVersionDao{
		getByIDFn: func(ctx *gin.Context, id int64) (*dbs.TosVersion, error) {
			return &dbs.TosVersion{ID: id}, nil
		},
	}
	svc := newTosService(dao, auditDao)

	err := svc.Accept(ctx, tosTestUserID, 2)

	require.NoError(t, err)
	require.Len(t, dao.recordedAcceptances, 1)
	assert.Equal(t, tosTestUserID, dao.recordedAcceptances[0].userID)
	assert.Equal(t, int64(2), dao.recordedAcceptances[0].versionID)
	assert.Empty(t, auditDao.created)
}
