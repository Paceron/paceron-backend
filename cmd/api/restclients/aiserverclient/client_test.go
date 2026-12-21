package aiserverclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/aiassistant"
)

func cfgFor(url string) aiassistant.ServerConfig {
	return aiassistant.ServerConfig{URL: url + "/", Token: "tok", Harness: "rag"}
}

func TestCreateSessionMandaUsuarioYToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/rag/sessions", r.URL.Path)
		assert.Equal(t, "Bearer tok", r.Header.Get("Authorization"))
		var body map[string]aiassistant.SessionUser
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, aiassistant.SessionUser{Name: "Ciro", Roles: []string{"trainer"}}, body["user"])
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"s1","status":"open"}`))
	}))
	defer srv.Close()

	id, err := New(nil).CreateSession(context.Background(), cfgFor(srv.URL), aiassistant.SessionUser{Name: "Ciro", Roles: []string{"trainer"}})
	require.NoError(t, err)
	assert.Equal(t, "s1", id)
}

func TestSendMessageDevuelveTextoYThinking(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/rag/sessions/s1/messages", r.URL.Path)
		_, _ = w.Write([]byte(`{"status":"answered","text":"hola","thinking":["busco"]}`))
	}))
	defer srv.Close()

	out, err := New(nil).SendMessage(context.Background(), cfgFor(srv.URL), "s1", "hola")
	require.NoError(t, err)
	assert.Equal(t, &aiassistant.MessageResponse{Status: "answered", Text: "hola", Thinking: []string{"busco"}}, out)
}

func TestSendMessageSinThinkingDevuelveListaVacia(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"answered","text":"hola"}`))
	}))
	defer srv.Close()

	out, err := New(nil).SendMessage(context.Background(), cfgFor(srv.URL), "s1", "hola")
	require.NoError(t, err)
	assert.Equal(t, []string{}, out.Thinking)
}

func TestErroresDelServidorDeIA(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		unreachable bool
		code        string
	}{
		{"error propio", 409, `{"error":{"code":"session_closed","message":"cerrada"}}`, false, "session_closed"},
		{"motor caído", 503, `{"error":{"code":"engine_unavailable","message":"x"}}`, false, "engine_unavailable"},
		{"proxy sin cuerpo", 502, `bad gateway`, true, ""},
		{"clave vencida", 401, `{"error":{"code":"unauthorized","message":"Token inválido"}}`, true, "unauthorized"},
		{"respuesta ilegible", 200, `no es json`, false, "invalid_response"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			_, err := New(nil).SendMessage(context.Background(), cfgFor(srv.URL), "s1", "hola")
			var e *Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, tc.unreachable, e.Unreachable)
			assert.Equal(t, tc.code, e.Code)
			assert.NotEmpty(t, e.Error())
		})
	}
}

func TestSinConexionEsInalcanzable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	_, err := New(nil).CreateSession(context.Background(), cfgFor(url), aiassistant.SessionUser{})
	var e *Error
	require.ErrorAs(t, err, &e)
	assert.True(t, e.Unreachable)
	assert.Contains(t, e.Error(), "inalcanzable")
}

func TestTimeoutEsInalcanzable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()

	_, err := New(&http.Client{Timeout: 20 * time.Millisecond}).SendMessage(context.Background(), cfgFor(srv.URL), "s1", "x")
	var e *Error
	require.ErrorAs(t, err, &e)
	assert.True(t, e.Unreachable)
	assert.Equal(t, "timeout", e.Message)
}

func TestURLInvalida(t *testing.T) {
	_, err := New(nil).SendMessage(context.Background(), aiassistant.ServerConfig{URL: "://mal", Harness: "rag"}, "s1", "x")
	var e *Error
	require.ErrorAs(t, err, &e)
	assert.True(t, e.Unreachable)
}

func TestGetSessionDevuelveMensajesConThinking(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/rag/sessions/s1", r.URL.Path)
		_, _ = w.Write([]byte(`{"id":"s1","status":"open","messages":[
			{"role":"user","text":"hola"},
			{"role":"tool","text":"Hola, ¿en qué te ayudo?","thinking":["saludo"]}]}`))
	}))
	defer srv.Close()

	status, msgs, err := New(nil).GetSession(context.Background(), cfgFor(srv.URL), "s1")
	require.NoError(t, err)
	assert.Equal(t, "open", status)
	assert.Equal(t, []aiassistant.ConversationMessage{
		{Role: "user", Text: "hola"},
		{Role: "assistant", Text: "Hola, ¿en qué te ayudo?", Thinking: []string{"saludo"}},
	}, msgs)
}

func TestGetSessionPropagaErrores(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"session_not_found","message":"no"}}`))
	}))
	defer srv.Close()

	_, _, err := New(nil).GetSession(context.Background(), cfgFor(srv.URL), "s1")
	var e *Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "session_not_found", e.Code)
}

func healthServer(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func TestDeviceLeeElHealth(t *testing.T) {
	srv := healthServer(http.StatusOK, `{"status":"ok","engine":"llamacpp","device":"cpu"}`)
	defer srv.Close()
	got, err := New(nil).Device(context.Background(), cfgFor(srv.URL))
	require.NoError(t, err)
	assert.Equal(t, aiassistant.DeviceCPU, got)
}

func TestDeviceConElMotorCaidoIgualLeeElDispositivo(t *testing.T) {
	srv := healthServer(http.StatusServiceUnavailable, `{"status":"degraded","device":"cpu"}`)
	defer srv.Close()
	got, err := New(nil).Device(context.Background(), cfgFor(srv.URL))
	require.NoError(t, err)
	assert.Equal(t, aiassistant.DeviceCPU, got)
}

func TestDeviceDesconocidoEsGPU(t *testing.T) {
	srv := healthServer(http.StatusOK, `{"status":"ok"}`)
	defer srv.Close()
	got, err := New(nil).Device(context.Background(), cfgFor(srv.URL))
	require.NoError(t, err)
	assert.Equal(t, aiassistant.DeviceGPU, got)
}

func TestDeviceSinConexionDaErrorYGPU(t *testing.T) {
	srv := healthServer(http.StatusOK, "{}")
	srv.Close()
	got, err := New(nil).Device(context.Background(), cfgFor(srv.URL))
	assert.Error(t, err)
	assert.Equal(t, aiassistant.DeviceGPU, got)
}
