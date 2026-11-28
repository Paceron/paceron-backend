package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/team"
	"simple-arq-golang/cmd/api/domains/teamuser"
	"simple-arq-golang/cmd/api/infrastructure/mailer"
	"simple-arq-golang/cmd/api/testutils"
)

// callerID usado en los tests de AddUser/RemoveUser cuando el llamante es el entrenador
// (distinto del target user, para poder distinguir ambos roles en el mismo mock).
const testEntrenadorCallerID int64 = 100

type mockTeamUserDao struct {
	createFn                         func(ctx *gin.Context, tu *dbs.TeamUser) error
	findByTeamAndUserFn              func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error)
	findByTeamIDFn                   func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error)
	findActiveByTeamIDFn             func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error)
	findByUserIDFn                   func(ctx *gin.Context, userID int64) ([]dbs.TeamUser, error)
	countActiveByTeamFn              func(ctx *gin.Context, teamID int64) (int64, error)
	countActiveByTeamsFn             func(ctx *gin.Context, teamIDs []int64) ([]dbs.TeamMemberCount, error)
	countActiveByTeamExcludingUserFn func(ctx *gin.Context, teamID, excludeUserID int64) (int64, error)
	hasOwnerByTeamFn                 func(ctx *gin.Context, teamID int64) (bool, error)
	softDeleteFn                     func(ctx *gin.Context, id int64) error
	softDeleteByTeamIDFn             func(ctx *gin.Context, teamID int64) error
}

func (m *mockTeamUserDao) Create(ctx *gin.Context, tu *dbs.TeamUser) error {
	if m.createFn != nil {
		return m.createFn(ctx, tu)
	}
	return nil
}

func (m *mockTeamUserDao) FindByTeamAndUser(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
	if m.findByTeamAndUserFn != nil {
		return m.findByTeamAndUserFn(ctx, teamID, userID)
	}
	return nil, nil
}

func (m *mockTeamUserDao) FindByTeamID(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
	if m.findByTeamIDFn != nil {
		return m.findByTeamIDFn(ctx, teamID)
	}
	return nil, nil
}

func (m *mockTeamUserDao) FindActiveByTeamID(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
	if m.findActiveByTeamIDFn != nil {
		return m.findActiveByTeamIDFn(ctx, teamID)
	}
	return nil, nil
}

func (m *mockTeamUserDao) FindByUserID(ctx *gin.Context, userID int64) ([]dbs.TeamUser, error) {
	if m.findByUserIDFn != nil {
		return m.findByUserIDFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockTeamUserDao) CountActiveByTeam(ctx *gin.Context, teamID int64) (int64, error) {
	if m.countActiveByTeamFn != nil {
		return m.countActiveByTeamFn(ctx, teamID)
	}
	return 0, nil
}

func (m *mockTeamUserDao) CountActiveByTeams(ctx *gin.Context, teamIDs []int64) ([]dbs.TeamMemberCount, error) {
	if m.countActiveByTeamsFn != nil {
		return m.countActiveByTeamsFn(ctx, teamIDs)
	}
	return nil, nil
}

func (m *mockTeamUserDao) CountActiveByTeamExcludingUser(ctx *gin.Context, teamID, excludeUserID int64) (int64, error) {
	if m.countActiveByTeamExcludingUserFn != nil {
		return m.countActiveByTeamExcludingUserFn(ctx, teamID, excludeUserID)
	}
	return 0, nil
}

func (m *mockTeamUserDao) HasOwnerByTeam(ctx *gin.Context, teamID int64) (bool, error) {
	if m.hasOwnerByTeamFn != nil {
		return m.hasOwnerByTeamFn(ctx, teamID)
	}
	return false, nil
}

func (m *mockTeamUserDao) SoftDelete(ctx *gin.Context, id int64) error {
	if m.softDeleteFn != nil {
		return m.softDeleteFn(ctx, id)
	}
	return nil
}

func (m *mockTeamUserDao) SoftDeleteByTeamID(ctx *gin.Context, teamID int64) error {
	if m.softDeleteByTeamIDFn != nil {
		return m.softDeleteByTeamIDFn(ctx, teamID)
	}
	return nil
}

func (m *mockTeamUserDao) IncrementPaidInstallments(ctx *gin.Context, teamUserID int64) error {
	return nil
}
func (m *mockTeamUserDao) ActivateSubscription(ctx *gin.Context, teamUserID int64) error { return nil }
func (m *mockTeamUserDao) SetSubscriptionStatus(ctx *gin.Context, teamUserID int64, status string) error {
	return nil
}

// entrenadorCallerFindByTeamAndUser devuelve al testEntrenadorCallerID como entrenador,
// y delega el resto de las consultas (ej. el target user de AddUser/RemoveUser) a other.
func entrenadorCallerFindByTeamAndUser(other func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error)) func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
	return func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
		if userID == testEntrenadorCallerID {
			return &dbs.TeamUser{TeamID: teamID, UserID: userID, RoleInTeam: "entrenador"}, nil
		}
		if other != nil {
			return other(ctx, teamID, userID)
		}
		return nil, nil
	}
}

func TestTeamUserService_AddUser_Success(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		createFn: func(ctx *gin.Context, tu *dbs.TeamUser) error {
			tu.ID = 1
			return nil
		},
		countActiveByTeamFn: func(ctx *gin.Context, teamID int64) (int64, error) {
			return 2, nil
		},
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	resp, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int64(1), resp.UserID)
	assert.Equal(t, "corredor", resp.RoleInTeam)
}

func TestTeamUserService_AddUser_NotEntrenador(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{TeamID: teamID, UserID: userID, RoleInTeam: "corredor"}, nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, 2, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "solo el entrenador puede agregar usuarios al equipo")
}

func TestTeamUserService_AddUser_AssignsToMainGroup(t *testing.T) {
	groupUserCreateCalled := false
	mockTeamUserDao := &mockTeamUserDao{
		createFn: func(ctx *gin.Context, tu *dbs.TeamUser) error {
			tu.ID = 1
			return nil
		},
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1}, nil
		},
	}
	mockGroup := &mockGroupDao{
		getByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.Group, error) {
			return []dbs.Group{{ID: 9, TeamID: 1, IsMain: true}}, nil
		},
	}
	mockGroupUser := &mockGroupUserDao{
		createFn: func(ctx *gin.Context, gu *dbs.GroupUser) error {
			groupUserCreateCalled = true
			assert.Equal(t, int64(9), gu.GroupID)
			assert.Equal(t, int64(1), gu.UserID)
			return nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, mockGroup, mockGroupUser, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.NoError(t, err)
	assert.True(t, groupUserCreateCalled)
}

func TestTeamUserService_AddUser_NoMainGroup_StillSucceeds(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		createFn: func(ctx *gin.Context, tu *dbs.TeamUser) error {
			tu.ID = 1
			return nil
		},
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1}, nil
		},
	}
	mockGroup := &mockGroupDao{
		getByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.Group, error) {
			return []dbs.Group{}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, mockGroup, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	resp, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestTeamUserService_AddUser_TeamNotFound(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return nil, nil
		},
	}

	svc := NewTeamUserService(&mockTeamUserDao{}, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 999, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "equipo no encontrado")
}

func TestTeamUserService_AddUser_InvalidRole(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 20}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1, Name: "User"}, nil
		},
	}
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "entrenador",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "rol inválido")
}

func TestTeamUserService_AddUser_UserNotFound(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return nil, nil
		},
	}
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     999,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "usuario no encontrado")
}

func TestTeamUserService_AddUser_AlreadyMember(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1}, nil
		}),
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "el usuario ya pertenece a este equipo")
}

func TestTeamUserService_AddUser_MaxMembersReached(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
		countActiveByTeamFn: func(ctx *gin.Context, teamID int64) (int64, error) {
			return 10, nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "máximo de 10 miembros")
}

func TestTeamUserService_RemoveUser_Self(t *testing.T) {
	softDeleteCalled := false
	groupMembershipsEnded := false
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1, RoleInTeam: "corredor"}, nil
		},
		softDeleteFn: func(ctx *gin.Context, id int64) error {
			softDeleteCalled = true
			return nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}
	groupUserDao := &mockGroupUserDao{
		endActiveByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) error {
			groupMembershipsEnded = true
			return nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, groupUserDao, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, 1, 1)

	assert.NoError(t, err)
	assert.True(t, softDeleteCalled)
	assert.True(t, groupMembershipsEnded)
}

func TestTeamUserService_RemoveUser_EntrenadorRemovesOther(t *testing.T) {
	softDeleteCalled := false
	groupMembershipsEnded := false
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1, RoleInTeam: "corredor"}, nil
		}),
		softDeleteFn: func(ctx *gin.Context, id int64) error {
			softDeleteCalled = true
			return nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}
	groupUserDao := &mockGroupUserDao{
		endActiveByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) error {
			groupMembershipsEnded = true
			return nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, groupUserDao, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, testEntrenadorCallerID, 1)

	assert.NoError(t, err)
	assert.True(t, softDeleteCalled)
	assert.True(t, groupMembershipsEnded)
}

func TestTeamUserService_RemoveUser_EndGroupMembershipsError(t *testing.T) {
	softDeleteCalled := false
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1, RoleInTeam: "corredor"}, nil
		},
		softDeleteFn: func(ctx *gin.Context, id int64) error {
			softDeleteCalled = true
			return nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}
	groupUserDao := &mockGroupUserDao{
		endActiveByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) error {
			return errors.New("db error")
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, groupUserDao, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, 1, 1)

	assert.Error(t, err)
	assert.False(t, softDeleteCalled)
}

// TestTeamUserService_RemoveUser_NotifiesRemovedUser cubre el trigger de expulsión:
// el corredor removido recibe mail + push cuando el entrenador lo saca del equipo.
func TestTeamUserService_RemoveUser_NotifiesRemovedUser(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1, RoleInTeam: "corredor"}, nil
		}),
		softDeleteFn: func(ctx *gin.Context, id int64) error { return nil },
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, Name: "Los Pumas", OwnerID: testEntrenadorCallerID}, nil
		},
	}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: userID, Name: "Juan", Email: "juan@test.com"}, nil
		},
	}
	mailerMock := &mockMailer{}
	pushClient := &mockExpoPushClient{}
	pushTokenDao := mockPushTokenDao{
		mockFindByUserID: func(ctx *gin.Context, userID int64) ([]dbs.PushToken, error) {
			return []dbs.PushToken{{UserID: userID, Token: "ExponentPushToken[juan]"}}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, userDao, &mockGroupDao{}, &mockGroupUserDao{}, mailerMock, pushTokenDao, pushClient, nil, nil)
	err := svc.RemoveUser(nil, 1, testEntrenadorCallerID, 7)

	require.NoError(t, err)
	assert.True(t, mailerMock.sendEmailCalled)
	assert.Equal(t, "juan@test.com", mailerMock.lastTo)
	assert.Equal(t, mailer.EmailTypeTeamRemoved, mailerMock.lastEmailType)
	assert.Equal(t, "Los Pumas", mailerMock.lastData.TeamName)
	assert.Equal(t, 1, pushClient.sendCallCount)
	assert.Equal(t, "ExponentPushToken[juan]", pushClient.lastToken)
	assert.Equal(t, "team_removed", pushClient.lastData["type"])
	assert.Equal(t, "/teams", pushClient.lastData["route"])
}

// TestTeamUserService_RemoveUser_NotifiesOwnerOnSelfLeave cubre el trigger de
// "corredor deja el equipo": el entrenador recibe mail + push cuando un corredor
// se saca a sí mismo.
func TestTeamUserService_RemoveUser_NotifiesOwnerOnSelfLeave(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1, RoleInTeam: "corredor"}, nil
		},
		softDeleteFn: func(ctx *gin.Context, id int64) error { return nil },
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, Name: "Los Pumas", OwnerID: 99}, nil
		},
	}
	userDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			if userID == 99 {
				return &dbs.User{ID: 99, Name: "Coach", Email: "coach@test.com"}, nil
			}
			return &dbs.User{ID: userID, Name: "Juan", Email: "juan@test.com"}, nil
		},
	}
	mailerMock := &mockMailer{}
	pushClient := &mockExpoPushClient{}
	pushTokenDao := mockPushTokenDao{
		mockFindByUserID: func(ctx *gin.Context, userID int64) ([]dbs.PushToken, error) {
			return []dbs.PushToken{{UserID: 99, Token: "ExponentPushToken[coach]"}}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, userDao, &mockGroupDao{}, &mockGroupUserDao{}, mailerMock, pushTokenDao, pushClient, nil, nil)
	err := svc.RemoveUser(nil, 1, 7, 7)

	require.NoError(t, err)
	assert.True(t, mailerMock.sendEmailCalled)
	assert.Equal(t, "coach@test.com", mailerMock.lastTo)
	assert.Equal(t, mailer.EmailTypeTeamMemberLeft, mailerMock.lastEmailType)
	assert.Equal(t, "Juan", mailerMock.lastData.RelatedUserName)
	assert.Equal(t, 1, pushClient.sendCallCount)
	assert.Equal(t, "ExponentPushToken[coach]", pushClient.lastToken)
	assert.Equal(t, "team_member_left", pushClient.lastData["type"])
	assert.Equal(t, "/teams/1", pushClient.lastData["route"])
}

func TestTeamUserService_RemoveUser_NotSelfNotEntrenador(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1, RoleInTeam: "corredor"}, nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, 2, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "solo el entrenador puede quitar a otro usuario del equipo")
}

func TestTeamUserService_RemoveUser_TeamNotFound(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return nil, nil
		},
	}

	svc := NewTeamUserService(&mockTeamUserDao{}, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 999, 1, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "equipo no encontrado")
}

func TestTeamUserService_RemoveUser_NotMember(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return nil, nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, 999, 999)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "el usuario no pertenece a este equipo")
}

func TestTeamUserService_RemoveUser_CannotRemoveOwner(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1, RoleInTeam: "entrenador"}, nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, 1, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no se puede quitar al entrenador")
}

func TestTeamUserService_AddUser_TeamFindByIDError(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return nil, errors.New("db error")
		},
	}

	svc := NewTeamUserService(&mockTeamUserDao{}, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al agregar usuario al equipo")
}

func TestTeamUserService_AddUser_CallerRoleCheckError(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return nil, errors.New("db error")
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al agregar usuario al equipo")
}

func TestTeamUserService_AddUser_UserFindByIDError(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return nil, errors.New("db error")
		},
	}
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al agregar usuario al equipo")
}

func TestTeamUserService_AddUser_FindByTeamAndUserError(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return nil, errors.New("db error")
		}),
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al agregar usuario al equipo")
}

func TestTeamUserService_AddUser_CreateError(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
		countActiveByTeamFn: func(ctx *gin.Context, teamID int64) (int64, error) {
			return 2, nil
		},
		createFn: func(ctx *gin.Context, tu *dbs.TeamUser) error {
			return errors.New("db error")
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al agregar usuario al equipo")
}

func TestTeamUserService_RemoveUser_TeamFindByIDError(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return nil, errors.New("db error")
		},
	}

	svc := NewTeamUserService(&mockTeamUserDao{}, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, 1, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al quitar usuario del equipo")
}

func TestTeamUserService_RemoveUser_FindByTeamAndUserError(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return nil, errors.New("db error")
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, 1, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al quitar usuario del equipo")
}

func TestTeamUserService_RemoveUser_SoftDeleteError(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{ID: 1, RoleInTeam: "corredor"}, nil
		},
		softDeleteFn: func(ctx *gin.Context, id int64) error {
			return errors.New("db error")
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	err := svc.RemoveUser(nil, 1, 1, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al quitar usuario del equipo")
}

func TestTeamUserService_AddUser_CountError(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(nil),
		countActiveByTeamFn: func(ctx *gin.Context, teamID int64) (int64, error) {
			return 0, errors.New("db error")
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1, MaxMembers: 10}, nil
		},
	}
	mockUserDao := &mockUserDaoForUserRole{
		findByIDFn: func(ctx *gin.Context, userID int64) (*dbs.User, error) {
			return &dbs.User{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, mockUserDao, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.AddUser(nil, 1, testEntrenadorCallerID, &teamuser.AddTeamUserRequest{
		UserID:     1,
		RoleInTeam: "corredor",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al agregar usuario al equipo")
}

func TestTeamUserService_GetUsersByTeam_Success(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
			return []dbs.TeamUser{
				{ID: 1, TeamID: 1, UserID: 10, RoleInTeam: "entrenador", Status: "active"},
				{ID: 2, TeamID: 1, UserID: 20, RoleInTeam: "corredor", Status: "active"},
			}, nil
		},
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{TeamID: teamID, UserID: userID}, nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	resp, err := svc.GetUsersByTeam(nil, 1, 10)

	assert.NoError(t, err)
	assert.Len(t, resp, 2)
	assert.Equal(t, int64(10), resp[0].UserID)
	assert.Equal(t, "entrenador", resp[0].RoleInTeam)
}

func TestTeamUserService_GetUsersByTeam_TeamNotFound(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return nil, nil
		},
	}

	svc := NewTeamUserService(&mockTeamUserDao{}, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.GetUsersByTeam(nil, 999, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "equipo no encontrado")
}

func TestTeamUserService_GetUsersByTeam_TeamFindByIDError(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return nil, errors.New("db error")
		},
	}

	svc := NewTeamUserService(&mockTeamUserDao{}, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.GetUsersByTeam(nil, 1, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al obtener usuarios del equipo")
}

func TestTeamUserService_GetUsersByTeam_NotMember(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(&mockTeamUserDao{}, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.GetUsersByTeam(nil, 1, 99)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "el usuario no pertenece a este equipo")
}

func TestTeamUserService_GetUsersByTeam_AuthorizesFromRoster(t *testing.T) {
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
			return []dbs.TeamUser{{ID: 1, TeamID: teamID, UserID: 1, RoleInTeam: "corredor", Status: "active"}}, nil
		},
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			t.Fatal("no debe consultar la membresía del caller por separado")
			return nil, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	resp, err := svc.GetUsersByTeam(nil, 1, 1)

	assert.NoError(t, err)
	assert.Len(t, resp, 1)
}

func TestTeamUserService_GetUsersByTeam_FindByTeamIDError(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
			return nil, errors.New("db error")
		},
		findByTeamAndUserFn: func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return &dbs.TeamUser{TeamID: teamID, UserID: userID}, nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	_, err := svc.GetUsersByTeam(nil, 1, 1)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al obtener usuarios del equipo")
}

func TestTeamUserService_GetUsersByTeam_CallerOnlyRoster(t *testing.T) {
	mockTeamUserDao := &mockTeamUserDao{
		findByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
			return []dbs.TeamUser{{ID: 1, TeamID: 1, UserID: 1, RoleInTeam: "entrenador", Status: "active"}}, nil
		},
	}
	mockTeamDao := &mockTeamDao{
		findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
			return &dbs.Team{ID: 1}, nil
		},
	}

	svc := NewTeamUserService(mockTeamUserDao, mockTeamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, nil, nil)
	resp, err := svc.GetUsersByTeam(nil, 1, 1)

	assert.NoError(t, err)
	assert.Len(t, resp, 1)
}

func TestTeamUserService_GetUsersByTeam_QueryCountConstante(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := &dbs.User{Name: "Roster", Surname: "Owner", Email: "roster-qc-owner@test.com", DNI: "57000201", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
	require.NoError(t, db.Create(owner).Error)
	team := &dbs.Team{Name: "Roster QC team", MaxMembers: 20, OwnerID: owner.ID}
	require.NoError(t, db.Create(team).Error)

	addMember := func(i int) *dbs.User {
		user := &dbs.User{Name: "Roster", Surname: fmt.Sprintf("Member %d", i), Email: fmt.Sprintf("roster-qc-%d@test.com", i), DNI: fmt.Sprintf("5700021%d", i), BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed"}
		require.NoError(t, db.Create(user).Error)
		require.NoError(t, db.Create(&dbs.TeamUser{TeamID: team.ID, UserID: user.ID, RoleInTeam: "corredor", Status: "active", AssignmentDate: time.Now()}).Error)
		return user
	}

	caller := addMember(1)
	counter := 0
	cdb := countingDB(t, db, &counter)
	svc := NewTeamUserService(daos.NewTeamUserDao(cdb), daos.NewTeamDao(cdb), nil, nil, nil, nil, nil, nil, nil, nil)

	resp, err := svc.GetUsersByTeam(nil, team.ID, caller.ID)
	require.NoError(t, err)
	require.Len(t, resp, 1)
	assert.Equal(t, 2, counter, "equipo + roster")

	for i := 2; i <= 5; i++ {
		addMember(i)
	}
	counter = 0
	resp, err = svc.GetUsersByTeam(nil, team.ID, caller.ID)
	require.NoError(t, err)
	require.Len(t, resp, 5)
	assert.Equal(t, 2, counter, "el roster no escala el conteo de queries")
}

// leaveDebtService arma el servicio para los casos de salida con deuda: el
// corredor 1 se quiere ir del equipo 1 con la membresía que se pase.
func leaveDebtService(member *dbs.TeamUser, installDao daos.InstallmentDaoInterface, softDeleted *bool) TeamUserServiceInterface {
	teamUserDao := &mockTeamUserDao{
		findByTeamAndUserFn: entrenadorCallerFindByTeamAndUser(func(ctx *gin.Context, teamID, userID int64) (*dbs.TeamUser, error) {
			return member, nil
		}),
		softDeleteFn: func(ctx *gin.Context, id int64) error {
			*softDeleted = true
			return nil
		},
	}
	// El equipo ya no cobra: la deuda sale de la membresía, no de la cuota actual.
	teamDao := &mockTeamDao{findByIDFn: func(ctx *gin.Context, id int64) (*dbs.Team, error) {
		return &dbs.Team{ID: 1, MembershipFee: 0}, nil
	}}
	return NewTeamUserService(teamUserDao, teamDao, &mockUserDaoForUserRole{}, &mockGroupDao{}, &mockGroupUserDao{}, &mockMailer{}, mockPushTokenDao{}, &mockExpoPushClient{}, installDao, nil)
}

func TestTeamUserService_RemoveUser_SelfWithComputedDebtIsBlocked(t *testing.T) {
	softDeleted := false
	member := &dbs.TeamUser{ID: 1, RoleInTeam: "corredor", InitAmount: 12000, AssignmentDate: time.Now().AddDate(0, -2, -3)}
	err := leaveDebtService(member, &mockInstallmentDao{}, &softDeleted).RemoveUser(nil, 1, 1, 1)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTeamLeaveWithDebt)
	assert.Contains(t, err.Error(), "tenés 3 cuotas sin pagar")
	assert.False(t, softDeleted)
}

func TestTeamUserService_RemoveUser_SelfWithUnpaidFirstInstallmentIsBlocked(t *testing.T) {
	softDeleted := false
	member := &dbs.TeamUser{ID: 1, RoleInTeam: "corredor", InitAmount: 12000, AssignmentDate: time.Now()}
	err := leaveDebtService(member, nil, &softDeleted).RemoveUser(nil, 1, 1, 1)

	assert.ErrorIs(t, err, ErrTeamLeaveWithDebt)
	assert.Contains(t, err.Error(), "tenés 1 cuota sin pagar")
	assert.False(t, softDeleted)
}

func TestTeamUserService_RemoveUser_SelfUpToDateCanLeave(t *testing.T) {
	softDeleted := false
	// Pagó la #1; la #2 vence dentro de un mes.
	member := &dbs.TeamUser{ID: 1, RoleInTeam: "corredor", InitAmount: 12000, PaidInstallments: 1, AssignmentDate: time.Now().AddDate(0, 0, -1)}
	err := leaveDebtService(member, &mockInstallmentDao{}, &softDeleted).RemoveUser(nil, 1, 1, 1)

	assert.NoError(t, err)
	assert.True(t, softDeleted)
}

func TestTeamUserService_RemoveUser_SelfWithOverdueInstallmentRowIsBlocked(t *testing.T) {
	softDeleted := false
	overdue := time.Now().AddDate(0, 0, -3)
	// El contador dice que está al día, pero hay una cuota pending vencida como fila.
	member := &dbs.TeamUser{ID: 1, RoleInTeam: "corredor", InitAmount: 12000, PaidInstallments: 1, AssignmentDate: time.Now().AddDate(0, 0, -1)}
	installDao := &mockInstallmentDao{findPendingByTeamFn: func(ctx *gin.Context, teamID, userID int64) ([]dbs.Installment, error) {
		return []dbs.Installment{{ID: 9, Status: "pending", DueDate: &overdue}}, nil
	}}
	err := leaveDebtService(member, installDao, &softDeleted).RemoveUser(nil, 1, 1, 1)

	assert.ErrorIs(t, err, ErrTeamLeaveWithDebt)
	assert.False(t, softDeleted)
}

func TestTeamUserService_RemoveUser_SelfDebtCheckDaoError(t *testing.T) {
	softDeleted := false
	member := &dbs.TeamUser{ID: 1, RoleInTeam: "corredor", InitAmount: 12000, PaidInstallments: 1, AssignmentDate: time.Now().AddDate(0, 0, -1)}
	installDao := &mockInstallmentDao{findPendingByTeamFn: func(ctx *gin.Context, teamID, userID int64) ([]dbs.Installment, error) {
		return nil, errors.New("db down")
	}}
	err := leaveDebtService(member, installDao, &softDeleted).RemoveUser(nil, 1, 1, 1)

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrTeamLeaveWithDebt)
	assert.False(t, softDeleted)
}

func TestTeamUserService_RemoveUser_TrainerCanRemoveRunnerWithDebt(t *testing.T) {
	softDeleted := false
	member := &dbs.TeamUser{ID: 1, RoleInTeam: "corredor", InitAmount: 12000, AssignmentDate: time.Now().AddDate(0, -2, -3)}
	err := leaveDebtService(member, &mockInstallmentDao{}, &softDeleted).RemoveUser(nil, 1, testEntrenadorCallerID, 1)

	assert.NoError(t, err)
	assert.True(t, softDeleted, "sacarlo perdona la deuda")
}

// previewRosterFixture crea un equipo con dos grupos, dos miembros y una foto,
// y devuelve los IDs listos para GetPublicRoster. Las filas se crean con el db
// real para ejercitar los DAOs batch del roster.
func previewRosterFixture(t *testing.T, db *gorm.DB) (teamID int64, groupIDs []int64, memberIDs []int64, assignment time.Time) {
	t.Helper()
	newUser := func(dni, email, name, surname string, photoKey *string) *dbs.User {
		u := &dbs.User{
			Name: name, Surname: surname, Email: email, DNI: dni,
			BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
			PhotoKey: photoKey,
		}
		require.NoError(t, db.Create(u).Error)
		return u
	}

	photoKey := "users/7.jpg"
	owner := newUser("58000001", "preview-owner@test.com", "Ornella", "Owner", nil)
	member := newUser("58000002", "preview-member@test.com", "Ana", "Pérez", &photoKey)

	teamDB := &dbs.Team{Name: "Preview team", MaxMembers: 20, OwnerID: owner.ID}
	require.NoError(t, db.Create(teamDB).Error)

	mainGroup := &dbs.Group{Name: "Principal", TeamID: teamDB.ID, IsMain: true}
	secondGroup := &dbs.Group{Name: "Avanzado", TeamID: teamDB.ID}
	require.NoError(t, db.Create(mainGroup).Error)
	require.NoError(t, db.Create(secondGroup).Error)

	assignment = time.Now().UTC().Truncate(time.Second)
	require.NoError(t, db.Create(&dbs.TeamUser{TeamID: teamDB.ID, UserID: owner.ID, RoleInTeam: "entrenador", Status: "active", AssignmentDate: assignment}).Error)
	require.NoError(t, db.Create(&dbs.TeamUser{TeamID: teamDB.ID, UserID: member.ID, RoleInTeam: "corredor", Status: "active", AssignmentDate: assignment}).Error)

	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: mainGroup.ID, UserID: owner.ID, DateStart: assignment}).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: secondGroup.ID, UserID: owner.ID, DateStart: assignment}).Error)
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: mainGroup.ID, UserID: member.ID, DateStart: assignment}).Error)
	// Duplicado activo del mismo grupo: el contrato promete IDs únicos.
	require.NoError(t, db.Create(&dbs.GroupUser{GroupID: mainGroup.ID, UserID: member.ID, DateStart: assignment}).Error)

	return teamDB.ID, []int64{mainGroup.ID, secondGroup.ID}, []int64{owner.ID, member.ID}, assignment
}

func TestTeamUserService_GetPublicRoster_MapsPublicFieldsOnly(t *testing.T) {
	db := testutils.SetupTestDB(t)
	teamID, groupIDs, memberIDs, assignment := previewRosterFixture(t, db)

	svc := NewTeamUserService(daos.NewTeamUserDao(db), nil, daos.NewUserDao(db), nil, daos.NewGroupUserDao(db), nil, nil, nil, nil, nil)
	members, err := svc.GetPublicRoster(nil, teamID, groupIDs)

	require.NoError(t, err)
	require.Len(t, members, 2)

	byUser := make(map[int64]team.TeamPreviewMember, len(members))
	for _, m := range members {
		byUser[m.UserID] = m
	}

	owner, ok := byUser[memberIDs[0]]
	require.True(t, ok)
	assert.Equal(t, "Ornella", owner.Name)
	assert.Equal(t, "Owner", owner.Surname)
	assert.Nil(t, owner.PhotoURL)
	assert.Equal(t, []int64{groupIDs[0], groupIDs[1]}, owner.GroupIDs)
	assert.True(t, assignment.Equal(owner.JoinedAt))

	member, ok := byUser[memberIDs[1]]
	require.True(t, ok)
	assert.Equal(t, "Ana", member.Name)
	assert.Equal(t, "Pérez", member.Surname)
	require.NotNil(t, member.PhotoURL)
	assert.Contains(t, *member.PhotoURL, "users/7.jpg")
	assert.Equal(t, []int64{groupIDs[0]}, member.GroupIDs, "group_ids deduplicado y ordenado")

	// El JSON público no puede filtrar email, rol ni estado.
	raw, err := json.Marshal(member)
	require.NoError(t, err)
	body := string(raw)
	assert.NotContains(t, body, "email")
	assert.NotContains(t, body, "role")
	assert.NotContains(t, body, "status")
	assert.Contains(t, body, `"group_ids":`)
	assert.Contains(t, body, `"joined_at":`)
}

func TestTeamUserService_GetPublicRoster_NoGroups(t *testing.T) {
	db := testutils.SetupTestDB(t)
	teamID, _, _, _ := previewRosterFixture(t, db)

	svc := NewTeamUserService(daos.NewTeamUserDao(db), nil, daos.NewUserDao(db), nil, daos.NewGroupUserDao(db), nil, nil, nil, nil, nil)
	members, err := svc.GetPublicRoster(nil, teamID, nil)

	require.NoError(t, err)
	require.Len(t, members, 2)
	for _, m := range members {
		assert.NotNil(t, m.GroupIDs)
		assert.Empty(t, m.GroupIDs)
	}
	raw, err := json.Marshal(members)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"group_ids":[]`)
	assert.NotContains(t, string(raw), `"group_ids":null`)
}

func TestTeamUserService_GetPublicRoster_QueryCountConstante(t *testing.T) {
	db := testutils.SetupTestDB(t)
	teamID, groupIDs, _, _ := previewRosterFixture(t, db)

	counter := 0
	cdb := countingDB(t, db, &counter)
	svc := NewTeamUserService(daos.NewTeamUserDao(cdb), nil, daos.NewUserDao(cdb), nil, daos.NewGroupUserDao(cdb), nil, nil, nil, nil, nil)

	members, err := svc.GetPublicRoster(nil, teamID, groupIDs)
	require.NoError(t, err)
	require.Len(t, members, 2)
	assert.Equal(t, 3, counter, "miembros + membresías de grupo + usuarios")

	for i := 0; i < 5; i++ {
		user := &dbs.User{
			Name: "Extra", Surname: fmt.Sprintf("Member %d", i), Email: fmt.Sprintf("preview-extra-%d@test.com", i),
			DNI: fmt.Sprintf("5800010%d", i), BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
		}
		require.NoError(t, db.Create(user).Error)
		require.NoError(t, db.Create(&dbs.TeamUser{TeamID: teamID, UserID: user.ID, RoleInTeam: "corredor", Status: "active", AssignmentDate: time.Now()}).Error)
		require.NoError(t, db.Create(&dbs.GroupUser{GroupID: groupIDs[0], UserID: user.ID, DateStart: time.Now()}).Error)
	}

	counter = 0
	members, err = svc.GetPublicRoster(nil, teamID, groupIDs)
	require.NoError(t, err)
	require.Len(t, members, 7)
	assert.Equal(t, 3, counter, "el roster no escala el conteo de queries")
}

func TestTeamUserService_GetPublicRoster_TeamUsersError(t *testing.T) {
	svc := NewTeamUserService(
		&mockTeamUserDao{findActiveByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
			return nil, errors.New("db error")
		}},
		nil, &mockUserDaoForUserRole{}, nil, &mockGroupUserDao{}, nil, nil, nil, nil, nil,
	)

	_, err := svc.GetPublicRoster(nil, 1, []int64{1})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al obtener el roster del equipo")
}

func TestTeamUserService_GetPublicRoster_GroupUsersError(t *testing.T) {
	svc := NewTeamUserService(
		&mockTeamUserDao{findActiveByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
			return []dbs.TeamUser{{TeamID: 1, UserID: 7}}, nil
		}},
		nil, &mockUserDaoForUserRole{}, nil,
		&mockGroupUserDao{findByGroupIDsFn: func(ctx *gin.Context, groupIDs []int64) ([]dbs.GroupUser, error) {
			return nil, errors.New("db error")
		}},
		nil, nil, nil, nil, nil,
	)

	_, err := svc.GetPublicRoster(nil, 1, []int64{10})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al obtener el roster del equipo")
}

func TestTeamUserService_GetPublicRoster_UsersError(t *testing.T) {
	svc := NewTeamUserService(
		&mockTeamUserDao{findActiveByTeamIDFn: func(ctx *gin.Context, teamID int64) ([]dbs.TeamUser, error) {
			return []dbs.TeamUser{{TeamID: 1, UserID: 7}}, nil
		}},
		nil,
		&mockUserDaoForUserRole{findByIDsFn: func(ctx *gin.Context, userIDs []int64) ([]*dbs.User, error) {
			return nil, errors.New("db error")
		}},
		nil, &mockGroupUserDao{}, nil, nil, nil, nil, nil,
	)

	_, err := svc.GetPublicRoster(nil, 1, nil)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "error al obtener el roster del equipo")
}

func TestTeamPreviewMember_JSONHasNoEmail(t *testing.T) {
	raw, err := json.Marshal(team.TeamPreviewMember{UserID: 7, Name: "Ana", Surname: "Pérez", GroupIDs: []int64{}})
	require.NoError(t, err)

	assert.NotContains(t, string(raw), "email")
	assert.NotContains(t, string(raw), "role")
	assert.NotContains(t, string(raw), "status")
	assert.Contains(t, string(raw), `"group_ids":[]`)
}

func TestTeamUserService_GetPublicRoster_OnlyActiveMembers(t *testing.T) {
	db := testutils.SetupTestDB(t)
	newUser := func(dni, email string) *dbs.User {
		u := &dbs.User{
			Name: "Roster", Surname: dni, Email: email, DNI: dni,
			BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
		}
		require.NoError(t, db.Create(u).Error)
		return u
	}

	owner := newUser("58000201", "roster-active-owner@test.com")
	pending := newUser("58000202", "roster-active-pending@test.com")
	inactive := newUser("58000203", "roster-active-inactive@test.com")
	deleted := newUser("58000204", "roster-active-deleted@test.com")
	teamDB := &dbs.Team{Name: "Roster active team", MaxMembers: 20, OwnerID: owner.ID}
	require.NoError(t, db.Create(teamDB).Error)

	activeRow := &dbs.TeamUser{TeamID: teamDB.ID, UserID: owner.ID, RoleInTeam: "entrenador", Status: "active", AssignmentDate: time.Now()}
	pendingRow := &dbs.TeamUser{TeamID: teamDB.ID, UserID: pending.ID, RoleInTeam: "corredor", Status: "active", SubscriptionStatus: "first_payment_pending", AssignmentDate: time.Now()}
	inactiveRow := &dbs.TeamUser{TeamID: teamDB.ID, UserID: inactive.ID, RoleInTeam: "corredor", Status: "inactive", AssignmentDate: time.Now()}
	deletedRow := &dbs.TeamUser{TeamID: teamDB.ID, UserID: deleted.ID, RoleInTeam: "corredor", Status: "active", AssignmentDate: time.Now()}
	for _, tu := range []*dbs.TeamUser{activeRow, pendingRow, inactiveRow, deletedRow} {
		require.NoError(t, db.Create(tu).Error)
	}
	require.NoError(t, db.Model(&dbs.TeamUser{}).Where("id = ?", deletedRow.ID).Update("deleted_at", time.Now()).Error)

	svc := NewTeamUserService(daos.NewTeamUserDao(db), nil, daos.NewUserDao(db), nil, daos.NewGroupUserDao(db), nil, nil, nil, nil, nil)
	members, err := svc.GetPublicRoster(nil, teamDB.ID, nil)

	require.NoError(t, err)
	require.Len(t, members, 2, "solo miembros activos: owner + first_payment_pending")
	ids := []int64{members[0].UserID, members[1].UserID}
	assert.Contains(t, ids, owner.ID)
	assert.Contains(t, ids, pending.ID)
	assert.NotContains(t, ids, inactive.ID)
	assert.NotContains(t, ids, deleted.ID)
}

func TestTeamUserService_GetPublicRoster_EmptyRoster(t *testing.T) {
	db := testutils.SetupTestDB(t)
	owner := &dbs.User{
		Name: "Empty", Surname: "Owner", Email: "roster-empty-owner@test.com", DNI: "58000301",
		BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), Password: "hashed",
	}
	require.NoError(t, db.Create(owner).Error)
	teamDB := &dbs.Team{Name: "Empty roster team", MaxMembers: 20, OwnerID: owner.ID}
	require.NoError(t, db.Create(teamDB).Error)

	svc := NewTeamUserService(daos.NewTeamUserDao(db), nil, daos.NewUserDao(db), nil, daos.NewGroupUserDao(db), nil, nil, nil, nil, nil)
	members, err := svc.GetPublicRoster(nil, teamDB.ID, nil)

	require.NoError(t, err)
	require.NotNil(t, members, "roster vacío debe ser [] no null")
	assert.Empty(t, members)
	raw, err := json.Marshal(members)
	require.NoError(t, err)
	assert.Equal(t, "[]", string(raw))
}
