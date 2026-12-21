// Package aiserverclient habla con el servidor de IA de Paceron (el harness, no el
// motor de inferencia). A diferencia de los otros restclients, la URL base y el
// token no son fijos: salen de la paramétrica ai_parameters o del entorno en cada
// pedido, porque la clave se rota seguido.
package aiserverclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"simple-arq-golang/cmd/api/domains/aiassistant"
)

// Timeout es el máximo absoluto del cliente HTTP: el turno más largo (modelo en
// CPU). Cada mensaje lleva además su propio plazo según el dispositivo
// (aiassistant.TurnTimeout).
var Timeout = aiassistant.TurnTimeout(aiassistant.DeviceCPU)

// healthTimeout es cuánto se espera /health para saber el dispositivo.
const healthTimeout = 5 * time.Second

// Error es un fallo hablando con el servidor de IA.
//   - Unreachable: no hubo conexión (red caída, timeout, 502/503/504 de un proxy, 401).
//     Son los que cuentan para desactivar la clave.
//   - Si no, el servidor contestó con un error propio (Status y Code de su cuerpo).
type Error struct {
	Unreachable bool
	Status      int
	Code        string
	Message     string
}

func (e *Error) Error() string {
	if e.Unreachable {
		return fmt.Sprintf("servidor de IA inalcanzable: %s", e.Message)
	}
	return fmt.Sprintf("servidor de IA respondió %d %s: %s", e.Status, e.Code, e.Message)
}

type ClientInterface interface {
	CreateSession(ctx context.Context, cfg aiassistant.ServerConfig, user aiassistant.SessionUser) (string, error)
	SendMessage(ctx context.Context, cfg aiassistant.ServerConfig, sessionID, text string) (*aiassistant.MessageResponse, error)
	GetSession(ctx context.Context, cfg aiassistant.ServerConfig, sessionID string) (status string, messages []aiassistant.ConversationMessage, err error)
	// Device dice dónde corre el modelo ("gpu" o "cpu") según /health; si no se
	// puede saber, devuelve "gpu" y el error.
	Device(ctx context.Context, cfg aiassistant.ServerConfig) (string, error)
}

type client struct {
	http *http.Client
}

func New(httpClient *http.Client) ClientInterface {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: Timeout}
	}
	return &client{http: httpClient}
}

func (c *client) CreateSession(ctx context.Context, cfg aiassistant.ServerConfig, user aiassistant.SessionUser) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	path := fmt.Sprintf("/v1/%s/sessions", cfg.Harness)
	if err := c.post(ctx, cfg, path, map[string]any{"user": user}, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *client) SendMessage(ctx context.Context, cfg aiassistant.ServerConfig, sessionID, text string) (*aiassistant.MessageResponse, error) {
	var out aiassistant.MessageResponse
	path := fmt.Sprintf("/v1/%s/sessions/%s/messages", cfg.Harness, sessionID)
	if err := c.post(ctx, cfg, path, map[string]string{"text": text}, &out); err != nil {
		return nil, err
	}
	if out.Thinking == nil {
		out.Thinking = []string{}
	}
	return &out, nil
}

func (c *client) GetSession(ctx context.Context, cfg aiassistant.ServerConfig, sessionID string) (string, []aiassistant.ConversationMessage, error) {
	var out struct {
		Status   string                            `json:"status"`
		Messages []aiassistant.ConversationMessage `json:"messages"`
	}
	path := fmt.Sprintf("/v1/%s/sessions/%s", cfg.Harness, sessionID)
	if err := c.do(ctx, cfg, http.MethodGet, path, nil, &out); err != nil {
		return "", nil, err
	}
	msgs := make([]aiassistant.ConversationMessage, 0, len(out.Messages))
	for _, m := range out.Messages {
		if m.Role != "user" {
			m.Role = "assistant"
		}
		msgs = append(msgs, m)
	}
	return out.Status, msgs, nil
}

func (c *client) Device(ctx context.Context, cfg aiassistant.ServerConfig) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(cfg.URL, "/")+"/health", nil)
	if err != nil {
		return aiassistant.DeviceGPU, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return aiassistant.DeviceGPU, err
	}
	defer resp.Body.Close()
	// Con el motor caído /health da 503, pero el cuerpo igual dice el dispositivo.
	var out struct {
		Device string `json:"device"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return aiassistant.DeviceGPU, err
	}
	if out.Device == aiassistant.DeviceCPU {
		return aiassistant.DeviceCPU, nil
	}
	return aiassistant.DeviceGPU, nil
}

func (c *client) post(ctx context.Context, cfg aiassistant.ServerConfig, path string, body, out any) error {
	return c.do(ctx, cfg, http.MethodPost, path, body, out)
}

func (c *client) do(ctx context.Context, cfg aiassistant.ServerConfig, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(cfg.URL, "/")+path, reader)
	if err != nil {
		return &Error{Unreachable: true, Message: "URL inválida"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.Token)

	resp, err := c.http.Do(req)
	if err != nil {
		msg := "sin conexión"
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
			msg = "timeout"
		}
		return &Error{Unreachable: true, Message: msg}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if err := json.Unmarshal(data, out); err != nil {
			return &Error{Status: resp.StatusCode, Code: "invalid_response", Message: "respuesta ilegible"}
		}
		return nil
	}

	var apiErr struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &apiErr)
	e := &Error{Status: resp.StatusCode, Code: apiErr.Error.Code, Message: apiErr.Error.Message}
	// Sin cuerpo del servidor de IA, un 502/503/504 es de un proxy (el pod apagado);
	// y un 401 es la clave vencida o rotada. Las dos cosas son "no hay conexión".
	if resp.StatusCode == http.StatusUnauthorized || (e.Code == "" && resp.StatusCode >= 502 && resp.StatusCode <= 504) {
		e.Unreachable = true
		if e.Message == "" {
			e.Message = http.StatusText(resp.StatusCode)
		}
	}
	return e
}
