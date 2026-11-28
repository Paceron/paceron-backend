package delegates

import (
	"encoding/json"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/group"
	"simple-arq-golang/cmd/api/domains/team"
	"simple-arq-golang/cmd/api/domains/teamuser"
)

type mockTeamServiceForDelegate struct {
	createFn  func(ctx *gin.Context, ownerID int64, req *team.CreateTeamRequest) (*team.TeamResponse, error)
	getByIDFn func(ctx *gin.Context, id int64) (*team.TeamResponse, error)
}

func (m *mockTeamServiceForDelegate) Create(ctx *gin.Context, ownerID int64, req *team.CreateTeamRequest) (*team.TeamResponse, error) {
	if m.createFn != nil {
		return m.createFn(ctx, ownerID, req)
	}
	return nil, nil
}
func (m *mockTeamServiceForDelegate) Update(ctx *gin.Context, id int64, callerID int64, req *team.UpdateTeamRequest) (*team.TeamResponse, error) {
	return nil, nil
}
func (m *mockTeamServiceForDelegate) Delete(ctx *gin.Context, id int64, userID int64) error {
	return nil
}
func (m *mockTeamServiceForDelegate) GetByID(ctx *gin.Context, id int64) (*team.TeamResponse, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}
func (m *mockTeamServiceForDelegate) GetAll(ctx *gin.Context, ownerID *int64, memberID *int64) ([]team.TeamResponse, error) {
	return nil, nil
}
func (m *mockTeamServiceForDelegate) UpdateAddress(ctx *gin.Context, id int64, callerID int64, req *team.UpdateTeamAddressRequest) (*team.TeamResponse, error) {
	return nil, nil
}

func (m *mockTeamServiceForDelegate) UploadIcon(ctx *gin.Context, id int64, callerID int64, content []byte) (*string, error) {
	return nil, nil
}

func (m *mockTeamServiceForDelegate) DeleteIcon(ctx *gin.Context, id int64, callerID int64) error {
	return nil
}

func (m *mockTeamServiceForDelegate) Search(ctx *gin.Context, callerID int64, filters team.SearchFilters, page int) (*team.TeamSearchResponse, error) {
	return nil, nil
}

type mockGroupServiceForDelegate struct {
	createFn        func(ctx *gin.Context, callerID int64, req *group.CreateGroupRequest) (*group.GroupResponse, error)
	getAllFn        func(ctx *gin.Context, teamID *int64, userID *int64) ([]group.GroupResponse, error)
	createCalled    bool
	lastCreateReq   *group.CreateGroupRequest
	lastCreateOwner int64
}

func (m *mockGroupServiceForDelegate) Create(ctx *gin.Context, callerID int64, req *group.CreateGroupRequest) (*group.GroupResponse, error) {
	m.createCalled = true
	m.lastCreateReq = req
	m.lastCreateOwner = callerID
	if m.createFn != nil {
		return m.createFn(ctx, callerID, req)
	}
	return &group.GroupResponse{ID: 1, Name: req.Name, TeamID: req.TeamID, IsMain: req.IsMain}, nil
}
func (m *mockGroupServiceForDelegate) Update(ctx *gin.Context, id int64, callerID int64, req *group.UpdateGroupRequest) (*group.GroupResponse, error) {
	return nil, nil
}
func (m *mockGroupServiceForDelegate) Delete(ctx *gin.Context, id int64, userID int64) error {
	return nil
}
func (m *mockGroupServiceForDelegate) GetByID(ctx *gin.Context, id int64) (*group.GroupResponse, error) {
	return nil, nil
}
func (m *mockGroupServiceForDelegate) GetAll(ctx *gin.Context, teamID *int64, userID *int64) ([]group.GroupResponse, error) {
	if m.getAllFn != nil {
		return m.getAllFn(ctx, teamID, userID)
	}
	return nil, nil
}

type mockTeamUserServiceForDelegate struct {
	getPublicRosterFn func(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error)
}

func (m *mockTeamUserServiceForDelegate) AddUser(ctx *gin.Context, teamID int64, callerID int64, req *teamuser.AddTeamUserRequest) (*teamuser.TeamUserResponse, error) {
	return nil, nil
}
func (m *mockTeamUserServiceForDelegate) RemoveUser(ctx *gin.Context, teamID, callerID, targetUserID int64) error {
	return nil
}
func (m *mockTeamUserServiceForDelegate) GetUsersByTeam(ctx *gin.Context, teamID int64, callerID int64) ([]teamuser.TeamUserResponse, error) {
	return nil, nil
}
func (m *mockTeamUserServiceForDelegate) GetPublicRoster(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error) {
	if m.getPublicRosterFn != nil {
		return m.getPublicRosterFn(ctx, teamID, groupIDs)
	}
	return nil, nil
}

func TestTeamDelegate_CreateTeam_CreatesDefaultGroupWhenFlagOmitted(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		createFn: func(ctx *gin.Context, ownerID int64, req *team.CreateTeamRequest) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: 1, Name: req.Name}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{}

	d := NewTeamDelegate(teamSvc, groupSvc, &mockTeamUserServiceForDelegate{})
	_, err := d.CreateTeam(nil, 1, &team.CreateTeamRequest{Name: "Equipo Alpha"})

	assert.NoError(t, err)
	assert.True(t, groupSvc.createCalled)
	assert.True(t, groupSvc.lastCreateReq.IsMain)
	assert.Equal(t, int64(1), groupSvc.lastCreateOwner)
}

func TestTeamDelegate_CreateTeam_CreatesDefaultGroupWhenTrue(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		createFn: func(ctx *gin.Context, ownerID int64, req *team.CreateTeamRequest) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: 1, Name: req.Name}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{}

	d := NewTeamDelegate(teamSvc, groupSvc, &mockTeamUserServiceForDelegate{})
	createDefault := true
	_, err := d.CreateTeam(nil, 1, &team.CreateTeamRequest{Name: "Equipo Alpha", CreateDefaultGroup: &createDefault})

	assert.NoError(t, err)
	assert.True(t, groupSvc.createCalled)
}

func TestTeamDelegate_CreateTeam_SkipsDefaultGroupWhenExplicitFalse(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		createFn: func(ctx *gin.Context, ownerID int64, req *team.CreateTeamRequest) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: 1, Name: req.Name}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{}

	d := NewTeamDelegate(teamSvc, groupSvc, &mockTeamUserServiceForDelegate{})
	createDefault := false
	_, err := d.CreateTeam(nil, 1, &team.CreateTeamRequest{Name: "Equipo Alpha", CreateDefaultGroup: &createDefault})

	assert.NoError(t, err)
	assert.False(t, groupSvc.createCalled)
}

func TestTeamDelegate_CreateTeam_TeamCreateError(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		createFn: func(ctx *gin.Context, ownerID int64, req *team.CreateTeamRequest) (*team.TeamResponse, error) {
			return nil, assert.AnError
		},
	}
	groupSvc := &mockGroupServiceForDelegate{}

	d := NewTeamDelegate(teamSvc, groupSvc, &mockTeamUserServiceForDelegate{})
	_, err := d.CreateTeam(nil, 1, &team.CreateTeamRequest{Name: "Equipo Alpha"})

	assert.Error(t, err)
	assert.False(t, groupSvc.createCalled)
}

func TestTeamDelegate_GetPublicPreview_ComposesTeamGroupsAndRoster(t *testing.T) {
	photo := "https://media.test/users/7.jpg"
	teamSvc := &mockTeamServiceForDelegate{
		getByIDFn: func(ctx *gin.Context, id int64) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: id, Name: "Alpha", CanReceivePayments: true, Visible: true, ShowGroupsToRunners: true}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{
		getAllFn: func(ctx *gin.Context, teamID *int64, userID *int64) ([]group.GroupResponse, error) {
			require.NotNil(t, teamID)
			assert.Equal(t, int64(1), *teamID)
			assert.Nil(t, userID, "la vista previa no filtra grupos por caller")
			return []group.GroupResponse{{ID: 10, Name: "Principal", TeamID: 1, IsMain: true}}, nil
		},
	}
	var gotGroupIDs []int64
	teamUserSvc := &mockTeamUserServiceForDelegate{
		getPublicRosterFn: func(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error) {
			assert.Equal(t, int64(1), teamID)
			gotGroupIDs = groupIDs
			return []team.TeamPreviewMember{{UserID: 7, Name: "Ana", Surname: "Pérez", PhotoURL: &photo, GroupIDs: []int64{10}}}, nil
		},
	}

	d := NewTeamDelegate(teamSvc, groupSvc, teamUserSvc)
	preview, err := d.GetPublicPreview(nil, 1)

	require.NoError(t, err)
	require.NotNil(t, preview)
	assert.Equal(t, int64(1), preview.Team.ID)
	assert.True(t, preview.Team.CanReceivePayments)
	require.Len(t, preview.Groups, 1)
	require.Len(t, preview.Members, 1)
	assert.Equal(t, "Ana", preview.Members[0].Name)
	assert.Equal(t, []int64{10}, gotGroupIDs, "el roster recibe los grupos ya resueltos")
}

func TestTeamDelegate_GetPublicPreview_TeamNotFound(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		getByIDFn: func(ctx *gin.Context, id int64) (*team.TeamResponse, error) {
			return nil, assert.AnError
		},
	}
	groupSvc := &mockGroupServiceForDelegate{getAllFn: func(ctx *gin.Context, teamID *int64, userID *int64) ([]group.GroupResponse, error) {
		t.Fatal("no debe consultar grupos si el equipo no existe")
		return nil, nil
	}}

	d := NewTeamDelegate(teamSvc, groupSvc, &mockTeamUserServiceForDelegate{})
	_, err := d.GetPublicPreview(nil, 99)

	assert.Error(t, err)
}

func TestTeamDelegate_GetPublicPreview_GroupsError(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		getByIDFn: func(ctx *gin.Context, id int64) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: id, Visible: true, ShowGroupsToRunners: true}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{
		getAllFn: func(ctx *gin.Context, teamID *int64, userID *int64) ([]group.GroupResponse, error) {
			return nil, assert.AnError
		},
	}

	d := NewTeamDelegate(teamSvc, groupSvc, &mockTeamUserServiceForDelegate{})
	_, err := d.GetPublicPreview(nil, 1)

	assert.Error(t, err)
}

func TestTeamDelegate_GetPublicPreview_RosterError(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		getByIDFn: func(ctx *gin.Context, id int64) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: id, Visible: true, ShowGroupsToRunners: true}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{}
	teamUserSvc := &mockTeamUserServiceForDelegate{
		getPublicRosterFn: func(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error) {
			return nil, assert.AnError
		},
	}

	d := NewTeamDelegate(teamSvc, groupSvc, teamUserSvc)
	_, err := d.GetPublicPreview(nil, 1)

	assert.Error(t, err)
}

func TestTeamDelegate_GetPublicPreview_NotVisibleIsNotFound(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		getByIDFn: func(ctx *gin.Context, id int64) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: id, Visible: false}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{
		getAllFn: func(ctx *gin.Context, teamID *int64, userID *int64) ([]group.GroupResponse, error) {
			t.Fatal("no debe leer grupos de un equipo no visible")
			return nil, nil
		},
	}
	teamUserSvc := &mockTeamUserServiceForDelegate{
		getPublicRosterFn: func(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error) {
			t.Fatal("no debe leer el roster de un equipo no visible")
			return nil, nil
		},
	}

	d := NewTeamDelegate(teamSvc, groupSvc, teamUserSvc)
	_, err := d.GetPublicPreview(nil, 1)

	require.Error(t, err)
	assert.Equal(t, "equipo no encontrado", err.Error())
}

func TestTeamDelegate_GetPublicPreview_HidesGroupsWhenFlagOff(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		getByIDFn: func(ctx *gin.Context, id int64) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: id, Visible: true, ShowGroupsToRunners: false}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{
		getAllFn: func(ctx *gin.Context, teamID *int64, userID *int64) ([]group.GroupResponse, error) {
			t.Fatal("show_groups_to_runners=false no debe leer grupos")
			return nil, nil
		},
	}
	var gotGroupIDs []int64
	teamUserSvc := &mockTeamUserServiceForDelegate{
		getPublicRosterFn: func(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error) {
			gotGroupIDs = groupIDs
			return []team.TeamPreviewMember{{UserID: 7, Name: "Ana", GroupIDs: []int64{}}}, nil
		},
	}

	d := NewTeamDelegate(teamSvc, groupSvc, teamUserSvc)
	preview, err := d.GetPublicPreview(nil, 1)

	require.NoError(t, err)
	require.NotNil(t, preview)
	assert.NotNil(t, preview.Groups)
	assert.Empty(t, preview.Groups)
	assert.Empty(t, gotGroupIDs, "el roster no recibe grupos cuando el equipo no los expone")
	require.Len(t, preview.Members, 1)
	assert.Empty(t, preview.Members[0].GroupIDs)

	raw, err := json.Marshal(preview)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"groups":[]`)
}

func TestTeamDelegate_GetPublicPreview_EmptySlicesSerializeAsArrays(t *testing.T) {
	teamSvc := &mockTeamServiceForDelegate{
		getByIDFn: func(ctx *gin.Context, id int64) (*team.TeamResponse, error) {
			return &team.TeamResponse{ID: id, Visible: true, ShowGroupsToRunners: true}, nil
		},
	}
	groupSvc := &mockGroupServiceForDelegate{
		getAllFn: func(ctx *gin.Context, teamID *int64, userID *int64) ([]group.GroupResponse, error) {
			return nil, nil
		},
	}
	teamUserSvc := &mockTeamUserServiceForDelegate{
		getPublicRosterFn: func(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error) {
			return nil, nil
		},
	}

	d := NewTeamDelegate(teamSvc, groupSvc, teamUserSvc)
	preview, err := d.GetPublicPreview(nil, 1)

	require.NoError(t, err)
	assert.NotNil(t, preview.Groups)
	assert.Empty(t, preview.Groups)
	assert.NotNil(t, preview.Members)
	assert.Empty(t, preview.Members)

	raw, err := json.Marshal(preview)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"groups":[]`)
	assert.Contains(t, string(raw), `"members":[]`)
}
