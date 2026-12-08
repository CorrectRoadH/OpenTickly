package httpapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"

	"github.com/labstack/echo/v5"
)

func TestEmbeddedStaticCacheHeaders(t *testing.T) {
	const html = "<!doctype html><title>OpenTickly</title>"
	server := echo.New()
	registerStaticWebRoutes(server, fstest.MapFS{
		"index.html":             {Data: []byte(html)},
		"favicon.svg":            {Data: []byte("<svg/>")},
		"assets/app-CfwMlcfo.js": {Data: []byte("console.log('OpenTickly')")},
		"assets/logo.svg":        {Data: []byte("<svg/>")},
	})
	for _, test := range []struct {
		path         string
		cacheControl string
	}{
		{path: "/", cacheControl: "no-cache"},
		{path: "/index.html", cacheControl: "no-cache"},
		{path: "/timer", cacheControl: "no-cache"},
		{path: "/favicon.svg", cacheControl: "no-cache"},
		{path: "/assets/app-CfwMlcfo.js", cacheControl: "public, max-age=31536000, immutable"},
		{path: "/assets/logo.svg", cacheControl: "no-cache"},
	} {
		t.Run(test.path, func(t *testing.T) {
			t.Parallel()
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			request.Header.Set("If-Modified-Since", time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC).Format(http.TimeFormat))
			server.ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Body.Len() == 0 {
				t.Fatalf("initial GET returned %d with body %q", response.Code, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != test.cacheControl {
				t.Errorf("Cache-Control = %q, want %q", got, test.cacheControl)
			}
			if got := response.Header().Get("Last-Modified"); got != "" {
				t.Errorf("Last-Modified = %q for a file without a modification time", got)
			}
			etag := response.Header().Get("ETag")
			if len(etag) <= 2 || !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
				t.Fatalf("ETag = %q, want a strong entity tag", etag)
			}

			for _, method := range []string{http.MethodGet, http.MethodHead} {
				response := httptest.NewRecorder()
				request := httptest.NewRequest(method, test.path, nil)
				request.Header.Set("If-None-Match", etag)
				server.ServeHTTP(response, request)
				if response.Code != http.StatusNotModified || response.Body.Len() != 0 {
					t.Errorf("conditional %s returned %d with body %q", method, response.Code, response.Body.String())
				}
				if got := response.Header().Get("ETag"); got != etag {
					t.Errorf("conditional %s ETag = %q, want %q", method, got, etag)
				}
				if got := response.Header().Get("Cache-Control"); got != test.cacheControl {
					t.Errorf("conditional %s Cache-Control = %q, want %q", method, got, test.cacheControl)
				}
			}
		})
	}
}

func TestEmbeddedHTMLRevalidatesTheServedRepresentation(t *testing.T) {
	const html = `<script type="application/json" id="opentickly-telemetry">{}</script>`
	files := fstest.MapFS{"index.html": {Data: []byte(html)}}
	serve := func(release, etag string) *httptest.ResponseRecorder {
		server := echo.New()
		registerStaticWebRoutes(server, BrowserTelemetryFiles(files, webapi.BrowserSentryConfig{Release: release}))
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/timer", nil)
		request.Header.Set("If-None-Match", etag)
		server.ServeHTTP(response, request)
		return response
	}

	first := serve("build-1", "")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" {
		t.Fatalf("first build returned %d with ETag %q", first.Code, etag)
	}
	if replica := serve("build-1", etag); replica.Code != http.StatusNotModified {
		t.Errorf("identical representation returned %d", replica.Code)
	}
	if next := serve("build-2", etag); next.Code != http.StatusOK || next.Header().Get("ETag") == etag || !strings.Contains(next.Body.String(), "build-2") {
		t.Errorf("updated representation returned %d with ETag %q and body %q", next.Code, next.Header().Get("ETag"), next.Body.String())
	}
}

func TestEmbeddedWebManifestIsServedAsManifestJSON(t *testing.T) {
	server := echo.New()
	registerStaticWebRoutes(server, fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html>")},
		"manifest.webmanifest": {Data: []byte(`{"name":"OpenTickly"}`)},
	})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("GET /manifest.webmanifest returned %d", response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "application/manifest+json" {
		t.Errorf("Content-Type = %q, want %q", got, "application/manifest+json")
	}
}
