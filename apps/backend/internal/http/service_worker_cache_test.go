package httpapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
)

func TestServiceWorkerScriptCannotBeCachedAcrossReleases(t *testing.T) {
	const script = "self.skipWaiting()"
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			server := echo.New()
			registerStaticWebRoutes(server, fstest.MapFS{"sw.js": {Data: []byte(script)}})
			response := httptest.NewRecorder()
			server.ServeHTTP(response, httptest.NewRequest(method, "/sw.js", nil))
			if response.Code != http.StatusOK || !strings.Contains(response.Header().Get("Content-Type"), "javascript") {
				t.Fatalf("script returned %d %q", response.Code, response.Header().Get("Content-Type"))
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if got := response.Header().Get("ETag"); got != "" {
				t.Fatalf("ETag = %q for a no-store response", got)
			}
			if method == http.MethodGet && response.Body.String() != script {
				t.Fatalf("unexpected script %q", response.Body.String())
			}
		})
	}
}
