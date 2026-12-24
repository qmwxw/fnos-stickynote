package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func gzipTestEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Gzip(gzip.DefaultCompression))
	r.GET("/assets/app.js", func(c *gin.Context) {
		body := strings.Repeat("console.log('stickynote');\n", 200)
		c.Header("Content-Type", "text/javascript; charset=utf-8")
		c.Header("Content-Length", "5400")
		_, _ = c.Writer.WriteString(body)
	})
	r.HEAD("/assets/app.js", func(c *gin.Context) {
		c.Header("Content-Type", "text/javascript; charset=utf-8")
		c.Header("Content-Length", "5400")
		c.Status(http.StatusOK)
	})
	r.GET("/assets/tiny.json", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		c.Header("Content-Length", "11")
		_, _ = c.Writer.WriteString(`{"ok":true}`)
	})
	r.GET("/assets/range.js", func(c *gin.Context) {
		c.Header("Content-Type", "text/javascript")
		c.Header("Content-Range", "bytes 0-4/5400")
		c.Status(http.StatusPartialContent)
		_, _ = c.Writer.WriteString("hello")
	})
	r.GET("/assets/cached.js", func(c *gin.Context) {
		c.Header("Content-Type", "text/javascript")
		c.Header("Cache-Control", "no-cache")
		c.Header("ETag", `"abc"`)
		c.Status(http.StatusNotModified)
	})
	r.GET("/assets/preencoded.js", func(c *gin.Context) {
		c.Header("Content-Type", "text/javascript")
		c.Header("Content-Encoding", "br")
		_, _ = c.Writer.WriteString(strings.Repeat("x", 2000))
	})
	r.GET("/assets/logo.png", func(c *gin.Context) {
		c.Header("Content-Type", "image/png")
		_, _ = c.Writer.Write([]byte(strings.Repeat("p", 2000)))
	})
	r.GET("/api/backup/download/1", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.WriteString(strings.Repeat(`{"a":1}`, 200))
	})
	r.GET("/api/data", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.WriteString(`{"notes":[` + strings.Repeat(`{"id":1},`, 100) + `{}]}`)
	})
	return r
}

func performGzipReq(r http.Handler, method, path, acceptEncoding string, extra map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func gunzipBody(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	gr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatalf("gzip body not readable: %v", err)
	}
	defer gr.Close()
	b, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("gzip read failed: %v", err)
	}
	return string(b)
}

func TestGzipGETCompressesAndSetsVary(t *testing.T) {
	r := gzipTestEngine()
	w := performGzipReq(r, http.MethodGet, "/assets/app.js", "gzip, br", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if got := w.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q", got)
	}
	if got := w.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q", got)
	}
	if cl := w.Header().Get("Content-Length"); cl != "" {
		t.Fatalf("compressed response must not keep original Content-Length, got %q", cl)
	}
	body := gunzipBody(t, w)
	if want := strings.Repeat("console.log('stickynote');\n", 200); body != want {
		t.Fatalf("decompressed body mismatch len=%d want=%d", len(body), len(want))
	}
}

func TestGzipHEADDoesNotCompressAndHasValidLength(t *testing.T) {
	r := gzipTestEngine()
	w := performGzipReq(r, http.MethodHead, "/assets/app.js", "gzip, br", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("HEAD must not declare Content-Encoding: %q", w.Header().Get("Content-Encoding"))
	}
	if w.Header().Get("Content-Length") != "5400" {
		t.Fatalf("HEAD Content-Length = %q, want 5400", w.Header().Get("Content-Length"))
	}
	if w.Body.Len() != 0 {
		t.Fatalf("HEAD body len = %d", w.Body.Len())
	}
	if got := w.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("HEAD Vary = %q", got)
	}
}

func TestGzipNegotiationWithoutGzipStillVaries(t *testing.T) {
	r := gzipTestEngine()
	for name, ae := range map[string]string{
		"br-only":     "br",
		"gzip-q-zero": "gzip;q=0, identity;q=1",
		"empty":       "",
	} {
		t.Run(name, func(t *testing.T) {
			w := performGzipReq(r, http.MethodGet, "/assets/app.js", ae, nil)
			if w.Header().Get("Content-Encoding") != "" {
				t.Fatalf("unexpected Content-Encoding %q", w.Header().Get("Content-Encoding"))
			}
			if w.Header().Get("Content-Length") != "5400" {
				t.Fatalf("Content-Length = %q", w.Header().Get("Content-Length"))
			}
			if !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
				t.Fatalf("Vary = %q", w.Header().Get("Vary"))
			}
			if w.Body.Len() != 5400 {
				t.Fatalf("body len = %d", w.Body.Len())
			}
		})
	}
	w := performGzipReq(r, http.MethodGet, "/assets/app.js", "gzip;q=0.5", nil)
	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("q=0.5 should still accept gzip, got %q", w.Header().Get("Content-Encoding"))
	}
}

func TestGzipSkipsRangeAnd304(t *testing.T) {
	r := gzipTestEngine()
	w := performGzipReq(r, http.MethodGet, "/assets/range.js", "gzip", map[string]string{"Range": "bytes=0-4"})
	if w.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d", w.Code)
	}
	if w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("range response must stay uncompressed")
	}
	if w.Header().Get("Content-Range") != "bytes 0-4/5400" {
		t.Fatalf("Content-Range = %q", w.Header().Get("Content-Range"))
	}
	if w.Body.String() != "hello" {
		t.Fatalf("range body = %q", w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("range response Vary = %q", w.Header().Get("Vary"))
	}

	w304 := performGzipReq(r, http.MethodGet, "/assets/cached.js", "gzip", map[string]string{"If-None-Match": `"abc"`})
	if w304.Code != http.StatusNotModified {
		t.Fatalf("304 status = %d", w304.Code)
	}
	if w304.Body.Len() != 0 || w304.Header().Get("Content-Encoding") != "" {
		t.Fatalf("304 must not have body/encoding: body=%d enc=%q", w304.Body.Len(), w304.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(w304.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("304 Vary = %q", w304.Header().Get("Vary"))
	}
}

func TestGzipSkipsPreencodedBinaryTinyAndExcluded(t *testing.T) {
	r := gzipTestEngine()
	wPre := performGzipReq(r, http.MethodGet, "/assets/preencoded.js", "gzip", nil)
	if wPre.Header().Get("Content-Encoding") != "br" {
		t.Fatalf("pre-encoded response changed: %q", wPre.Header().Get("Content-Encoding"))
	}
	wPng := performGzipReq(r, http.MethodGet, "/assets/logo.png", "gzip", nil)
	if wPng.Header().Get("Content-Encoding") != "" {
		t.Fatalf("png must not be gzipped")
	}
	wTiny := performGzipReq(r, http.MethodGet, "/assets/tiny.json", "gzip", nil)
	if wTiny.Header().Get("Content-Encoding") != "" || wTiny.Body.String() != `{"ok":true}` {
		t.Fatalf("tiny response should stay identity: enc=%q body=%q", wTiny.Header().Get("Content-Encoding"), wTiny.Body.String())
	}
	wBackup := performGzipReq(r, http.MethodGet, "/api/backup/download/1", "gzip", nil)
	if wBackup.Header().Get("Content-Encoding") != "" {
		t.Fatalf("excluded backup path must not be gzipped")
	}
	wJSON := performGzipReq(r, http.MethodGet, "/api/data", "gzip", nil)
	if wJSON.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("JSON API should gzip, got %q", wJSON.Header().Get("Content-Encoding"))
	}
	if !strings.HasPrefix(gunzipBody(t, wJSON), `{"notes":[`) {
		t.Fatalf("JSON gzip body corrupt")
	}
}
