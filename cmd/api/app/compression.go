package app

import (
	"compress/gzip"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

const (
	// gzipMinSize es el umbral por debajo del cual no vale la pena comprimir:
	// el overhead del stream gzip supera el ahorro en respuestas chicas
	// (errores, ACKs, DTOs mínimos).
	gzipMinSize = 1024

	// gzipContentEncoding es el único coding que negocia este middleware.
	gzipContentEncoding = "gzip"
)

// gzipWriterPool reutiliza los *gzip.Writer entre requests. Crear uno por
// respuesta asigna buffers internos (~32 KB) que terminan en GC.
var gzipWriterPool = sync.Pool{
	New: func() any { return gzip.NewWriter(io.Discard) },
}

// GzipMiddleware comprime respuestas comprimibles cuando el cliente acepta
// gzip. Nunca cambia el body lógico: el cliente descomprime y obtiene el
// mismo payload. Solo actúa sobre JSON/texto y deja pasar binarios, streams,
// upgrades y respuestas que ya vienen codificadas.
//
// El writer mantiene las primeras gzipMinSize-1 bytes en memoria para no
// comprimir errores chicos; al superar el umbral empieza a streamear gzip y
// no vuelve a bufferizar.
func GzipMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request == nil || shouldSkipCompression(c.Request) {
			c.Next()
			return
		}

		// Vary va siempre: la representación puede diferir según Accept-Encoding
		// aunque este cliente en particular no acepte gzip.
		addVary(c.Writer.Header(), "Accept-Encoding")

		if !acceptsGzip(c.Request.Header.Get("Accept-Encoding")) {
			c.Next()
			return
		}

		writer := &gzipResponseWriter{
			ResponseWriter: c.Writer,
			status:         http.StatusOK,
			minSize:        gzipMinSize,
		}
		c.Writer = writer

		defer func() {
			if r := recover(); r != nil {
				// Si el handler paniquea antes de mandar headers, se descarta lo
				// bufferizado para que gin.Recovery pueda escribir su 500. Si ya
				// se mandaron bytes, se cierra el stream y se descartan las
				// escrituras posteriores: no se puede reescribir el status.
				writer.abandon()
				panic(r)
			}
			writer.finalize()
		}()

		c.Next()
	}
}

func shouldSkipCompression(r *http.Request) bool {
	switch r.Method {
	case http.MethodHead, http.MethodOptions:
		return true
	}
	if r.Header.Get("Upgrade") != "" || strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") {
		return true
	}
	// Un Range se refiere a la representación original: comprimir rompería
	// la semántica de offsets del cliente.
	if r.Header.Get("Range") != "" {
		return true
	}
	return false
}

// acceptsGzip parsea Accept-Encoding respetando q-values y el comodín. Un
// `gzip;q=0` explícito gana sobre `*`.
func acceptsGzip(header string) bool {
	explicitGzip := false
	gzipAllowed := false
	wildcardAllowed := false

	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		fields := strings.Split(part, ";")
		token := strings.ToLower(strings.TrimSpace(fields[0]))
		if token != gzipContentEncoding && token != "*" {
			continue
		}

		allowed := true
		for _, param := range fields[1:] {
			key, value, hasValue := strings.Cut(strings.TrimSpace(param), "=")
			if !strings.EqualFold(strings.TrimSpace(key), "q") {
				continue
			}
			if !hasValue {
				allowed = false
				continue
			}
			q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || math.IsNaN(q) || q <= 0 || q > 1 {
				allowed = false
			}
		}

		switch token {
		case gzipContentEncoding:
			explicitGzip = true
			gzipAllowed = allowed
		case "*":
			wildcardAllowed = allowed
		}
	}

	if explicitGzip {
		return gzipAllowed
	}
	return wildcardAllowed
}

func isCompressibleContentType(contentType string) bool {
	if contentType == "" {
		return false
	}

	base := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if strings.HasPrefix(base, "text/") {
		return true
	}
	switch base {
	case "application/json", "application/javascript", "application/xml",
		"application/xhtml+xml", "application/x-ndjson", "image/svg+xml":
		return true
	}
	return strings.HasSuffix(base, "+json") || strings.HasSuffix(base, "+xml")
}

func addVary(header http.Header, value string) {
	for _, existing := range header.Values("Vary") {
		for _, part := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(part), value) {
				return
			}
		}
	}
	header.Add("Vary", value)
}

type gzipResponseWriter struct {
	gin.ResponseWriter

	status       int
	minSize      int
	size         int
	buffer       []byte
	gz           *gzip.Writer
	decided      bool
	compress     bool
	headerSent   bool
	discardWrite bool
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	// Una vez aceptado body (aunque siga bufferizado), el status quedó fijado:
	// gin permite cambiarlo hasta el primer Write, no después.
	if w.headerSent || w.size > 0 {
		return
	}
	if code > 0 {
		w.status = code
	}
}

// WriteHeaderNow no fuerza el flush: el middleware necesita seguir
// bufferizando para decidir si comprime. El header real se manda al escribir
// el primer byte o al finalizar el handler.
func (w *gzipResponseWriter) WriteHeaderNow() {
	if w.decided {
		w.flushHeader()
	}
}

func (w *gzipResponseWriter) Write(data []byte) (int, error) {
	if w.discardWrite || len(data) == 0 {
		return len(data), nil
	}

	if !w.decided {
		if !w.mayCompress() {
			w.decidePlain()
		} else if len(w.buffer)+len(data) < w.minSize {
			w.buffer = append(w.buffer, data...)
			w.size += len(data)
			return len(data), nil
		} else {
			w.decideCompress()
		}
	}

	if w.compress {
		if len(w.buffer) > 0 {
			if _, err := w.gz.Write(w.buffer); err != nil {
				return 0, err
			}
			w.buffer = nil
		}
		if _, err := w.gz.Write(data); err != nil {
			return 0, err
		}
		w.size += len(data)
		return len(data), nil
	}

	w.flushHeader()
	n, err := w.ResponseWriter.Write(data)
	w.size += n
	return n, err
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *gzipResponseWriter) Flush() {
	if w.discardWrite {
		return
	}
	if !w.decided {
		// Si todavía no se decidió, el body acumulado es menor al umbral (un
		// Write que lo cruzara ya habría comprimido). Un flush explícito
		// implica streaming: se manda plano.
		w.decidePlain()
	}
	w.flushHeader()
	if w.compress && w.gz != nil {
		if len(w.buffer) > 0 {
			_, _ = w.gz.Write(w.buffer)
			w.buffer = nil
		}
		_ = w.gz.Flush()
	} else if len(w.buffer) > 0 {
		_, _ = w.ResponseWriter.Write(w.buffer)
		w.buffer = nil
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *gzipResponseWriter) Status() int { return w.status }

func (w *gzipResponseWriter) Size() int { return w.size }

func (w *gzipResponseWriter) Written() bool { return w.headerSent }

func (w *gzipResponseWriter) mayCompress() bool {
	if w.status < http.StatusOK || w.status == http.StatusNoContent ||
		w.status == http.StatusNotModified || w.status == http.StatusPartialContent ||
		w.status == http.StatusSwitchingProtocols {
		return false
	}

	header := w.Header()
	if encoding := strings.TrimSpace(header.Get("Content-Encoding")); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return false
	}
	if strings.Contains(strings.ToLower(header.Get("Cache-Control")), "no-transform") {
		return false
	}
	if !isCompressibleContentType(header.Get("Content-Type")) {
		return false
	}
	if rawLength := header.Get("Content-Length"); rawLength != "" {
		length, err := strconv.Atoi(rawLength)
		if err == nil && length < w.minSize {
			return false
		}
	}
	return true
}

func (w *gzipResponseWriter) decidePlain() {
	w.decided = true
}

func (w *gzipResponseWriter) decideCompress() {
	w.decided = true
	w.compress = true
	w.gz = gzipWriterPool.Get().(*gzip.Writer)
	w.gz.Reset(w.ResponseWriter)
	w.flushHeader()
}

func (w *gzipResponseWriter) flushHeader() {
	if w.headerSent {
		return
	}
	header := w.ResponseWriter.Header()
	addVary(header, "Accept-Encoding")
	if w.compress {
		header.Set("Content-Encoding", gzipContentEncoding)
		header.Del("Content-Length")
	}
	w.ResponseWriter.WriteHeader(w.status)
	w.headerSent = true
}

func (w *gzipResponseWriter) finalize() {
	if w.discardWrite {
		return
	}

	if !w.decided {
		// Mismo argumento que en Flush: si sigue sin decidir, lo bufferizado
		// no llegó al umbral.
		w.decidePlain()
	}

	if w.compress {
		if len(w.buffer) > 0 {
			_, _ = w.gz.Write(w.buffer)
			w.buffer = nil
		}
		_ = w.gz.Close()
		gzipWriterPool.Put(w.gz)
		w.gz = nil
		return
	}

	w.flushHeader()
	if len(w.buffer) > 0 {
		_, _ = w.ResponseWriter.Write(w.buffer)
		w.buffer = nil
	}
}

func (w *gzipResponseWriter) abandon() {
	w.buffer = nil
	if w.headerSent {
		if w.compress && w.gz != nil {
			_ = w.gz.Close()
			gzipWriterPool.Put(w.gz)
			w.gz = nil
		}
		w.discardWrite = true
		return
	}
	w.size = 0
	w.decided = true
	w.compress = false
}
