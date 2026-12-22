package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

func newPersonalRouteTestServer(t *testing.T) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"),
		[]byte(`<!DOCTYPE html><html><head></head><body><div id="app"></div></body></html>`), 0o600); err != nil {
		t.Fatal(err)
	}
	return Setup(t.TempDir(), dir)
}

func TestMCPRejectsNonPostMethods(t *testing.T) {
	h := newPersonalRouteTestServer(t)

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp status = %d, want 405", w.Code)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/mcp", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE /mcp status = %d, want 405", w.Code)
	}
}

func TestAttachmentRoutesRequireAuth(t *testing.T) {
	h := newPersonalRouteTestServer(t)

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/attachments", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/attachments without auth status = %d, want 401", w.Code)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/attachments/attachment.txt", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("DELETE /api/attachments/:filename without auth status = %d, want 401", w.Code)
	}
}
