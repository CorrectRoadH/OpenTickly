package httpapp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
)

func TestStaticFallbackLeavesOAuthBackendPathsToTheBackend(t *testing.T) {
	const html = "<!doctype html><title>OpenTickly</title>"
	server := echo.New()
	server.GET("/oauth/authorize", func(ctx *echo.Context) error { return ctx.String(http.StatusFound, "authorize") })
	server.POST("/oauth/token", func(ctx *echo.Context) error { return ctx.String(http.StatusOK, "token") })
	registerStaticWebRoutes(server, fstest.MapFS{"index.html": {Data: []byte(html)}})

	for _, test := range []struct {
		method string
		path   string
		status int
		body   string
	}{
		{http.MethodGet, "/oauth/consent", http.StatusOK, html},
		{http.MethodGet, "/oauth/authorize", http.StatusFound, "authorize"},
		{http.MethodPost, "/oauth/token", http.StatusOK, "token"},
		{http.MethodGet, "/oauth/token", 0, ""},
		{http.MethodGet, "/oauth/register", 0, ""},
		{http.MethodGet, "/oauth/revoke", 0, ""},
		{http.MethodGet, "/.well-known/oauth-authorization-server", 0, ""},
		{http.MethodGet, "/.well-known/oauth-protected-resource/mcp", 0, ""},
		{http.MethodGet, "/mcp", 0, ""},
		{http.MethodGet, "/timer", http.StatusOK, html},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			server.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if test.status == 0 {
				if response.Code == http.StatusOK || response.Body.String() == html {
					t.Fatalf("%s %s fell back to the SPA shell (%d)", test.method, test.path, response.Code)
				}
				return
			}
			if response.Code != test.status || response.Body.String() != test.body {
				t.Fatalf("%s %s = %d %q, want %d %q", test.method, test.path, response.Code, response.Body.String(), test.status, test.body)
			}
		})
	}
}
