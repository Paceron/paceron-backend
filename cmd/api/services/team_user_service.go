package services

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/team"
	"simple-arq-golang/cmd/api/domains/teamuser"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/infrastructure/mailer"
	"simple-arq-golang/cmd/api/restclients/expopushclient"
)

// ErrTeamLeaveWithDebt indica que el corredor quiso dejar el equipo con cuotas
// sin pagar que ya vencieron o vencen hoy. El controller la mapea a 409.
var ErrTeamLeaveWithDebt = errors.New("no podés dejar el equipo con cuotas pendientes")

// TeamUserServiceInterface define las operaciones de negocio para la asociación usuario-equipo.
type TeamUserServiceInterface interface {
	AddUser(ctx *gin.Context, teamID int64, callerID int64, req *teamuser.AddTeamUserRequest) (*teamuser.TeamUserResponse, error)
	RemoveUser(ctx *gin.Context, teamID, callerID, targetUserID int64) error
	GetUsersByTeam(ctx *gin.Context, teamID int64, callerID int64) ([]teamuser.TeamUserResponse, error)
	// GetPublicRoster arma el roster público (sin email/rol/estado) de un equipo
	// para la vista previa. groupIDs son los grupos activos del equipo ya
	// resueltos por el caller, para no releerlos acá.
	GetPublicRoster(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error)
}

type teamUserService struct {
	teamUserDao  daos.TeamUserDaoInterface
	teamDao      daos.TeamDaoInterface
	userDao      daos.UserDaoInterface
	groupDao     daos.GroupDaoInterface
	groupUserDao daos.GroupUserDaoInterface
	mailer       mailer.MailerInterface
	pushTokenDao daos.PushTokenDaoInterface
	pushClient   expopushclient.ExpoPushClientInterface
	installDao   daos.InstallmentDaoInterface
	db           *gorm.DB // para la transacción del gate de membresía (D2)
}

// NewTeamUserService crea una nueva instancia de TeamUserService.
func NewTeamUserService(
	teamUserDao daos.TeamUserDaoInterface,
	teamDao daos.TeamDaoInterface,
	userDao daos.UserDaoInterface,
	groupDao daos.GroupDaoInterface,
	groupUserDao daos.GroupUserDaoInterface,
	mailerClient mailer.MailerInterface,
	pushTokenDao daos.PushTokenDaoInterface,
	pushClient expopushclient.ExpoPushClientInterface,
	installDao daos.InstallmentDaoInterface,
	db *gorm.DB,
) TeamUserServiceInterface {
	return &teamUserService{
		teamUserDao:  teamUserDao,
		teamDao:      teamDao,
		userDao:      userDao,
		groupDao:     groupDao,
		groupUserDao: groupUserDao,
		mailer:       mailerClient,
		pushTokenDao: pushTokenDao,
		pushClient:   pushClient,
		installDao:   installDao,
		db:           db,
	}
}

// AddUser agrega un usuario a un equipo con el rol especificado. Solo el entrenador del
// equipo puede hacerlo. Valida que el equipo exista, que el usuario exista, que no esté
// ya asociado y que no se exceda la cantidad máxima de miembros.
func (s *teamUserService) AddUser(ctx *gin.Context, teamID int64, callerID int64, req *teamuser.AddTeamUserRequest) (*teamuser.TeamUserResponse, error) {
	teamDB, err := s.teamDao.FindByID(ctx, teamID)
	if err != nil {
		customlogger.Error(ctx, "error finding team for user addition", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("AddUser"))
		return nil, fmt.Errorf("error al agregar usuario al equipo")
	}
	if teamDB == nil {
		return nil, fmt.Errorf("equipo no encontrado")
	}

	caller, err := s.teamUserDao.FindByTeamAndUser(ctx, teamID, callerID)
	if err != nil {
		customlogger.Error(ctx, "error checking caller role for team user addition", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("AddUser"))
		return nil, fmt.Errorf("error al agregar usuario al equipo")
	}
	if caller == nil || caller.RoleInTeam != "entrenador" {
		return nil, fmt.Errorf("solo el entrenador puede agregar usuarios al equipo")
	}

	user, err := s.userDao.FindByID(ctx, req.UserID)
	if err != nil {
		customlogger.Error(ctx, "error finding user for team addition", err,
			customlogger.Tag("user_id", fmt.Sprintf("%d", req.UserID)),
			customlogger.TagMethod("AddUser"))
		return nil, fmt.Errorf("error al agregar usuario al equipo")
	}
	if user == nil {
		return nil, fmt.Errorf("usuario no encontrado")
	}

	if !constants.IsValidAddableTeamUserRole(req.RoleInTeam) {
		return nil, fmt.Errorf("rol inválido, solo se permite 'corredor'")
	}

	existing, err := s.teamUserDao.FindByTeamAndUser(ctx, teamID, req.UserID)
	if err != nil {
		customlogger.Error(ctx, "error checking existing team user", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.Tag("user_id", fmt.Sprintf("%d", req.UserID)),
			customlogger.TagMethod("AddUser"))
		return nil, fmt.Errorf("error al agregar usuario al equipo")
	}
	if existing != nil {
		return nil, fmt.Errorf("el usuario ya pertenece a este equipo")
	}

	count, err := s.teamUserDao.CountActiveByTeam(ctx, teamID)
	if err != nil {
		customlogger.Error(ctx, "error counting team members", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("AddUser"))
		return nil, fmt.Errorf("error al agregar usuario al equipo")
	}
	if count >= teamDB.MaxMembers {
		return nil, fmt.Errorf("el equipo ha alcanzado el máximo de %d miembros", teamDB.MaxMembers)
	}

	teamUser := &dbs.TeamUser{
		TeamID:         teamID,
		UserID:         req.UserID,
		RoleInTeam:     req.RoleInTeam,
		Status:         "active",
		AssignmentDate: time.Now(),
	}

	// Gate D2: unirse a un equipo con mensualidad exige el primer pago. Si el
	// equipo es gratis (membership_fee = 0), el team_user se crea directamente
	// active. En equipos pago se crea first_payment_pending + cuota #1 (en
	// transacción) y el acceso pleno llega recién al pagarla.
	if err := ApplyTeamMembershipGate(ctx, s.db, s.teamUserDao, s.installDao, teamUser, teamDB.MembershipFee); err != nil {
		customlogger.Error(ctx, "error adding user to team", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.Tag("user_id", fmt.Sprintf("%d", req.UserID)),
			customlogger.TagMethod("AddUser"))
		return nil, fmt.Errorf("error al agregar usuario al equipo")
	}

	customlogger.Info(ctx, "user added to team successfully",
		customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
		customlogger.Tag("user_id", fmt.Sprintf("%d", req.UserID)),
		customlogger.Tag("role", req.RoleInTeam),
		customlogger.TagMethod("AddUser"))

	// La membresía de equipo siempre implica pertenecer a un grupo. El alta directa
	// (sin pasar por invitación) no permite elegir un grupo específico, así que va al
	// principal del equipo. No bloqueante: mismo criterio que assignInviteeToGroup en
	// invitation_service.go (si falla o el equipo no tiene grupo principal, el alta al
	// equipo igual se completa).
	s.assignToMainGroup(ctx, teamID, req.UserID)

	return &teamuser.TeamUserResponse{
		ID:             teamUser.ID,
		TeamID:         teamUser.TeamID,
		UserID:         teamUser.UserID,
		RoleInTeam:     teamUser.RoleInTeam,
		Status:         teamUser.Status,
		AssignmentDate: teamUser.AssignmentDate,
	}, nil
}

// assignToMainGroup da de alta al usuario en el grupo principal del equipo. No bloquea
// AddUser si falla o si el equipo no tiene grupo principal (equipos creados con
// create_default_group: false, o de antes de que el grupo default fuera automático).
func (s *teamUserService) assignToMainGroup(ctx *gin.Context, teamID, userID int64) {
	groups, err := s.groupDao.GetByTeamID(ctx, teamID)
	if err != nil {
		customlogger.Error(ctx, "error finding team groups for main group assignment", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("AddUser"))
		return
	}

	var mainGroupID *int64
	for _, g := range groups {
		if g.IsMain {
			id := g.ID
			mainGroupID = &id
			break
		}
	}
	if mainGroupID == nil {
		customlogger.Warn(ctx, "no main group found for team on user addition",
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("AddUser"))
		return
	}

	existingGroupMember, err := s.groupUserDao.FindByGroupAndUser(ctx, *mainGroupID, userID)
	if err != nil {
		customlogger.Error(ctx, "error checking main group membership on user addition", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("AddUser"))
		return
	}
	if existingGroupMember != nil {
		return
	}

	groupUser := &dbs.GroupUser{
		GroupID:   *mainGroupID,
		UserID:    userID,
		DateStart: time.Now(),
	}
	if err := s.groupUserDao.Create(ctx, groupUser); err != nil {
		customlogger.Error(ctx, "error creating group_user on user addition", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.Tag("group_id", fmt.Sprintf("%d", *mainGroupID)),
			customlogger.TagMethod("AddUser"))
	}
}

// RemoveUser quita un usuario de un equipo (soft-delete de la asociación). El propio
// usuario puede quitarse a sí mismo, o el entrenador del equipo puede quitar a otro.
func (s *teamUserService) RemoveUser(ctx *gin.Context, teamID, callerID, targetUserID int64) error {
	teamDB, err := s.teamDao.FindByID(ctx, teamID)
	if err != nil {
		customlogger.Error(ctx, "error finding team for user removal", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("RemoveUser"))
		return fmt.Errorf("error al quitar usuario del equipo")
	}
	if teamDB == nil {
		return fmt.Errorf("equipo no encontrado")
	}

	if callerID != targetUserID {
		caller, err := s.teamUserDao.FindByTeamAndUser(ctx, teamID, callerID)
		if err != nil {
			customlogger.Error(ctx, "error checking caller role for team user removal", err,
				customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
				customlogger.TagMethod("RemoveUser"))
			return fmt.Errorf("error al quitar usuario del equipo")
		}
		if caller == nil || caller.RoleInTeam != "entrenador" {
			return fmt.Errorf("solo el entrenador puede quitar a otro usuario del equipo")
		}
	}

	existing, err := s.teamUserDao.FindByTeamAndUser(ctx, teamID, targetUserID)
	if err != nil {
		customlogger.Error(ctx, "error finding team user for removal", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.Tag("user_id", fmt.Sprintf("%d", targetUserID)),
			customlogger.TagMethod("RemoveUser"))
		return fmt.Errorf("error al quitar usuario del equipo")
	}
	if existing == nil {
		return fmt.Errorf("el usuario no pertenece a este equipo")
	}

	if existing.RoleInTeam == "entrenador" {
		return fmt.Errorf("no se puede quitar al entrenador del equipo")
	}

	// Gate D4 (change cobros-pendientes-y-vencimientos, D7): el corredor no
	// puede irse con cuotas que ya vencen hoy o antes, incluida la #1. La deuda
	// se calcula desde la membresía (membershipDebt), así que vale aunque la
	// cuota no exista como fila o el equipo haya pasado a ser gratis. El
	// entrenador sí puede sacarlo: eso perdona la deuda y corta las cuotas.
	if callerID == targetUserID {
		if err := s.checkLeaveDebt(ctx, teamID, targetUserID, existing); err != nil {
			return err
		}
	}

	if err := s.removeMemberships(ctx, teamID, targetUserID, existing.ID); err != nil {
		customlogger.Error(ctx, "error removing user from team", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.Tag("user_id", fmt.Sprintf("%d", targetUserID)),
			customlogger.TagMethod("RemoveUser"))
		return fmt.Errorf("error al quitar usuario del equipo")
	}

	customlogger.Info(ctx, "user removed from team successfully",
		customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
		customlogger.Tag("user_id", fmt.Sprintf("%d", targetUserID)),
		customlogger.TagMethod("RemoveUser"))

	if callerID != targetUserID {
		s.notifyTeamRemoval(ctx, teamDB, targetUserID)
	} else {
		s.notifyTeamMemberLeft(ctx, teamDB, targetUserID)
	}

	return nil
}

// removeMemberships da de baja la membresía del equipo y cierra sus membresías
// de grupo con date_end (no deleted_at) para que desaparezca del calendario sin
// perder el histórico de asistencias y entrenamientos.
func (s *teamUserService) removeMemberships(ctx *gin.Context, teamID, userID, teamUserID int64) error {
	remove := func(groupUserDao daos.GroupUserDaoInterface, teamUserDao daos.TeamUserDaoInterface) error {
		if err := groupUserDao.EndActiveByTeamAndUser(ctx, teamID, userID); err != nil {
			return err
		}
		return teamUserDao.SoftDelete(ctx, teamUserID)
	}
	if s.db != nil {
		return s.db.Transaction(func(tx *gorm.DB) error {
			return remove(daos.NewGroupUserDao(tx), daos.NewTeamUserDao(tx))
		})
	}
	return remove(s.groupUserDao, s.teamUserDao)
}

// checkLeaveDebt devuelve ErrTeamLeaveWithDebt si la membresía tiene cuotas
// vencidas o que vencen hoy. Además de la deuda calculada, mira las cuotas
// pending que ya existen como fila, por si el contador de pagadas quedó
// desfasado o la cuota tiene una blocked_date propia.
func (s *teamUserService) checkLeaveDebt(ctx *gin.Context, teamID, userID int64, membership *dbs.TeamUser) error {
	owed := len(membershipDebt(membership, time.Now()))
	if owed == 0 && s.installDao != nil {
		pending, err := s.installDao.FindPendingByUserTeam(ctx, teamID, userID)
		if err != nil {
			customlogger.Error(ctx, "error checking membership debt for removal", err,
				customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
				customlogger.Tag("user_id", fmt.Sprintf("%d", userID)),
				customlogger.TagMethod("RemoveUser"))
			return fmt.Errorf("error al quitar usuario del equipo")
		}
		if HasPendingDebt(pending) {
			owed = 1
		}
	}
	if owed == 0 {
		return nil
	}
	customlogger.Warn(ctx, "blocking team leave: membership has pending installments",
		customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
		customlogger.Tag("user_id", fmt.Sprintf("%d", userID)),
		customlogger.Tag("owed_installments", fmt.Sprintf("%d", owed)),
		customlogger.TagMethod("RemoveUser"))
	if owed == 1 {
		return fmt.Errorf("%w: tenés 1 cuota sin pagar", ErrTeamLeaveWithDebt)
	}
	return fmt.Errorf("%w: tenés %d cuotas sin pagar", ErrTeamLeaveWithDebt, owed)
}

// notifyTeamRemoval avisa al corredor expulsado, por mail y push. Best-effort:
// un fallo se loguea y nunca vuelve a bloquear RemoveUser, que ya completó la
// operación principal (soft-delete de la asociación).
func (s *teamUserService) notifyTeamRemoval(ctx *gin.Context, teamDB *dbs.Team, removedUserID int64) {
	removedUser, err := s.userDao.FindByID(ctx, removedUserID)
	if err != nil || removedUser == nil {
		customlogger.Warn(ctx, "no se pudo notificar expulsión de equipo: usuario no encontrado",
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamDB.ID)),
			customlogger.Tag("user_id", fmt.Sprintf("%d", removedUserID)))
		return
	}

	if s.mailer != nil {
		if err := s.mailer.SendEmail(ctx, removedUser.Email, mailer.EmailTypeTeamRemoved, mailer.EmailData{
			Name:     removedUser.Name,
			TeamName: teamDB.Name,
		}); err != nil {
			customlogger.Error(ctx, "error sending team removal email", err,
				customlogger.Tag("team_id", fmt.Sprintf("%d", teamDB.ID)),
				customlogger.Tag("user_id", fmt.Sprintf("%d", removedUserID)))
		}
	}

	if s.pushClient != nil {
		title := "Te sacaron del equipo"
		body := fmt.Sprintf("Ya no formás parte de %s", teamDB.Name)
		sendPushToUser(ctx, s.pushTokenDao, s.pushClient, removedUserID, title, body, "team_removed", "/teams")
	}
}

// notifyTeamMemberLeft avisa al entrenador (owner) que un corredor dejó el equipo
// por su cuenta, por mail y push. Mismo criterio best-effort que notifyTeamRemoval.
func (s *teamUserService) notifyTeamMemberLeft(ctx *gin.Context, teamDB *dbs.Team, leftUserID int64) {
	owner, err := s.userDao.FindByID(ctx, teamDB.OwnerID)
	if err != nil || owner == nil {
		customlogger.Warn(ctx, "no se pudo notificar salida de equipo: entrenador no encontrado",
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamDB.ID)))
		return
	}
	leftUser, err := s.userDao.FindByID(ctx, leftUserID)
	if err != nil || leftUser == nil {
		customlogger.Warn(ctx, "no se pudo notificar salida de equipo: usuario no encontrado",
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamDB.ID)),
			customlogger.Tag("user_id", fmt.Sprintf("%d", leftUserID)))
		return
	}

	if s.mailer != nil {
		if err := s.mailer.SendEmail(ctx, owner.Email, mailer.EmailTypeTeamMemberLeft, mailer.EmailData{
			Name:            owner.Name,
			TeamName:        teamDB.Name,
			RelatedUserName: leftUser.Name,
		}); err != nil {
			customlogger.Error(ctx, "error sending team member left email", err,
				customlogger.Tag("team_id", fmt.Sprintf("%d", teamDB.ID)))
		}
	}

	if s.pushClient != nil {
		title := "Un corredor dejó tu equipo"
		body := fmt.Sprintf("%s dejó %s", leftUser.Name, teamDB.Name)
		sendPushToUser(ctx, s.pushTokenDao, s.pushClient, owner.ID, title, body, "team_member_left", fmt.Sprintf("/teams/%d", teamDB.ID))
	}
}

// GetUsersByTeam retorna todos los miembros activos de un equipo. Solo otro miembro
// del equipo puede consultarlo (evita que cualquier logueado enumere el roster).
func (s *teamUserService) GetUsersByTeam(ctx *gin.Context, teamID int64, callerID int64) ([]teamuser.TeamUserResponse, error) {
	teamDB, err := s.teamDao.FindByID(ctx, teamID)
	if err != nil {
		customlogger.Error(ctx, "error finding team for listing users", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("GetUsersByTeam"))
		return nil, fmt.Errorf("error al obtener usuarios del equipo")
	}
	if teamDB == nil {
		return nil, fmt.Errorf("equipo no encontrado")
	}

	teamUsers, err := s.teamUserDao.FindByTeamID(ctx, teamID)
	if err != nil {
		customlogger.Error(ctx, "error listing team users", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("GetUsersByTeam"))
		return nil, fmt.Errorf("error al obtener usuarios del equipo")
	}

	callerIsMember := false
	for _, tu := range teamUsers {
		if tu.UserID == callerID {
			callerIsMember = true
			break
		}
	}
	if !callerIsMember {
		return nil, fmt.Errorf("el usuario no pertenece a este equipo")
	}

	responses := make([]teamuser.TeamUserResponse, len(teamUsers))
	for i, tu := range teamUsers {
		responses[i] = teamuser.TeamUserResponse{
			ID:             tu.ID,
			TeamID:         tu.TeamID,
			UserID:         tu.UserID,
			RoleInTeam:     tu.RoleInTeam,
			Status:         tu.Status,
			AssignmentDate: tu.AssignmentDate,
		}
	}

	return responses, nil
}

// GetPublicRoster arma el roster público de un equipo para la vista previa:
// nombre, apellido, foto y grupos de cada miembro activo. No expone email, rol
// ni estado.
//
// Son 3 lecturas batch (miembros activos, membresías de grupo y usuarios), sin
// importar cuántos miembros tenga el equipo. Como el endpoint lo puede llamar
// cualquier autenticado, el costo por request no puede escalar con el tamaño
// del equipo.
func (s *teamUserService) GetPublicRoster(ctx *gin.Context, teamID int64, groupIDs []int64) ([]team.TeamPreviewMember, error) {
	teamUsers, err := s.teamUserDao.FindActiveByTeamID(ctx, teamID)
	if err != nil {
		customlogger.Error(ctx, "error listing active team users for public preview", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("GetPublicRoster"))
		return nil, fmt.Errorf("error al obtener el roster del equipo")
	}

	groupUsers, err := s.groupUserDao.FindByGroupIDs(ctx, groupIDs)
	if err != nil {
		customlogger.Error(ctx, "error listing group users for public preview", err,
			customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
			customlogger.TagMethod("GetPublicRoster"))
		return nil, fmt.Errorf("error al obtener el roster del equipo")
	}

	groupIDsByUser := make(map[int64]map[int64]struct{}, len(groupUsers))
	for _, gu := range groupUsers {
		if groupIDsByUser[gu.UserID] == nil {
			groupIDsByUser[gu.UserID] = make(map[int64]struct{})
		}
		groupIDsByUser[gu.UserID][gu.GroupID] = struct{}{}
	}

	userIDs := make([]int64, 0, len(teamUsers))
	seenUsers := make(map[int64]struct{}, len(teamUsers))
	for _, tu := range teamUsers {
		if _, seen := seenUsers[tu.UserID]; seen {
			continue
		}
		seenUsers[tu.UserID] = struct{}{}
		userIDs = append(userIDs, tu.UserID)
	}

	usersByID := make(map[int64]dbs.UserCard, len(userIDs))
	if len(userIDs) > 0 {
		users, err := s.userDao.FindCardsByIDs(ctx, userIDs)
		if err != nil {
			customlogger.Error(ctx, "error resolving user profiles for public preview", err,
				customlogger.Tag("team_id", fmt.Sprintf("%d", teamID)),
				customlogger.TagMethod("GetPublicRoster"))
			return nil, fmt.Errorf("error al obtener el roster del equipo")
		}
		for _, u := range users {
			usersByID[u.ID] = u
		}
	}

	members := make([]team.TeamPreviewMember, 0, len(teamUsers))
	for _, tu := range teamUsers {
		member := team.TeamPreviewMember{
			UserID:   tu.UserID,
			GroupIDs: sortedGroupIDs(groupIDsByUser[tu.UserID]),
			JoinedAt: tu.AssignmentDate,
		}
		if u, ok := usersByID[tu.UserID]; ok {
			member.Name = u.Name
			member.Surname = u.Surname
			member.PhotoURL = buildMediaURL(u.PhotoKey, u.PhotoUpdatedAt)
		}
		members = append(members, member)
	}

	return members, nil
}

// sortedGroupIDs devuelve los IDs de grupo de un miembro en orden ascendente y
// nunca nil: el contrato del preview promete un array, no null.
func sortedGroupIDs(set map[int64]struct{}) []int64 {
	ids := make([]int64, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
