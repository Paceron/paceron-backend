package services

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/aiassistant"
	"simple-arq-golang/cmd/api/domains/dbs"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/restclients/aiserverclient"
)

// AiServerParamName es el registro de ai_parameters con la URL y el token del servidor de IA.
const AiServerParamName = "AI_SERVER"

// AiAssistantServiceInterface es el chat del entrenador con el asistente de IA.
type AiAssistantServiceInterface interface {
	CreateSession(ctx *gin.Context, userID int64) (*aiassistant.SessionResponse, error)
	SendMessage(ctx *gin.Context, userID int64, sessionID, text string) (*aiassistant.MessageResponse, error)
	ListConversations(ctx *gin.Context, userID int64) (*aiassistant.ConversationListResponse, error)
	GetConversation(ctx *gin.Context, userID int64, sessionID string) (*aiassistant.ConversationDetail, error)
}

// conversationListLimit es cuántas conversaciones devuelve el listado.
const conversationListLimit = 50

// conversationTitleRunes es el largo máximo del título (la primera pregunta).
const conversationTitleRunes = 80

type aiAssistantService struct {
	env         config.AiServerEnv
	paramDao    daos.AiParameterDaoInterface
	convDao     daos.AiConversationDaoInterface
	userDao     daos.UserDaoInterface
	roleDao     daos.RoleDaoInterface
	userRoleDao daos.UserRoleDaoInterface
	client      aiserverclient.ClientInterface

	now     func() time.Time
	devMu   sync.Mutex
	devURL  string
	devName string
	devAt   time.Time
}

// deviceTTL es cuánto se recuerda el dispositivo del servidor de IA antes de
// volver a preguntar /health.
const deviceTTL = time.Minute

// NewAiAssistantService arma el servicio. Los mensajes viven en el servidor de
// IA; ai_conversations guarda de quién es cada sesión y lo que hace falta para
// listarlas.
func NewAiAssistantService(env config.AiServerEnv, paramDao daos.AiParameterDaoInterface, convDao daos.AiConversationDaoInterface,
	userDao daos.UserDaoInterface, roleDao daos.RoleDaoInterface, userRoleDao daos.UserRoleDaoInterface,
	client aiserverclient.ClientInterface) AiAssistantServiceInterface {
	return &aiAssistantService{env: env, paramDao: paramDao, convDao: convDao, userDao: userDao, roleDao: roleDao,
		userRoleDao: userRoleDao, client: client, now: time.Now}
}

// device dice dónde corre el modelo ("gpu" o "cpu"), cacheado un minuto por URL.
// Si /health falla se asume GPU (el plazo corto) y no se cachea.
func (s *aiAssistantService) device(ctx *gin.Context, cfg aiassistant.ServerConfig) string {
	s.devMu.Lock()
	if s.devURL == cfg.URL && s.now().Sub(s.devAt) < deviceTTL {
		d := s.devName
		s.devMu.Unlock()
		return d
	}
	s.devMu.Unlock()

	d, err := s.client.Device(ctx.Request.Context(), cfg)
	if err != nil {
		customlogger.Warn(ctx, "no se pudo leer el dispositivo del servidor de IA: "+err.Error(), customlogger.TagMethod("device"))
		return aiassistant.DeviceGPU
	}
	s.devMu.Lock()
	s.devURL, s.devName, s.devAt = cfg.URL, d, s.now()
	s.devMu.Unlock()
	return d
}

var errAiConversationNotFound = &aiassistant.Error{Status: http.StatusNotFound, Code: "session_not_found",
	Message: "La conversación ya no existe. Empezá una nueva."}

var errAiUnavailable = &aiassistant.Error{Status: http.StatusServiceUnavailable, Code: "ai_unavailable",
	Message: "El asistente no está disponible en este momento."}

func (s *aiAssistantService) CreateSession(ctx *gin.Context, userID int64) (*aiassistant.SessionResponse, error) {
	user, err := s.sessionUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	cfg, failures, err := s.serverConfig(ctx)
	if err != nil {
		return nil, err
	}
	sid, err := s.client.CreateSession(ctx.Request.Context(), cfg, *user)
	if err != nil {
		return nil, s.upstreamError(ctx, cfg, err)
	}
	s.connected(ctx, cfg, failures)

	if err := s.convDao.Create(ctx, &dbs.AiConversation{UserID: userID, SessionID: sid, Harness: cfg.Harness}); err != nil {
		customlogger.Error(ctx, "error guardando la conversación", err, customlogger.TagMethod("CreateSession"))
		return nil, errors.New("error guardando la conversación")
	}
	return &aiassistant.SessionResponse{SessionID: sid, Device: s.device(ctx, cfg)}, nil
}

func (s *aiAssistantService) SendMessage(ctx *gin.Context, userID int64, sessionID, text string) (*aiassistant.MessageResponse, error) {
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > aiassistant.MaxTextLength {
		return nil, &aiassistant.Error{Status: http.StatusBadRequest, Code: "invalid_text",
			Message: "El mensaje tiene que tener entre 1 y 1000 caracteres."}
	}
	conv, err := s.ownedConversation(ctx, userID, sessionID)
	if err != nil {
		return nil, err
	}
	cfg, failures, err := s.serverConfig(ctx)
	if err != nil {
		return nil, err
	}
	cfg.Harness = conv.Harness
	turnCtx, cancel := context.WithTimeout(ctx.Request.Context(), aiassistant.TurnTimeout(s.device(ctx, cfg)))
	defer cancel()
	out, err := s.client.SendMessage(turnCtx, cfg, sessionID, text)
	if err != nil {
		return nil, s.upstreamError(ctx, cfg, err)
	}
	s.connected(ctx, cfg, failures)
	if err := s.convDao.RecordTurn(ctx, sessionID, truncateRunes(text, conversationTitleRunes), out.Status == "closed"); err != nil {
		// La respuesta ya está: un fallo del historial no se la quita al usuario.
		customlogger.Error(ctx, "error registrando el turno", err, customlogger.TagMethod("SendMessage"))
	}
	return out, nil
}

func (s *aiAssistantService) ListConversations(ctx *gin.Context, userID int64) (*aiassistant.ConversationListResponse, error) {
	convs, err := s.convDao.ListByUser(ctx, userID, conversationListLimit)
	if err != nil {
		customlogger.Error(ctx, "error listando conversaciones", err, customlogger.TagMethod("ListConversations"))
		return nil, errors.New("error listando conversaciones")
	}
	out := &aiassistant.ConversationListResponse{Conversations: make([]aiassistant.ConversationSummary, 0, len(convs))}
	for _, c := range convs {
		out.Conversations = append(out.Conversations, summaryOf(c))
	}
	return out, nil
}

func (s *aiAssistantService) GetConversation(ctx *gin.Context, userID int64, sessionID string) (*aiassistant.ConversationDetail, error) {
	conv, err := s.ownedConversation(ctx, userID, sessionID)
	if err != nil {
		return nil, err
	}
	cfg, failures, err := s.serverConfig(ctx)
	if err != nil {
		return nil, err
	}
	cfg.Harness = conv.Harness
	status, msgs, err := s.client.GetSession(ctx.Request.Context(), cfg, sessionID)
	if err != nil {
		return nil, s.upstreamError(ctx, cfg, err)
	}
	s.connected(ctx, cfg, failures)
	detail := &aiassistant.ConversationDetail{ConversationSummary: summaryOf(*conv), Messages: msgs, Device: s.device(ctx, cfg)}
	if status != "" {
		detail.Status = status
	}
	return detail, nil
}

// ownedConversation devuelve la conversación si es del usuario; si no, 404 (no
// se distingue "no existe" de "es de otro", para no filtrar ids ajenos).
func (s *aiAssistantService) ownedConversation(ctx *gin.Context, userID int64, sessionID string) (*dbs.AiConversation, error) {
	conv, err := s.convDao.FindBySessionID(ctx, sessionID)
	if err != nil {
		customlogger.Error(ctx, "error buscando la conversación", err, customlogger.TagMethod("ownedConversation"))
		return nil, errors.New("error consultando la conversación")
	}
	if conv == nil || conv.UserID != userID {
		return nil, errAiConversationNotFound
	}
	return conv, nil
}

func summaryOf(c dbs.AiConversation) aiassistant.ConversationSummary {
	return aiassistant.ConversationSummary{SessionID: c.SessionID, Harness: c.Harness, Title: c.Title,
		Status: c.Status, MessageCount: c.MessageCount, UpdatedAt: c.UpdatedAt}
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// sessionUser arma el usuario para el servidor de IA. Solo entrenadores usan el
// asistente; si además es corredor, la documentación de corredor también entra.
func (s *aiAssistantService) sessionUser(ctx *gin.Context, userID int64) (*aiassistant.SessionUser, error) {
	user, err := s.userDao.FindByID(ctx, userID)
	if err != nil {
		customlogger.Error(ctx, "error buscando usuario para el asistente", err, customlogger.TagMethod("sessionUser"))
		return nil, errors.New("error consultando el usuario")
	}
	if user == nil {
		return nil, &aiassistant.Error{Status: http.StatusNotFound, Code: "user_not_found", Message: "usuario no encontrado"}
	}
	assignments, err := s.userRoleDao.FindByUserID(ctx, userID)
	if err != nil {
		return nil, errors.New("error consultando roles")
	}
	var ids []int64
	for _, a := range assignments {
		if a.Status == "active" && a.DeletedAt == nil {
			ids = append(ids, a.RoleID)
		}
	}
	names := map[string]bool{}
	if len(ids) > 0 {
		roles, err := s.roleDao.FindByIDs(ctx, ids)
		if err != nil {
			return nil, errors.New("error consultando roles")
		}
		for _, r := range roles {
			names[r.Name] = true
		}
	}
	if !names["entrenador"] {
		return nil, &aiassistant.Error{Status: http.StatusForbidden, Code: "not_a_trainer",
			Message: "El asistente es solo para entrenadores."}
	}
	roles := []string{"trainer"}
	if names["corredor"] {
		roles = append(roles, "runner")
	}
	name := strings.TrimSpace(user.Name + " " + user.Surname)
	if name == "" {
		name = "Entrenador"
	}
	return &aiassistant.SessionUser{Name: name, Roles: roles}, nil
}

// serverConfig devuelve a qué servidor hablarle y los fallos que lleva acumulados.
func (s *aiAssistantService) serverConfig(ctx *gin.Context) (aiassistant.ServerConfig, int, error) {
	if !s.env.FromDB {
		if s.env.URL == "" || s.env.Token == "" {
			return aiassistant.ServerConfig{}, 0, errAiUnavailable
		}
		return aiassistant.ServerConfig{URL: s.env.URL, Token: s.env.Token, Harness: s.env.Harness}, 0, nil
	}
	p, err := s.paramDao.FindByName(ctx, AiServerParamName)
	if err != nil {
		customlogger.Error(ctx, "error leyendo ai_parameters", err, customlogger.TagMethod("serverConfig"))
		return aiassistant.ServerConfig{}, 0, errAiUnavailable
	}
	if p == nil || !p.Active || p.TextValOne == nil || p.TextValTwo == nil ||
		strings.TrimSpace(*p.TextValOne) == "" || strings.TrimSpace(*p.TextValTwo) == "" {
		return aiassistant.ServerConfig{}, 0, errAiUnavailable
	}
	harness := s.env.Harness
	if p.TextValThree != nil && strings.TrimSpace(*p.TextValThree) != "" {
		harness = strings.TrimSpace(*p.TextValThree)
	}
	failures := 0
	if p.NumericValOne != nil {
		failures = *p.NumericValOne
	}
	return aiassistant.ServerConfig{URL: strings.TrimSpace(*p.TextValOne), Token: strings.TrimSpace(*p.TextValTwo),
		Harness: harness, ParamID: p.ID}, failures, nil
}

// connected reinicia la cuenta de fallos después de una respuesta del servidor.
func (s *aiAssistantService) connected(ctx *gin.Context, cfg aiassistant.ServerConfig, failures int) {
	if cfg.ParamID == 0 || failures == 0 {
		return
	}
	if err := s.paramDao.ResetFailures(ctx, cfg.ParamID); err != nil {
		customlogger.Error(ctx, "error reiniciando fallos del servidor de IA", err, customlogger.TagMethod("connected"))
	}
}

// upstreamError traduce un fallo del servidor de IA. Los de conexión cuentan para
// desactivar la clave (ai_parameters) a los 10 seguidos.
func (s *aiAssistantService) upstreamError(ctx *gin.Context, cfg aiassistant.ServerConfig, err error) error {
	var e *aiserverclient.Error
	if !errors.As(err, &e) {
		return errAiUnavailable
	}
	if e.Unreachable {
		customlogger.Warn(ctx, "servidor de IA inalcanzable: "+e.Message, customlogger.TagMethod("upstreamError"))
		if cfg.ParamID != 0 {
			blocked, derr := s.paramDao.RegisterFailure(ctx, cfg.ParamID)
			if derr != nil {
				customlogger.Error(ctx, "error registrando fallo del servidor de IA", derr, customlogger.TagMethod("upstreamError"))
			} else if blocked {
				customlogger.Warn(ctx, "servidor de IA desactivado por fallos consecutivos", customlogger.TagMethod("upstreamError"))
			}
		}
		return errAiUnavailable
	}
	switch e.Code {
	case "session_not_found":
		return &aiassistant.Error{Status: http.StatusNotFound, Code: e.Code, Message: "La conversación ya no existe. Empezá una nueva."}
	case "session_closed":
		return &aiassistant.Error{Status: http.StatusConflict, Code: e.Code, Message: "La conversación terminó. Empezá una nueva."}
	case "turn_in_progress":
		return &aiassistant.Error{Status: http.StatusConflict, Code: e.Code, Message: "Todavía estoy respondiendo el mensaje anterior."}
	case "queue_full":
		return &aiassistant.Error{Status: http.StatusTooManyRequests, Code: e.Code, Message: "Hay muchas consultas en curso. Probá en unos segundos."}
	case "timeout":
		return &aiassistant.Error{Status: http.StatusGatewayTimeout, Code: e.Code, Message: "El asistente tardó demasiado en responder. Probá de nuevo."}
	case "validation_error":
		return &aiassistant.Error{Status: http.StatusBadRequest, Code: "invalid_text", Message: "El mensaje no es válido."}
	}
	customlogger.Warn(ctx, "error del servidor de IA: "+e.Error(), customlogger.TagMethod("upstreamError"))
	return errAiUnavailable
}
