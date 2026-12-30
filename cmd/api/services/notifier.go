package services

import (
	"context"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/constants"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/restclients/expopushclient"
)

// Notice es un aviso para uno o varios usuarios: queda en el centro de
// notificaciones y además sale por push.
type Notice struct {
	Type, Title, Body, Route string
	// SourceKey y MergeWithin juntan avisos repetidos de una misma cosa: si el
	// anterior sigue sin leer y es reciente, se actualiza en vez de sumar otro, y
	// no se manda un push nuevo.
	SourceKey   string
	MergeWithin time.Duration
}

// noticeRoles es a qué rol le habla cada tipo. Lo que no está vale para ambos.
var noticeRoles = map[string]constants.TeamUserRole{
	"invitation_received":   constants.TeamUserRoleCorredor,
	"invitation_response":   constants.TeamUserRoleEntrenador,
	"team_member_left":      constants.TeamUserRoleEntrenador,
	"team_removed":          constants.TeamUserRoleCorredor,
	"achievement_unlocked":  constants.TeamUserRoleCorredor,
	"competition_finished":  constants.TeamUserRoleCorredor,
	"competition_approved":  constants.TeamUserRoleCorredor,
	"competition_rejected":  constants.TeamUserRoleCorredor,
	"competition_proposed":  constants.TeamUserRoleEntrenador,
	"join_request_received": constants.TeamUserRoleEntrenador,
	"join_request_accepted": constants.TeamUserRoleCorredor,
	"join_request_rejected": constants.TeamUserRoleCorredor,
	"calendar_changed":      constants.TeamUserRoleCorredor,
	"session_cancelled":     constants.TeamUserRoleCorredor,
	"payment_received":      constants.TeamUserRoleEntrenador,
}

// appNotifier es el notificador de la app. Es de paquete porque los services no se
// importan entre sí (.agentics/CONVENTIONS.md) y varios avisan. Se configura una
// vez al arrancar; sin configurar (tests) no guarda ni manda nada.
var appNotifier *Notifier

// UseNotifier fija el notificador de la app.
func UseNotifier(n *Notifier) { appNotifier = n }

func (n *Notifier) inboxOrNil() daos.NotificationDaoInterface {
	if n == nil {
		return nil
	}
	return n.inbox
}

func noticeRow(userID int64, n Notice, at time.Time) dbs.Notification {
	return dbs.Notification{
		UserID: userID, Role: string(noticeRoles[n.Type]), Type: n.Type, Title: n.Title, Body: n.Body,
		Route: n.Route, SourceKey: n.SourceKey, CreatedAt: at,
	}
}

// saveNotice guarda el aviso y devuelve a quiénes les llega como nuevo. Es
// best-effort, igual que el push: un fallo se loguea y no frena lo que lo causó.
func saveNotice(logCtx *gin.Context, inbox daos.NotificationDaoInterface, userIDs []int64, n Notice, at time.Time) []int64 {
	if inbox == nil {
		return userIDs
	}
	fresh := userIDs
	if n.MergeWithin > 0 && n.SourceKey != "" {
		refreshed, err := inbox.RefreshUnread(userIDs, noticeRow(0, n, at), at.Add(-n.MergeWithin))
		if err != nil {
			customlogger.Error(logCtx, "error merging notifications", err, customlogger.Tag("notif_type", n.Type))
		}
		fresh = withoutIDs(userIDs, refreshed)
	}
	rows := make([]dbs.Notification, 0, len(fresh))
	for _, id := range fresh {
		rows = append(rows, noticeRow(id, n, at))
	}
	if err := inbox.InsertMany(rows); err != nil {
		customlogger.Error(logCtx, "error saving notifications", err, customlogger.Tag("notif_type", n.Type))
	}
	return fresh
}

func withoutIDs(ids, excluded []int64) []int64 {
	skip := make(map[int64]struct{}, len(excluded))
	for _, id := range excluded {
		skip[id] = struct{}{}
	}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := skip[id]; !ok {
			skip[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

// Notifier avisa a varios usuarios a la vez, fuera del camino de la respuesta.
type Notifier struct {
	inbox        daos.NotificationDaoInterface
	pushTokenDao daos.PushTokenDaoInterface
	pushClient   expopushclient.ExpoPushClientInterface
	// dispatch corre el trabajo; los tests lo hacen en el momento.
	dispatch func(func())
	now      func() time.Time
}

func NewNotifier(inbox daos.NotificationDaoInterface, pushTokenDao daos.PushTokenDaoInterface, pushClient expopushclient.ExpoPushClientInterface) *Notifier {
	return &Notifier{inbox: inbox, pushTokenDao: pushTokenDao, pushClient: pushClient, dispatch: func(fn func()) { go fn() }, now: time.Now}
}

// Run ejecuta algo que termina en un aviso (por ejemplo, buscar a quién avisar)
// sin demorar la respuesta ni poder tirarla abajo.
func (n *Notifier) Run(label string, fn func()) {
	if n == nil {
		return
	}
	n.dispatch(func() {
		defer func() {
			if r := recover(); r != nil {
				customlogger.Error(nil, "panic sending notification", fmt.Errorf("%v", r), customlogger.TagMethod(label))
			}
		}()
		fn()
	})
}

// Send guarda el aviso y manda el push a quienes les llega como nuevo.
func (n *Notifier) Send(userIDs []int64, notice Notice) {
	fresh := saveNotice(nil, n.inbox, withoutIDs(userIDs, nil), notice, n.now().UTC())
	if len(fresh) == 0 || n.pushClient == nil || n.pushTokenDao == nil {
		return
	}
	tokens, err := n.pushTokenDao.FindByUserIDs(nil, fresh)
	if err != nil {
		customlogger.Error(nil, "error finding push tokens for notification", err, customlogger.Tag("notif_type", notice.Type))
		return
	}
	list := make([]string, len(tokens))
	for i, token := range tokens {
		list[i] = token.Token
	}
	data := map[string]string{"type": notice.Type}
	if notice.Route != "" {
		data["route"] = notice.Route
	}
	ctx, cancel := context.WithTimeout(context.Background(), pushFinishTotalBudget)
	defer cancel()
	sendPushTokenChunksWithTimeout(ctx, nil, n.pushClient, list, notice.Title, notice.Body, data, pushSendTimeout,
		customlogger.Tag("notif_type", notice.Type))
}
