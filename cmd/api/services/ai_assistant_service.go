package services

import (
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/daos"
	"simple-arq-golang/cmd/api/domains/aiassistant"
	"simple-arq-golang/cmd/api/infrastructure/customlogger"
	"simple-arq-golang/cmd/api/restclients/aiserverclient"
)

// AiServerParamName es el registro de ai_parameters con la URL y el token del servidor de IA.
const AiServerParamName = "AI_SERVER"

// AiAssistantServiceInterface es el chat del entrenador con el asistente de IA.
type AiAssistantServiceInterface interface {
	CreateSession(ctx *gin.Context, userID int64) (*aiassistant.SessionResponse, error)
	SendMessage(ctx *gin.Context, userID int64, sessionID, text string) (*aiassistant.MessageResponse, error)
}

type aiAssistantService struct {
	env         config.AiServerEnv
	paramDao    daos.AiParameterDaoInterface
	userDao     daos.UserDaoInterface
	roleDao     daos.RoleDaoInterface
	userRoleDao daos.UserRoleDaoInterface
	client      aiserverclient.ClientInterface

	// owners guarda de quién es cada sesión del servidor de IA. El backend no
	// persiste el chat (lo guarda el servidor de IA); si se reinicia, el front
	// recibe 404 y abre una sesión nueva.
	mu     sync.Mutex
	owners map[string]int64
}

func NewAiAssistantService(env config.AiServerEnv, paramDao daos.AiParameterDaoInterface, userDao daos.UserDaoInterface,
	roleDao daos.RoleDaoInterface, userRoleDao daos.UserRoleDaoInterface, client aiserverclient.ClientInterface) AiAssistantServiceInterface {
	return &aiAssistantService{env: env, paramDao: paramDao, userDao: userDao, roleDao: roleDao,
		userRoleDao: userRoleDao, client: client, owners: map[string]int64{}}
}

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

	s.mu.Lock()
	s.owners[sid] = userID
	s.mu.Unlock()
	return &aiassistant.SessionResponse{SessionID: sid}, nil
}

func (s *aiAssistantService) SendMessage(ctx *gin.Context, userID int64, sessionID, text string) (*aiassistant.MessageResponse, error) {
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > aiassistant.MaxTextLength {
		return nil, &aiassistant.Error{Status: http.StatusBadRequest, Code: "invalid_text",
			Message: "El mensaje tiene que tener entre 1 y 1000 caracteres."}
	}
	s.mu.Lock()
	owner, ok := s.owners[sessionID]
	s.mu.Unlock()
	if !ok || owner != userID {
		return nil, &aiassistant.Error{Status: http.StatusNotFound, Code: "session_not_found",
			Message: "La conversación ya no existe. Empezá una nueva."}
	}
	cfg, failures, err := s.serverConfig(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.client.SendMessage(ctx.Request.Context(), cfg, sessionID, text)
	if err != nil {
		return nil, s.upstreamError(ctx, cfg, err)
	}
	s.connected(ctx, cfg, failures)
	return out, nil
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
