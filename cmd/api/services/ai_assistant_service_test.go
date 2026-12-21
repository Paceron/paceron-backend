package services

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/aiassistant"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/restclients/aiserverclient"
)

// --- Fakes -----------------------------------------------------------------

type fakeAiParamDao struct {
	param    *dbs.AiParameter
	findErr  error
	failures int
	resets   int
	blockAt  int
}

func (f *fakeAiParamDao) FindByName(ctx *gin.Context, name string) (*dbs.AiParameter, error) {
	return f.param, f.findErr
}

func (f *fakeAiParamDao) RegisterFailure(ctx *gin.Context, id int64) (bool, error) {
	f.failures++
	return f.blockAt > 0 && f.failures >= f.blockAt, nil
}

func (f *fakeAiParamDao) ResetFailures(ctx *gin.Context, id int64) error {
	f.resets++
	return nil
}

type fakeAiUserDao struct {
	daos.UserDaoInterface
	user *dbs.User
	err  error
}

func (f *fakeAiUserDao) FindByID(ctx *gin.Context, userID int64) (*dbs.User, error) {
	return f.user, f.err
}

type fakeAiUserRoleDao struct {
	daos.UserRoleDaoInterface
	roles []dbs.UserRole
	err   error
}

func (f *fakeAiUserRoleDao) FindByUserID(ctx *gin.Context, userID int64) ([]dbs.UserRole, error) {
	return f.roles, f.err
}

type fakeAiRoleDao struct {
	daos.RoleDaoInterface
	err error
}

func (f *fakeAiRoleDao) FindByIDs(ctx *gin.Context, ids []int64) ([]dbs.Role, error) {
	names := map[int64]string{1: "corredor", 2: "entrenador"}
	var out []dbs.Role
	for _, id := range ids {
		out = append(out, dbs.Role{ID: id, Name: names[id]})
	}
	return out, f.err
}

type fakeAiClient struct {
	gotCfg      aiassistant.ServerConfig
	gotUser     aiassistant.SessionUser
	gotText     string
	gotDeadline time.Duration // cuánto le quedaba al contexto del turno al llegar
	closed      bool
	err         error
	device      string
	deviceErr   error
	deviceCalls int
}

func (f *fakeAiClient) Device(ctx context.Context, cfg aiassistant.ServerConfig) (string, error) {
	f.deviceCalls++
	if f.deviceErr != nil {
		return aiassistant.DeviceGPU, f.deviceErr
	}
	if f.device == "" {
		return aiassistant.DeviceGPU, nil
	}
	return f.device, nil
}

func (f *fakeAiClient) CreateSession(ctx context.Context, cfg aiassistant.ServerConfig, user aiassistant.SessionUser) (string, error) {
	f.gotCfg, f.gotUser = cfg, user
	if f.err != nil {
		return "", f.err
	}
	return "sid-1", nil
}

func (f *fakeAiClient) SendMessage(ctx context.Context, cfg aiassistant.ServerConfig, sessionID, text string) (*aiassistant.MessageResponse, error) {
	f.gotCfg, f.gotText = cfg, text
	if d, ok := ctx.Deadline(); ok {
		f.gotDeadline = time.Until(d)
	}
	if f.err != nil {
		return nil, f.err
	}
	status := "answered"
	if f.closed {
		status = "closed"
	}
	return &aiassistant.MessageResponse{Status: status, Text: "ok", Thinking: []string{"pienso"}}, nil
}

func (f *fakeAiClient) GetSession(ctx context.Context, cfg aiassistant.ServerConfig, sessionID string) (string, []aiassistant.ConversationMessage, error) {
	f.gotCfg = cfg
	if f.err != nil {
		return "", nil, f.err
	}
	return "open", []aiassistant.ConversationMessage{
		{Role: "user", Text: "hola"},
		{Role: "assistant", Text: "ok", Thinking: []string{"pienso"}},
	}, nil
}

// fakeAiConvDao guarda las conversaciones en memoria, con el mismo contrato que el DAO real.
type fakeAiConvDao struct {
	convs     []*dbs.AiConversation
	createErr error
	findErr   error
	listErr   error
	turnErr   error
}

func (f *fakeAiConvDao) Create(ctx *gin.Context, c *dbs.AiConversation) error {
	if f.createErr != nil {
		return f.createErr
	}
	c.ID, c.Status = int64(len(f.convs)+1), "open"
	f.convs = append(f.convs, c)
	return nil
}

func (f *fakeAiConvDao) FindBySessionID(ctx *gin.Context, sid string) (*dbs.AiConversation, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	for _, c := range f.convs {
		if c.SessionID == sid {
			return c, nil
		}
	}
	return nil, nil
}

func (f *fakeAiConvDao) ListByUser(ctx *gin.Context, userID int64, limit int) ([]dbs.AiConversation, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []dbs.AiConversation
	for _, c := range f.convs {
		if c.UserID == userID && c.MessageCount > 0 {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (f *fakeAiConvDao) RecordTurn(ctx *gin.Context, sid, title string, closed bool) error {
	if f.turnErr != nil {
		return f.turnErr
	}
	c, _ := f.FindBySessionID(ctx, sid)
	c.MessageCount++
	if c.Title == "" {
		c.Title = title
	}
	if closed {
		c.Status = "closed"
	}
	return nil
}

// --- Helpers ---------------------------------------------------------------

func aiCtx() *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	return c
}

func sp(s string) *string { return &s }
func ip(i int) *int       { return &i }

func activeRole(roleID int64) dbs.UserRole { return dbs.UserRole{RoleID: roleID, Status: "active"} }

type aiFixture struct {
	params *fakeAiParamDao
	convs  *fakeAiConvDao
	client *fakeAiClient
	svc    AiAssistantServiceInterface
}

func newAiFixture(env config.AiServerEnv, roles ...dbs.UserRole) *aiFixture {
	if roles == nil {
		roles = []dbs.UserRole{activeRole(2)}
	}
	f := &aiFixture{
		params: &fakeAiParamDao{param: &dbs.AiParameter{ID: 7, Name: "AI_SERVER", Active: true,
			TextValOne: sp(" http://pod:8100 "), TextValTwo: sp("tok"), NumericValOne: ip(0)}},
		convs:  &fakeAiConvDao{},
		client: &fakeAiClient{},
	}
	f.svc = NewAiAssistantService(env, f.params, f.convs,
		&fakeAiUserDao{user: &dbs.User{ID: 5, Name: "Ciro", Surname: "Gómez"}},
		&fakeAiRoleDao{}, &fakeAiUserRoleDao{roles: roles}, f.client)
	return f
}

var dbEnv = config.AiServerEnv{FromDB: true, Harness: "rag"}

func aiErrCode(t *testing.T, err error) (int, string) {
	t.Helper()
	var e *aiassistant.Error
	require.ErrorAs(t, err, &e)
	return e.Status, e.Code
}

// --- Tests -----------------------------------------------------------------

func TestAiCreateSessionConLaClaveDeLaBase(t *testing.T) {
	f := newAiFixture(dbEnv)
	out, err := f.svc.CreateSession(aiCtx(), 5)
	require.NoError(t, err)
	assert.Equal(t, "sid-1", out.SessionID)
	assert.Equal(t, aiassistant.ServerConfig{URL: "http://pod:8100", Token: "tok", Harness: "rag", ParamID: 7}, f.client.gotCfg)
	assert.Equal(t, aiassistant.SessionUser{Name: "Ciro Gómez", Roles: []string{"trainer"}}, f.client.gotUser)
}

func TestAiCreateSessionConElEntornoYAmbosRoles(t *testing.T) {
	env := config.AiServerEnv{FromDB: false, URL: "http://127.0.0.1:8100", Token: "local", Harness: "rag"}
	f := newAiFixture(env, activeRole(1), activeRole(2))
	_, err := f.svc.CreateSession(aiCtx(), 5)
	require.NoError(t, err)
	assert.Equal(t, aiassistant.ServerConfig{URL: "http://127.0.0.1:8100", Token: "local", Harness: "rag"}, f.client.gotCfg)
	assert.Equal(t, []string{"trainer", "runner"}, f.client.gotUser.Roles)
}

func TestAiSoloEntrenadores(t *testing.T) {
	now := time.Now()
	f := newAiFixture(dbEnv, activeRole(1), dbs.UserRole{RoleID: 2, Status: "active", DeletedAt: &now})
	_, err := f.svc.CreateSession(aiCtx(), 5)
	status, code := aiErrCode(t, err)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "not_a_trainer", code)
}

func TestAiNoDisponibleSiNoHayConfig(t *testing.T) {
	cases := map[string]func(f *aiFixture){
		"sin registro":  func(f *aiFixture) { f.params.param = nil },
		"desactivado":   func(f *aiFixture) { f.params.param.Active = false },
		"sin token":     func(f *aiFixture) { f.params.param.TextValTwo = sp(" ") },
		"error de base": func(f *aiFixture) { f.params.findErr = errors.New("db") },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := newAiFixture(dbEnv)
			mutate(f)
			_, err := f.svc.CreateSession(aiCtx(), 5)
			status, code := aiErrCode(t, err)
			assert.Equal(t, http.StatusServiceUnavailable, status)
			assert.Equal(t, "ai_unavailable", code)
		})
	}
	t.Run("entorno sin URL", func(t *testing.T) {
		f := newAiFixture(config.AiServerEnv{Harness: "rag"})
		_, err := f.svc.CreateSession(aiCtx(), 5)
		status, _ := aiErrCode(t, err)
		assert.Equal(t, http.StatusServiceUnavailable, status)
	})
}

func TestAiHarnessDeLaBaseGanaAlDelEntorno(t *testing.T) {
	f := newAiFixture(dbEnv)
	f.params.param.TextValThree = sp("sql")
	_, err := f.svc.CreateSession(aiCtx(), 5)
	require.NoError(t, err)
	assert.Equal(t, "sql", f.client.gotCfg.Harness)
}

func TestAiSendMessageSoloEnSesionesPropias(t *testing.T) {
	f := newAiFixture(dbEnv)
	_, err := f.svc.CreateSession(aiCtx(), 5)
	require.NoError(t, err)

	out, err := f.svc.SendMessage(aiCtx(), 5, "sid-1", "  ¿cómo creo un plan?  ")
	require.NoError(t, err)
	assert.Equal(t, []string{"pienso"}, out.Thinking)
	assert.Equal(t, "¿cómo creo un plan?", f.client.gotText)

	_, err = f.svc.SendMessage(aiCtx(), 6, "sid-1", "hola")
	status, _ := aiErrCode(t, err)
	assert.Equal(t, http.StatusNotFound, status)
	_, err = f.svc.SendMessage(aiCtx(), 5, "otra", "hola")
	status, _ = aiErrCode(t, err)
	assert.Equal(t, http.StatusNotFound, status)
}

func TestAiSendMessageValidaElTexto(t *testing.T) {
	f := newAiFixture(dbEnv)
	_, _ = f.svc.CreateSession(aiCtx(), 5)
	for _, text := range []string{"   ", string(make([]rune, 1001))} {
		_, err := f.svc.SendMessage(aiCtx(), 5, "sid-1", text)
		status, _ := aiErrCode(t, err)
		assert.Equal(t, http.StatusBadRequest, status)
	}
}

func TestAiFallosDeConexionCuentanYElExitoReinicia(t *testing.T) {
	f := newAiFixture(dbEnv)
	f.params.blockAt = 2
	f.client.err = &aiserverclient.Error{Unreachable: true, Message: "sin conexión"}

	_, err := f.svc.CreateSession(aiCtx(), 5)
	status, _ := aiErrCode(t, err)
	assert.Equal(t, http.StatusServiceUnavailable, status)
	_, _ = f.svc.CreateSession(aiCtx(), 5)
	assert.Equal(t, 2, f.params.failures)

	// Con fallos acumulados, una respuesta buena los reinicia.
	f.client.err = nil
	f.params.param.NumericValOne = ip(2)
	_, err = f.svc.CreateSession(aiCtx(), 5)
	require.NoError(t, err)
	assert.Equal(t, 1, f.params.resets)

	// Sin fallos acumulados no hace falta tocar la base.
	f.params.param.NumericValOne = ip(0)
	_, _ = f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")
	assert.Equal(t, 1, f.params.resets)
}

func TestAiConElEntornoNoSeCuentanFallos(t *testing.T) {
	f := newAiFixture(config.AiServerEnv{URL: "http://x", Token: "t", Harness: "rag"})
	f.client.err = &aiserverclient.Error{Unreachable: true}
	_, _ = f.svc.CreateSession(aiCtx(), 5)
	assert.Equal(t, 0, f.params.failures)
}

func TestAiErroresDelServidorSeTraducen(t *testing.T) {
	cases := map[string]int{
		"session_not_found": http.StatusNotFound,
		"session_closed":    http.StatusConflict,
		"turn_in_progress":  http.StatusConflict,
		"queue_full":        http.StatusTooManyRequests,
		"timeout":           http.StatusGatewayTimeout,
		"validation_error":  http.StatusBadRequest,
		"model_error":       http.StatusServiceUnavailable,
	}
	for code, want := range cases {
		t.Run(code, func(t *testing.T) {
			f := newAiFixture(dbEnv)
			_, _ = f.svc.CreateSession(aiCtx(), 5)
			f.client.err = &aiserverclient.Error{Status: 400, Code: code}
			_, err := f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")
			status, _ := aiErrCode(t, err)
			assert.Equal(t, want, status)
			assert.Equal(t, 0, f.params.failures)
		})
	}
	t.Run("error desconocido", func(t *testing.T) {
		f := newAiFixture(dbEnv)
		f.client.err = errors.New("raro")
		_, err := f.svc.CreateSession(aiCtx(), 5)
		status, _ := aiErrCode(t, err)
		assert.Equal(t, http.StatusServiceUnavailable, status)
	})
}

func TestAiErroresDeUsuarioYRoles(t *testing.T) {
	f := newAiFixture(dbEnv)
	svc := NewAiAssistantService(dbEnv, f.params, f.convs, &fakeAiUserDao{}, &fakeAiRoleDao{}, &fakeAiUserRoleDao{}, f.client)
	_, err := svc.CreateSession(aiCtx(), 5)
	status, _ := aiErrCode(t, err)
	assert.Equal(t, http.StatusNotFound, status)

	svc = NewAiAssistantService(dbEnv, f.params, f.convs, &fakeAiUserDao{err: errors.New("db")}, &fakeAiRoleDao{}, &fakeAiUserRoleDao{}, f.client)
	_, err = svc.CreateSession(aiCtx(), 5)
	assert.Error(t, err)

	user := &fakeAiUserDao{user: &dbs.User{ID: 5}}
	svc = NewAiAssistantService(dbEnv, f.params, f.convs, user, &fakeAiRoleDao{}, &fakeAiUserRoleDao{err: errors.New("db")}, f.client)
	_, err = svc.CreateSession(aiCtx(), 5)
	assert.Error(t, err)

	svc = NewAiAssistantService(dbEnv, f.params, f.convs, user, &fakeAiRoleDao{err: errors.New("db")},
		&fakeAiUserRoleDao{roles: []dbs.UserRole{activeRole(2)}}, f.client)
	_, err = svc.CreateSession(aiCtx(), 5)
	assert.Error(t, err)

	// Sin nombre cargado igual se presenta como entrenador.
	svc = NewAiAssistantService(dbEnv, f.params, f.convs, user, &fakeAiRoleDao{}, &fakeAiUserRoleDao{roles: []dbs.UserRole{activeRole(2)}}, f.client)
	_, err = svc.CreateSession(aiCtx(), 5)
	require.NoError(t, err)
	assert.Equal(t, "Entrenador", f.client.gotUser.Name)
}

func TestAiConversacionesSeListanConTituloYTipo(t *testing.T) {
	f := newAiFixture(dbEnv)
	f.params.param.TextValThree = sp("sql")
	_, err := f.svc.CreateSession(aiCtx(), 5)
	require.NoError(t, err)

	// Recién creada no se lista: todavía no tiene ningún turno.
	list, err := f.svc.ListConversations(aiCtx(), 5)
	require.NoError(t, err)
	assert.Empty(t, list.Conversations)

	long := strings.Repeat("a", 100)
	_, err = f.svc.SendMessage(aiCtx(), 5, "sid-1", long)
	require.NoError(t, err)
	_, err = f.svc.SendMessage(aiCtx(), 5, "sid-1", "segunda")
	require.NoError(t, err)

	list, err = f.svc.ListConversations(aiCtx(), 5)
	require.NoError(t, err)
	require.Len(t, list.Conversations, 1)
	c := list.Conversations[0]
	assert.Equal(t, "sql", c.Harness)
	assert.Equal(t, 2, c.MessageCount)
	assert.Equal(t, strings.Repeat("a", 79)+"…", c.Title, "el título es la primera pregunta, recortada")

	other, err := f.svc.ListConversations(aiCtx(), 6)
	require.NoError(t, err)
	assert.Empty(t, other.Conversations)
}

func TestAiSendMessageUsaElHarnessDeLaConversacion(t *testing.T) {
	// Si se cambia el harness del registro, las conversaciones viejas siguen en el suyo.
	f := newAiFixture(dbEnv)
	_, _ = f.svc.CreateSession(aiCtx(), 5)
	f.params.param.TextValThree = sp("sql")
	_, err := f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")
	require.NoError(t, err)
	assert.Equal(t, "rag", f.client.gotCfg.Harness)
}

func TestAiRespuestaCerradaMarcaLaConversacion(t *testing.T) {
	f := newAiFixture(dbEnv)
	_, _ = f.svc.CreateSession(aiCtx(), 5)
	f.client.closed = true
	_, err := f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")
	require.NoError(t, err)
	assert.Equal(t, "closed", f.convs.convs[0].Status)
}

func TestAiGetConversationDevuelveLosMensajes(t *testing.T) {
	f := newAiFixture(dbEnv)
	_, _ = f.svc.CreateSession(aiCtx(), 5)
	_, _ = f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")

	got, err := f.svc.GetConversation(aiCtx(), 5, "sid-1")
	require.NoError(t, err)
	assert.Equal(t, "sid-1", got.SessionID)
	assert.Equal(t, "open", got.Status)
	require.Len(t, got.Messages, 2)
	assert.Equal(t, []string{"pienso"}, got.Messages[1].Thinking)

	_, err = f.svc.GetConversation(aiCtx(), 6, "sid-1")
	status, _ := aiErrCode(t, err)
	assert.Equal(t, http.StatusNotFound, status, "una conversación ajena es 404")

	f.client.err = &aiserverclient.Error{Status: http.StatusNotFound, Code: "session_not_found", Message: "no"}
	_, err = f.svc.GetConversation(aiCtx(), 5, "sid-1")
	status, _ = aiErrCode(t, err)
	assert.Equal(t, http.StatusNotFound, status)
}

func TestAiErroresDelHistorial(t *testing.T) {
	f := newAiFixture(dbEnv)
	f.convs.createErr = errors.New("db")
	_, err := f.svc.CreateSession(aiCtx(), 5)
	require.Error(t, err)

	f = newAiFixture(dbEnv)
	f.convs.listErr = errors.New("db")
	_, err = f.svc.ListConversations(aiCtx(), 5)
	require.Error(t, err)

	f = newAiFixture(dbEnv)
	f.convs.findErr = errors.New("db")
	_, err = f.svc.GetConversation(aiCtx(), 5, "sid-1")
	require.Error(t, err)

	// Un fallo al registrar el turno no le quita la respuesta al usuario.
	f = newAiFixture(dbEnv)
	_, _ = f.svc.CreateSession(aiCtx(), 5)
	f.convs.turnErr = errors.New("db")
	out, err := f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")
	require.NoError(t, err)
	assert.Equal(t, "ok", out.Text)
}

func TestAiElTimeoutDelTurnoSaleDelDispositivo(t *testing.T) {
	for device, want := range map[string]time.Duration{aiassistant.DeviceCPU: 660 * time.Second, aiassistant.DeviceGPU: 150 * time.Second} {
		f := newAiFixture(dbEnv)
		f.client.device = device
		out, err := f.svc.CreateSession(aiCtx(), 5)
		require.NoError(t, err)
		assert.Equal(t, device, out.Device, "el front usa el mismo dispositivo para su timeout")

		_, err = f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")
		require.NoError(t, err)
		assert.InDelta(t, want.Seconds(), f.client.gotDeadline.Seconds(), 5, device)

		got, err := f.svc.GetConversation(aiCtx(), 5, "sid-1")
		require.NoError(t, err)
		assert.Equal(t, device, got.Device)
	}
}

func TestAiElDispositivoSePreguntaUnaVezPorMinuto(t *testing.T) {
	f := newAiFixture(dbEnv)
	f.client.device = aiassistant.DeviceCPU
	now := time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC)
	f.svc.(*aiAssistantService).now = func() time.Time { return now }

	_, _ = f.svc.CreateSession(aiCtx(), 5)
	_, _ = f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")
	assert.Equal(t, 1, f.client.deviceCalls)

	now = now.Add(61 * time.Second)
	_, _ = f.svc.SendMessage(aiCtx(), 5, "sid-1", "otra")
	assert.Equal(t, 2, f.client.deviceCalls)
}

func TestAiSiNoSeSabeElDispositivoEsGPUYSeVuelveAPreguntar(t *testing.T) {
	f := newAiFixture(dbEnv)
	f.client.deviceErr = errors.New("sin health")
	out, err := f.svc.CreateSession(aiCtx(), 5)
	require.NoError(t, err)
	assert.Equal(t, aiassistant.DeviceGPU, out.Device)
	_, _ = f.svc.SendMessage(aiCtx(), 5, "sid-1", "hola")
	assert.Equal(t, 2, f.client.deviceCalls, "un fallo no se cachea")
}
