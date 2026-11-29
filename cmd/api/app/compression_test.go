package app

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newGzipTestRouter(handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(GzipMiddleware())
	router.Any("/test", handler)
	return router
}

func largeJSONBody() []byte {
	return []byte(`{"items":[` + strings.Repeat(`{"id":1,"name":"runner"},`, 80) + `{}]}`)
}

func decodeGzipBody(t *testing.T, body io.Reader) []byte {
	t.Helper()
	reader, err := gzip.NewReader(body)
	require.NoError(t, err)
	defer reader.Close()

	decoded, err := io.ReadAll(reader)
	require.NoError(t, err)
	return decoded
}

func varyValues(header http.Header) []string {
	var values []string
	for _, raw := range header.Values("Vary") {
		for _, part := range strings.Split(raw, ",") {
			values = append(values, strings.TrimSpace(part))
		}
	}
	return values
}

func TestGzipMiddleware_CompressesLargeJSON(t *testing.T) {
	body := largeJSONBody()
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", body)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
	assert.Empty(t, w.Header().Get("Content-Length"))
	assert.Contains(t, varyValues(w.Header()), "Accept-Encoding")
	assert.Less(t, w.Body.Len(), len(body), "el body comprimido debe ocupar menos bytes")
	assert.Equal(t, body, decodeGzipBody(t, w.Body))
}

func TestGzipMiddleware_PreservesSmallJSON(t *testing.T) {
	body := []byte(`{"ok":true}`)
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", body)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, w.Header().Get("Content-Encoding"))
	assert.Equal(t, body, w.Body.Bytes())
	assert.Contains(t, varyValues(w.Header()), "Accept-Encoding")
}

func TestGzipMiddleware_PreservesStatus(t *testing.T) {
	body := largeJSONBody()
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusCreated, "application/json", body)
	})

	req := httptest.NewRequest(http.MethodPost, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
	assert.Equal(t, body, decodeGzipBody(t, w.Body))
}

func TestGzipMiddleware_WithoutAcceptEncodingPassesThrough(t *testing.T) {
	body := largeJSONBody()
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", body)
	})

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))

	assert.Empty(t, w.Header().Get("Content-Encoding"))
	assert.Equal(t, body, w.Body.Bytes())
	// Vary se agrega igual: un cache no debe servir esta respuesta a un
	// cliente que sí negocia gzip.
	assert.Contains(t, varyValues(w.Header()), "Accept-Encoding")
}

func TestGzipMiddleware_RejectsGzipQZero(t *testing.T) {
	body := largeJSONBody()
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", body)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip;q=0, identity")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Empty(t, w.Header().Get("Content-Encoding"))
	assert.Equal(t, body, w.Body.Bytes())
}

func TestGzipMiddleware_RespectsExistingContentEncoding(t *testing.T) {
	body := largeJSONBody()
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Encoding", "br")
		c.Data(http.StatusOK, "application/json", body)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, "br", w.Header().Get("Content-Encoding"))
	assert.Equal(t, body, w.Body.Bytes(), "no debe re-comprimir un body ya codificado")
}

func TestGzipMiddleware_SkipsBinaryContentTypes(t *testing.T) {
	body := bytes.Repeat([]byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0xff}, 600)
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusOK, "image/png", body)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Empty(t, w.Header().Get("Content-Encoding"))
	assert.Equal(t, body, w.Body.Bytes())
}

func TestGzipMiddleware_StreamsMultipleWrites(t *testing.T) {
	first := bytes.Repeat([]byte("a"), gzipMinSize/2)
	second := bytes.Repeat([]byte("b"), gzipMinSize)
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write(first)
		_, _ = c.Writer.WriteString(string(second))
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
	assert.Equal(t, append(append([]byte{}, first...), second...), decodeGzipBody(t, w.Body))
}

func TestGzipMiddleware_FlushStreamsRemainingBytes(t *testing.T) {
	first := bytes.Repeat([]byte("x"), gzipMinSize*2)
	second := bytes.Repeat([]byte("y"), gzipMinSize)
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "text/plain")
		_, _ = c.Writer.Write(first)
		c.Writer.Flush()
		_, _ = c.Writer.Write(second)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
	assert.Equal(t, append(append([]byte{}, first...), second...), decodeGzipBody(t, w.Body))
}

func TestGzipMiddleware_FlushBeforeThresholdKeepsBufferedBytes(t *testing.T) {
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "text/plain")
		_, _ = c.Writer.Write([]byte("hello"))
		c.Writer.Flush()
		_, _ = c.Writer.WriteString(" world")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, "hello world", w.Body.String())
	assert.Empty(t, w.Header().Get("Content-Encoding"))
}

func TestGzipMiddleware_LateWriteHeaderKeepsStatusAfterBufferedBody(t *testing.T) {
	body := []byte(`{"ok":true}`)
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Writer.WriteHeader(http.StatusCreated)
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write(body)
		// Body chico: sigue bufferizado, pero el status ya quedó fijado.
		c.Writer.WriteHeader(http.StatusInternalServerError)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, body, w.Body.Bytes())
}

func TestGzipMiddleware_AppendsVaryWithoutDuplicates(t *testing.T) {
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Header("Vary", "Origin")
		c.Data(http.StatusOK, "application/json", []byte(`{"ok":true}`))
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	values := varyValues(w.Header())
	assert.Contains(t, values, "Origin")
	assert.Equal(t, 1, countValue(values, "Accept-Encoding"))
}

func TestGzipMiddleware_SkipsRangeRequests(t *testing.T) {
	body := largeJSONBody()
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusPartialContent, "application/json", body)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Range", "bytes=0-99")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Empty(t, w.Header().Get("Content-Encoding"))
	assert.Equal(t, body, w.Body.Bytes())
}

func TestGzipMiddleware_SkipsUpgradeRequests(t *testing.T) {
	body := largeJSONBody()
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", body)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Empty(t, w.Header().Get("Content-Encoding"))
	assert.Equal(t, body, w.Body.Bytes())
}

func TestGzipMiddleware_SkipsHeadRequests(t *testing.T) {
	body := largeJSONBody()
	router := newGzipTestRouter(func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", body)
	})

	req := httptest.NewRequest(http.MethodHead, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Empty(t, w.Header().Get("Content-Encoding"))
}

func TestGzipMiddleware_PanicBeforeThresholdStillReturns500(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(GzipMiddleware())
	router.GET("/panic", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(`{"ok":true}`))
		panic("boom")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestGzipMiddleware_PanicAfterHeadersKeepsSentStatus(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(GzipMiddleware())

	body := largeJSONBody()
	router.GET("/panic", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write(body)
		panic("boom")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Ya se mandaron bytes: el status quedó fijado en 200 y gin.Recovery no
	// puede reescribirlo. El stream gzip se cierra para no dejar basura.
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, body, decodeGzipBody(t, w.Body))
}

func TestGzipResponseWriter_StatusSizeWritten(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	writer := &gzipResponseWriter{
		ResponseWriter: ctx.Writer,
		status:         http.StatusOK,
		minSize:        gzipMinSize,
	}

	assert.Equal(t, http.StatusOK, writer.Status())
	assert.Zero(t, writer.Size())
	assert.False(t, writer.Written())

	writer.WriteHeader(http.StatusCreated)
	assert.Equal(t, http.StatusCreated, writer.Status())
	writer.Header().Set("Content-Type", "application/json")

	_, _ = writer.WriteString("ok")
	// El body chico queda bufferizado: todavía no salió nada al cliente.
	assert.False(t, writer.Written())
	assert.Equal(t, 2, writer.Size())

	writer.Flush()
	assert.True(t, writer.Written())
	assert.Equal(t, "ok", recorder.Body.String())

	// Después de mandar headers, otro WriteHeader se ignora.
	writer.WriteHeader(http.StatusInternalServerError)
	assert.Equal(t, http.StatusCreated, writer.Status())
}

func TestGzipResponseWriter_MayCompress(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		contentType string
		headers     map[string]string
		want        bool
	}{
		{name: "json grande", status: http.StatusOK, contentType: "application/json", want: true},
		{name: "sin content type", status: http.StatusOK, want: false},
		{name: "204", status: http.StatusNoContent, contentType: "application/json", want: false},
		{name: "304", status: http.StatusNotModified, contentType: "application/json", want: false},
		{name: "206", status: http.StatusPartialContent, contentType: "application/json", want: false},
		{name: "101", status: http.StatusSwitchingProtocols, contentType: "application/json", want: false},
		{name: "ya codificado", status: http.StatusOK, contentType: "application/json", headers: map[string]string{"Content-Encoding": "br"}, want: false},
		{name: "identity se puede comprimir", status: http.StatusOK, contentType: "application/json", headers: map[string]string{"Content-Encoding": "identity"}, want: true},
		{name: "no-transform", status: http.StatusOK, contentType: "application/json", headers: map[string]string{"Cache-Control": "public, no-transform"}, want: false},
		{name: "binario", status: http.StatusOK, contentType: "image/png", want: false},
		{name: "content length chico", status: http.StatusOK, contentType: "application/json", headers: map[string]string{"Content-Length": "10"}, want: false},
		{name: "content length grande", status: http.StatusOK, contentType: "application/json", headers: map[string]string{"Content-Length": "2048"}, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			writer := &gzipResponseWriter{
				ResponseWriter: ctx.Writer,
				status:         tc.status,
				minSize:        gzipMinSize,
			}
			if tc.contentType != "" {
				writer.Header().Set("Content-Type", tc.contentType)
			}
			for key, value := range tc.headers {
				writer.Header().Set(key, value)
			}

			assert.Equal(t, tc.want, writer.mayCompress())
		})
	}
}

func TestAcceptsGzip(t *testing.T) {
	cases := []struct {
		header string
		want   bool
	}{
		{"", false},
		{"gzip", true},
		{"GZIP", true},
		{"gzip, deflate, br", true},
		{"br, gzip", true},
		{"gzip;q=0", false},
		{"gzip;q=0.0", false},
		{"gzip;q=0.5", true},
		{"gzip;q=1", true},
		{"gzip;q=1.5", false},
		{"gzip;q=2", false},
		{"gzip;q=-0.5", false},
		{"gzip;q=NaN", false},
		{"gzip;q=Inf", false},
		{"gzip;q=abc", false},
		{"gzip;q", false},
		{"gzip;q=", false},
		{"*", true},
		{"*;q=0", false},
		{"*;q=2", false},
		{"*;q", false},
		{"br", false},
		{"gzip;q=0, *", false},
	}

	for _, tc := range cases {
		t.Run(tc.header, func(t *testing.T) {
			assert.Equal(t, tc.want, acceptsGzip(tc.header))
		})
	}
}

func TestIsCompressibleContentType(t *testing.T) {
	cases := []struct {
		contentType string
		want        bool
	}{
		{"application/json", true},
		{"application/json; charset=utf-8", true},
		{"application/problem+json", true},
		{"text/html", true},
		{"text/plain; charset=utf-8", true},
		{"image/svg+xml", true},
		{"application/javascript", true},
		{"image/png", false},
		{"application/octet-stream", false},
		{"", false},
	}

	for _, tc := range cases {
		t.Run(tc.contentType, func(t *testing.T) {
			assert.Equal(t, tc.want, isCompressibleContentType(tc.contentType))
		})
	}
}

func countValue(values []string, value string) int {
	count := 0
	for _, candidate := range values {
		if strings.EqualFold(candidate, value) {
			count++
		}
	}
	return count
}
