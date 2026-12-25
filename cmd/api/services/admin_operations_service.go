package services

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/adminoperations"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/utils/gametime"
)

// onlineWindow define "conectado ahora" (D4, Supervisión operativa):
// last_seen_at dentro de los últimos 5 minutos. Mismo valor para el listado
// y el resumen -- un solo lugar donde cambiarlo si la ventana se ajusta.
const onlineWindow = 5 * time.Minute
const adminOperationsPageSize = 20

// channelActivityCounter es el subset de realtime.Hub que necesita este
// service (satisfecho por *realtime.Hub sin que services importe nada más
// de ese paquete) -- permite testear GetOperationalSummary sin un Hub real.
type channelActivityCounter interface {
	CountChannelsWithPrefix(prefix string) int
}

// AdminOperationsServiceInterface cubre la sección 6 de tasks.md
// (modulo-administrador-sistema): usuarios conectados ahora y el resumen
// operativo del panel principal.
type AdminOperationsServiceInterface interface {
	ListOnlineUsers(ctx *gin.Context, actorID int64, page int) (*adminoperations.OnlineUsersResponse, error)
	GetOperationalSummary(ctx *gin.Context, actorID int64) (*adminoperations.OperationalSummaryResponse, error)
}

type adminOperationsService struct {
	roleDao              daos.RoleDaoInterface
	userRoleDao          daos.UserRoleDaoInterface
	opsDao               daos.AdminOperationsDaoInterface
	hub                  channelActivityCounter
	sessionChannelPrefix string
}

func NewAdminOperationsService(
	roleDao daos.RoleDaoInterface,
	userRoleDao daos.UserRoleDaoInterface,
	opsDao daos.AdminOperationsDaoInterface,
	hub channelActivityCounter,
	sessionChannelPrefix string,
) AdminOperationsServiceInterface {
	return &adminOperationsService{
		roleDao:              roleDao,
		userRoleDao:          userRoleDao,
		opsDao:               opsDao,
		hub:                  hub,
		sessionChannelPrefix: sessionChannelPrefix,
	}
}

func (s *adminOperationsService) checkAdmin(ctx *gin.Context, actorID int64, method string) error {
	isAdmin, err := IsPlatformAdmin(ctx, s.roleDao, s.userRoleDao, actorID)
	if err != nil {
		customlogger.Error(ctx, "error checking admin role for operations", err, customlogger.TagMethod(method))
		return fmt.Errorf("error al verificar permisos de administrador")
	}
	if !isAdmin {
		return fmt.Errorf("no sos administrador de la plataforma")
	}
	return nil
}

func (s *adminOperationsService) ListOnlineUsers(ctx *gin.Context, actorID int64, page int) (*adminoperations.OnlineUsersResponse, error) {
	if err := s.checkAdmin(ctx, actorID, "ListOnlineUsers"); err != nil {
		return nil, err
	}
	if page < 1 {
		return nil, fmt.Errorf("page debe ser mayor o igual a 1")
	}

	since := time.Now().Add(-onlineWindow)
	offset := (page - 1) * adminOperationsPageSize
	rows, total, err := s.opsDao.ListOnlineSince(ctx, since, adminOperationsPageSize, offset)
	if err != nil {
		customlogger.Error(ctx, "error listing online users", err, customlogger.TagMethod("ListOnlineUsers"))
		return nil, fmt.Errorf("error al listar usuarios conectados")
	}

	users := make([]adminoperations.OnlineUserRow, 0, len(rows))
	for _, row := range rows {
		users = append(users, adminoperations.OnlineUserRow{
			UserID: row.ID, Name: row.Name, Surname: row.Surname, Email: row.Email, LastSeenAt: row.LastSeenAt,
		})
	}

	return &adminoperations.OnlineUsersResponse{
		Users: users, Total: total, Page: page, PageSize: adminOperationsPageSize,
		WindowMinutes: int(onlineWindow.Minutes()),
	}, nil
}

func (s *adminOperationsService) GetOperationalSummary(ctx *gin.Context, actorID int64) (*adminoperations.OperationalSummaryResponse, error) {
	if err := s.checkAdmin(ctx, actorID, "GetOperationalSummary"); err != nil {
		return nil, err
	}

	since := time.Now().Add(-onlineWindow)
	usersOnline, err := s.opsDao.CountOnlineSince(ctx, since)
	if err != nil {
		customlogger.Error(ctx, "error counting online users for summary", err, customlogger.TagMethod("GetOperationalSummary"))
		return nil, fmt.Errorf("error al obtener el resumen operativo")
	}

	// "Hoy"/"esta semana" en hora argentina, no UTC del servidor -- mismo
	// paquete que ya reusa calendar_service.go para sus propios cortes de
	// día (gametime.Location es America/Argentina/Cordoba, mismo offset que
	// Buenos Aires, sin DST). Lunes como inicio de semana (ISO 8601), mismo
	// cálculo que leaderboard_service.go/dashboard/aggregate.go.
	today := gametime.Today()
	weekOffset := (int(today.Weekday()) + 6) % 7
	weekStart := today.AddDate(0, 0, -weekOffset)

	signupsToday, err := s.opsDao.CountSignupsSince(ctx, today)
	if err != nil {
		customlogger.Error(ctx, "error counting signups today", err, customlogger.TagMethod("GetOperationalSummary"))
		return nil, fmt.Errorf("error al obtener el resumen operativo")
	}

	signupsThisWeek, err := s.opsDao.CountSignupsSince(ctx, weekStart)
	if err != nil {
		customlogger.Error(ctx, "error counting signups this week", err, customlogger.TagMethod("GetOperationalSummary"))
		return nil, fmt.Errorf("error al obtener el resumen operativo")
	}

	liveSessions := 0
	if s.hub != nil {
		liveSessions = s.hub.CountChannelsWithPrefix(s.sessionChannelPrefix)
	}

	return &adminoperations.OperationalSummaryResponse{
		UsersOnline:     usersOnline,
		SignupsToday:    signupsToday,
		SignupsThisWeek: signupsThisWeek,
		LiveSessions:    liveSessions,
		WindowMinutes:   int(onlineWindow.Minutes()),
	}, nil
}
