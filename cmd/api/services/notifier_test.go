package services

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/calendar"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/domains/notification"
	"simple-arq-golang/cmd/api/testutils"
)

func syncNotifier(inbox daos.NotificationDaoInterface, client *mockExpoPushClient) *Notifier {
	n := NewNotifier(inbox, &mockPushTokenDao{mockFindByUserIDs: func(_ *gin.Context, ids []int64) ([]dbs.PushToken, error) {
		tokens := make([]dbs.PushToken, len(ids))
		for i, id := range ids {
			tokens[i] = dbs.PushToken{UserID: id, Token: "ExponentPushToken[" + string(rune('a'+i)) + "]"}
		}
		return tokens, nil
	}}, client)
	n.dispatch = func(fn func()) { fn() }
	return n
}

// Armar el mes de un grupo son muchas escrituras: un solo aviso sin leer y un
// solo push. Leído ese, el siguiente cambio vuelve a avisar.
func TestNotifier_JuntaLosCambiosSinLeer(t *testing.T) {
	db := testutils.SetupTestDB(t)
	inbox := daos.NewNotificationDao(db)
	client := &mockExpoPushClient{}
	n := syncNotifier(inbox, client)
	clock := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	n.now = func() time.Time { return clock }
	notice := Notice{Type: "calendar_changed", Title: "Cambios", Body: "uno", SourceKey: "group:1", MergeWithin: time.Hour}

	n.Send([]int64{901, 902, 901}, notice)
	clock = clock.Add(10 * time.Minute)
	notice.Body = "dos"
	n.Send([]int64{901, 902}, notice)

	rows, err := inbox.List(901, "corredor", 10, 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "dos", rows[0].Body)
	assert.Equal(t, 1, client.sendCallCount)

	_, err = inbox.MarkRead(901, nil, "corredor", clock)
	require.NoError(t, err)
	n.Send([]int64{901, 902}, notice)
	rows, _ = inbox.List(901, "corredor", 10, 0)
	assert.Len(t, rows, 2)
	rows, _ = inbox.List(902, "corredor", 10, 0)
	assert.Len(t, rows, 1, "el que no leyó sigue con uno")
}

func TestNotificationService_SeparaPorRolYSoloLoPropio(t *testing.T) {
	db := testutils.SetupTestDB(t)
	inbox := daos.NewNotificationDao(db)
	service := NewNotificationService(inbox)
	n := syncNotifier(inbox, &mockExpoPushClient{})
	n.Send([]int64{911}, Notice{Type: "payment_received", Title: "Pago"})
	n.Send([]int64{911}, Notice{Type: "achievement_unlocked", Title: "Logro"})
	n.Send([]int64{911}, Notice{Type: "password_changed", Title: "Clave"})
	n.Send([]int64{912}, Notice{Type: "payment_received", Title: "De otro"})

	unread, err := service.Unread(nil, 911)
	require.NoError(t, err)
	assert.Equal(t, notification.UnreadResponse{Runner: 2, Trainer: 2, Total: 3}, *unread)

	list, err := service.List(nil, 911, "entrenador", 1)
	require.NoError(t, err)
	require.Len(t, list.Items, 2)
	assert.False(t, list.HasMore)

	other, _ := service.List(nil, 912, "", 1)
	marked, err := service.MarkRead(nil, 911, notification.MarkReadRequest{IDs: []int64{other.Items[0].ID}})
	require.NoError(t, err)
	assert.Zero(t, marked.Updated, "no se pueden marcar los de otro")

	marked, err = service.MarkRead(nil, 911, notification.MarkReadRequest{Role: "entrenador"})
	require.NoError(t, err)
	assert.Equal(t, int64(2), marked.Updated)

	_, err = service.List(nil, 911, "admin", 1)
	assert.ErrorIs(t, err, ErrNotificationInvalidRole)
}

type calendarStub struct {
	CalendarServiceInterface
	response *calendar.CalendarDayResponse
	err      error
}

func (s calendarStub) UpdateAssignment(*gin.Context, int64, int64, calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error) {
	return s.response, s.err
}

func TestCalendarNotices_CancelarAvisaALosDemasDelGrupo(t *testing.T) {
	db := testutils.SetupTestDB(t)
	inbox := daos.NewNotificationDao(db)
	group := dbs.Group{TeamID: 1, Name: "Fondistas"}
	require.NoError(t, db.Create(&group).Error)
	for _, id := range []int64{921, 922} {
		require.NoError(t, db.Create(&dbs.GroupUser{GroupID: group.ID, UserID: id, DateStart: time.Now()}).Error)
	}
	reason := "Alerta por tormenta."
	stub := calendarStub{response: &calendar.CalendarDayResponse{GroupID: group.ID, Date: "2027-01-05", Kind: "cancelled", CancelledReason: &reason}}
	service := WithCalendarNotices(stub, syncNotifier(inbox, &mockExpoPushClient{}), nil, daos.NewGroupDao(db), daos.NewGroupUserDao(db))

	_, err := service.UpdateAssignment(nil, 5, 922, calendar.CalendarDayRequest{})
	require.NoError(t, err)

	rows, _ := inbox.List(921, "", 10, 0)
	require.Len(t, rows, 1)
	assert.Equal(t, "session_cancelled", rows[0].Type)
	assert.Equal(t, "El entrenamiento del 05/01, en Fondistas. Alerta por tormenta.", rows[0].Body)
	assert.Equal(t, "/calendar?date=2027-01-05", rows[0].Route)
	rows, _ = inbox.List(922, "", 10, 0)
	assert.Empty(t, rows, "quien hizo el cambio no se avisa a sí mismo")

	stub.err = ErrCalendarDayClosed
	service = WithCalendarNotices(stub, syncNotifier(inbox, &mockExpoPushClient{}), nil, daos.NewGroupDao(db), daos.NewGroupUserDao(db))
	_, err = service.UpdateAssignment(nil, 5, 922, calendar.CalendarDayRequest{})
	require.Error(t, err)
	rows, _ = inbox.List(921, "", 10, 0)
	assert.Len(t, rows, 1, "si la escritura falla no hay aviso")
}
