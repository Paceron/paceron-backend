package app

import (
	"context"
	"net"
	"net/http"
	"time"
)

const (
	// Valores conservadores: alcanzan para requests normales. ReadTimeout es
	// un tope amplio (5m): cubre un upload móvil lento de hasta 10 MB
	// (MaxBodySize) completo y, a la vez, acota un drip-feed indefinido del
	// body. WriteTimeout queda en 0: el upgrade WebSocket y las respuestas
	// grandes necesitan conexiones sin deadline de escritura.
	serverReadHeaderTimeout = 10 * time.Second
	serverReadTimeout       = 5 * time.Minute
	serverIdleTimeout       = 120 * time.Second
)

// newHTTPServer centraliza la configuración del servidor HTTP. El baseCtx se
// propaga como contexto raíz de cada request (BaseContext), así una
// cancelación del proceso llega a los handlers sin tocar su firma.
func newHTTPServer(addr string, handler http.Handler, baseCtx context.Context) *http.Server {
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: serverReadHeaderTimeout,
		ReadTimeout:       serverReadTimeout,
		IdleTimeout:       serverIdleTimeout,
	}
	if baseCtx != nil {
		server.BaseContext = func(net.Listener) context.Context { return baseCtx }
	}
	return server
}
