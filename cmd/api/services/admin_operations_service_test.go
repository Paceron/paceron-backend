package services

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
)

const adminOpsTestActorID = int64(1)

type mockAdminOperationsDao struct {
	countOnlineFn  func(ctx *gin.Context, since time.Time) (int64, error)
	listOnlineFn   func(ctx *gin.Context, since time.Time, limit, offset int) ([]daos.OnlineUserRow, int64, error)
	countSignupsFn func(ctx *gin.Context, since time.Time) (int64, error)
}

func (m *mockAdminOperationsDao) CountOnlineSince(ctx *gin.Context, since time.Time) (int64, error) {
	if m.countOnlineFn != nil {
		return m.countOnlineFn(ctx, since)
	}
	return 0, nil
}

func (m *mockAdminOperationsDao) ListOnlineSince(ctx *gin.Context, since time.Time, limit, offset int) ([]daos.OnlineUserRow, int64, error) {
	if m.listOnlineFn != nil {
		return m.listOnlineFn(ctx, since, limit, offset)
	}
	return nil, 0, nil
}

func (m *mockAdminOperationsDao) CountSignupsSince(ctx *gin.Context, since time.Time) (int64, error) {
	if m.countSignupsFn != nil {
		return m.countSignupsFn(ctx, since)
	}
	return 0, nil
}

var _ daos.AdminOperationsDaoInterface = (*mockAdminOperationsDao)(nil)

type mockChannelActivityCounter struct {
	countFn func(prefix string) int
}

func (m *mockChannelActivityCounter) CountChannelsWithPrefix(prefix string) int {
	if m.countFn != nil {
		return m.countFn(prefix)
	}
	return 0
}

func TestAdminOperationsService_ListOnlineUsers_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewAdminOperationsService(&mockRoleDao{}, &mockUserRoleDao{}, &mockAdminOperationsDao{}, &mockChannelActivityCounter{}, "session:")

	_, err := svc.ListOnlineUsers(ctx, adminOpsTestActorID, 1)
	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestAdminOperationsService_ListOnlineUsers_InvalidPage(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminOpsTestActorID)
	svc := NewAdminOperationsService(roleDao, userRoleDao, &mockAdminOperationsDao{}, &mockChannelActivityCounter{}, "session:")

	_, err := svc.ListOnlineUsers(ctx, adminOpsTestActorID, 0)
	assert.EqualError(t, err, "page debe ser mayor o igual a 1")
}

func TestAdminOperationsService_ListOnlineUsers_Success(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminOpsTestActorID)
	lastSeen := time.Now()
	opsDao := &mockAdminOperationsDao{
		listOnlineFn: func(ctx *gin.Context, since time.Time, limit, offset int) ([]daos.OnlineUserRow, int64, error) {
			assert.Equal(t, adminOperationsPageSize, limit)
			assert.Equal(t, 0, offset)
			return []daos.OnlineUserRow{{ID: 5, Name: "Pepe", Surname: "Lota", Email: "pepe@x.com", LastSeenAt: lastSeen}}, 1, nil
		},
	}
	svc := NewAdminOperationsService(roleDao, userRoleDao, opsDao, &mockChannelActivityCounter{}, "session:")

	resp, err := svc.ListOnlineUsers(ctx, adminOpsTestActorID, 1)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, int64(1), resp.Total)
	assert.Equal(t, 1, resp.Page)
	assert.Equal(t, adminOperationsPageSize, resp.PageSize)
	assert.Equal(t, 5, int(onlineWindow.Minutes()))
	require.Len(t, resp.Users, 1)
	assert.Equal(t, int64(5), resp.Users[0].UserID)
}

func TestAdminOperationsService_ListOnlineUsers_Page2ComputesOffset(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminOpsTestActorID)
	var capturedOffset int
	opsDao := &mockAdminOperationsDao{
		listOnlineFn: func(ctx *gin.Context, since time.Time, limit, offset int) ([]daos.OnlineUserRow, int64, error) {
			capturedOffset = offset
			return nil, 0, nil
		},
	}
	svc := NewAdminOperationsService(roleDao, userRoleDao, opsDao, &mockChannelActivityCounter{}, "session:")

	_, err := svc.ListOnlineUsers(ctx, adminOpsTestActorID, 2)

	require.NoError(t, err)
	assert.Equal(t, adminOperationsPageSize, capturedOffset)
}

func TestAdminOperationsService_GetOperationalSummary_ActorNotAdmin(t *testing.T) {
	ctx := &gin.Context{}
	svc := NewAdminOperationsService(&mockRoleDao{}, &mockUserRoleDao{}, &mockAdminOperationsDao{}, &mockChannelActivityCounter{}, "session:")

	_, err := svc.GetOperationalSummary(ctx, adminOpsTestActorID)
	assert.EqualError(t, err, "no sos administrador de la plataforma")
}

func TestAdminOperationsService_GetOperationalSummary_Success(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminOpsTestActorID)
	signupsCall := 0
	opsDao := &mockAdminOperationsDao{
		countOnlineFn: func(ctx *gin.Context, since time.Time) (int64, error) { return 3, nil },
		countSignupsFn: func(ctx *gin.Context, since time.Time) (int64, error) {
			// El service llama primero con "hoy" y después con "inicio de
			// semana" -- orden fijo, ver GetOperationalSummary.
			signupsCall++
			if signupsCall == 1 {
				return 2, nil
			}
			return 7, nil
		},
	}
	hub := &mockChannelActivityCounter{
		countFn: func(prefix string) int {
			assert.Equal(t, "session:", prefix)
			return 4
		},
	}
	svc := NewAdminOperationsService(roleDao, userRoleDao, opsDao, hub, "session:")

	resp, err := svc.GetOperationalSummary(ctx, adminOpsTestActorID)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, int64(3), resp.UsersOnline)
	assert.Equal(t, int64(2), resp.SignupsToday)
	assert.Equal(t, int64(7), resp.SignupsThisWeek)
	assert.Equal(t, 4, resp.LiveSessions)
	assert.Equal(t, 5, resp.WindowMinutes)
}

func TestAdminOperationsService_GetOperationalSummary_WeekStartIsMonday(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminOpsTestActorID)
	var sinces []time.Time
	opsDao := &mockAdminOperationsDao{
		countSignupsFn: func(ctx *gin.Context, since time.Time) (int64, error) {
			sinces = append(sinces, since)
			return 0, nil
		},
	}
	svc := NewAdminOperationsService(roleDao, userRoleDao, opsDao, &mockChannelActivityCounter{}, "session:")

	_, err := svc.GetOperationalSummary(ctx, adminOpsTestActorID)

	require.NoError(t, err)
	require.Len(t, sinces, 2)
	today, weekStart := sinces[0], sinces[1]
	assert.True(t, weekStart.Before(today) || weekStart.Equal(today))
	assert.Equal(t, time.Monday, weekStart.Weekday())
}

func TestAdminOperationsService_GetOperationalSummary_NilHubDefaultsToZeroLiveSessions(t *testing.T) {
	ctx := &gin.Context{}
	roleDao, userRoleDao := adminAuthzMocks(adminOpsTestActorID)
	svc := NewAdminOperationsService(roleDao, userRoleDao, &mockAdminOperationsDao{}, nil, "session:")

	resp, err := svc.GetOperationalSummary(ctx, adminOpsTestActorID)

	require.NoError(t, err)
	assert.Equal(t, 0, resp.LiveSessions)
}
