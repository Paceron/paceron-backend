package delegates

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/domains/group"
	"simple-arq-golang/cmd/api/domains/team"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/services"
	"simple-arq-golang/cmd/api/utils"
)

// TeamDelegate coordina operaciones que involucran teams, groups y su roster.
type TeamDelegate interface {
	CreateTeam(ctx *gin.Context, ownerID int64, req *team.CreateTeamRequest) (*team.TeamResponse, error)
	// GetPublicPreview arma la vista previa pública de un equipo: equipo, grupos
	// y roster público, en una sola respuesta. No valida membresía: cualquier
	// usuario autenticado puede llamarlo (es el contrato del endpoint).
	GetPublicPreview(ctx *gin.Context, teamID int64) (*team.TeamPreviewResponse, error)
}

type teamDelegate struct {
	teamSvc     services.TeamServiceInterface
	groupSvc    services.GroupServiceInterface
	teamUserSvc services.TeamUserServiceInterface
}

// NewTeamDelegate crea una nueva instancia de TeamDelegate.
func NewTeamDelegate(
	teamSvc services.TeamServiceInterface,
	groupSvc services.GroupServiceInterface,
	teamUserSvc services.TeamUserServiceInterface,
) TeamDelegate {
	return &teamDelegate{
		teamSvc:     teamSvc,
		groupSvc:    groupSvc,
		teamUserSvc: teamUserSvc,
	}
}

// CreateTeam crea un equipo y su grupo principal. La membresía de equipo siempre pasa
// por un grupo (el principal u otro más específico), así que el grupo principal se crea
// por default — create_default_group solo sirve para saltearlo, pasando explícitamente
// false.
func (d *teamDelegate) CreateTeam(ctx *gin.Context, ownerID int64, req *team.CreateTeamRequest) (*team.TeamResponse, error) {
	teamResp, err := d.teamSvc.Create(ctx, ownerID, req)
	if err != nil {
		return nil, err
	}

	if req.CreateDefaultGroup == nil || *req.CreateDefaultGroup {
		groupReq := &group.CreateGroupRequest{
			Name:   utils.RandomJungleAnimal() + " - group",
			TeamID: teamResp.ID,
			IsMain: true,
		}
		if _, err := d.groupSvc.Create(ctx, ownerID, groupReq); err != nil {
			customlogger.Error(ctx, "error creating default group for team", err,
				customlogger.Tag("team_id", fmt.Sprintf("%d", teamResp.ID)),
				customlogger.TagMethod("CreateTeam"))
		}
	}

	return teamResp, nil
}

// GetPublicPreview compone la vista previa de un equipo para cualquier usuario
// autenticado. Solo equipos visibles: un equipo no visible responde como
// inexistente, antes de leer grupos o roster. Los grupos se resuelven una sola
// vez y sus IDs se pasan al roster para que la resolución de group_ids no
// repita la lectura de grupos. Si el equipo no expone sus grupos a corredores
// (show_groups_to_runners = false), se devuelven listas vacías y ningún
// group_id.
func (d *teamDelegate) GetPublicPreview(ctx *gin.Context, teamID int64) (*team.TeamPreviewResponse, error) {
	teamResp, err := d.teamSvc.GetByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	if !teamResp.Visible {
		return nil, fmt.Errorf("equipo no encontrado")
	}

	groups := []group.GroupResponse{}
	groupIDs := []int64{}
	if teamResp.ShowGroupsToRunners {
		groups, err = d.groupSvc.GetAll(ctx, &teamID, nil)
		if err != nil {
			return nil, err
		}
		if groups == nil {
			groups = []group.GroupResponse{}
		}
		groupIDs = make([]int64, 0, len(groups))
		for _, g := range groups {
			groupIDs = append(groupIDs, g.ID)
		}
	}

	members, err := d.teamUserSvc.GetPublicRoster(ctx, teamID, groupIDs)
	if err != nil {
		return nil, err
	}
	if members == nil {
		members = []team.TeamPreviewMember{}
	}

	return &team.TeamPreviewResponse{
		Team:    *teamResp,
		Groups:  groups,
		Members: members,
	}, nil
}
