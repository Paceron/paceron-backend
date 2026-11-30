package app

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPServer_ConservativeTimeouts(t *testing.T) {
	server := newHTTPServer(":8080", http.NewServeMux(), nil)

	assert.Equal(t, ":8080", server.Addr)
	assert.Equal(t, 10*time.Second, server.ReadHeaderTimeout)
	assert.Equal(t, 5*time.Minute, server.ReadTimeout, "ReadTimeout acota drip-feed y cubre uploads móviles lentos")
	assert.Equal(t, 120*time.Second, server.IdleTimeout)
	assert.Zero(t, server.WriteTimeout, "WriteTimeout debe quedar sin límite para WS y respuestas largas")
}

func TestHTTPServer_BaseContextPropagation(t *testing.T) {
	type contextKey struct{}

	baseCtx := context.WithValue(context.Background(), contextKey{}, "server-root")
	server := newHTTPServer("", http.NewServeMux(), baseCtx)

	require.NotNil(t, server.BaseContext)
	assert.Equal(t, baseCtx, server.BaseContext(nil))
}

func TestHTTPServer_RequestContextInheritsBaseContext(t *testing.T) {
	type contextKey struct{}

	baseCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	baseCtx = context.WithValue(baseCtx, contextKey{}, "from-base")

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Context().Value(contextKey{}) != "from-base" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := newHTTPServer(listener.Addr().String(), handler, baseCtx)
	go func() { _ = server.Serve(listener) }()
	defer func() { _ = server.Close() }()

	response, err := http.Get("http://" + listener.Addr().String())
	require.NoError(t, err)
	defer response.Body.Close()

	assert.Equal(t, http.StatusNoContent, response.StatusCode)
}

func TestHTTPServer_WithoutBaseContext(t *testing.T) {
	server := newHTTPServer("", http.NewServeMux(), nil)

	assert.Nil(t, server.BaseContext)
}
