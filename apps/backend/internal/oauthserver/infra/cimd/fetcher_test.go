package cimd

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
	"opentoggl/backend/apps/backend/internal/platform/safehttp"
)

const testClientID = "https://example.com/oauth/client.json"

// testFetcher dials every request to server while keeping the request URL
// (and so the TLS server name example.com, which httptest certificates cover).
func testFetcher(server *httptest.Server) *Fetcher {
	client := server.Client()
	transport := client.Transport.(*http.Transport)
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return NewFetcherWithClient(client)
}

func TestProductionFetcherRefusesInternalTargets(t *testing.T) {
	var reached bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer server.Close()
	fetcher := NewFetcher()
	for _, clientID := range []string{
		"https://127.0.0.1/client.json",
		"https://localhost/client.json",
		"https://[::1]/client.json",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.1/client.json",
		"https://192.168.1.1/client.json",
	} {
		_, err := fetcher.Fetch(context.Background(), clientID)
		if !errors.Is(err, safehttp.ErrForbiddenTarget) {
			t.Errorf("%s: err = %v, want ErrForbiddenTarget", clientID, err)
		}
	}
	for _, clientID := range []string{"http://example.com/client.json", "https://example.com:8443/client.json", "https://example.com/"} {
		if _, err := fetcher.Fetch(context.Background(), clientID); !errors.Is(err, domain.ErrInvalidClient) {
			t.Errorf("%s: err = %v, want ErrInvalidClient", clientID, err)
		}
	}
	if reached {
		t.Fatal("a refused target was contacted")
	}
}

func TestFetchValidatesResponse(t *testing.T) {
	const document = `{"client_id":"` + testClientID + `","client_name":"Example","redirect_uris":["http://127.0.0.1/cb"]}`
	cases := []struct {
		name     string
		handler  http.HandlerFunc
		wantErr  bool
		cacheFor time.Duration
	}{
		{"max-age", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			_, _ = w.Write([]byte(document))
		}, false, time.Hour},
		{"no-store", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte(document))
		}, false, 0},
		{"wrong content type", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(document))
		}, true, 0},
		{"too large", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"x":"` + strings.Repeat("a", documentLimit) + `"}`))
		}, true, 0},
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://example.com/other.json", http.StatusFound)
		}, true, 0},
		{"not found", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, true, 0},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewTLSServer(test.handler)
			defer server.Close()
			fetched, err := testFetcher(server).Fetch(context.Background(), testClientID)
			if test.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil || string(fetched.Body) != document || fetched.CacheFor != test.cacheFor {
				t.Fatalf("fetched = %q cache %v, err = %v", fetched.Body, fetched.CacheFor, err)
			}
		})
	}
}

func TestCacheLifetimeFromExpires(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	header := http.Header{"Expires": {now.Add(2 * time.Hour).Format(http.TimeFormat)}}
	if got := cacheLifetime(header, now); got != 2*time.Hour {
		t.Fatalf("cacheLifetime = %v", got)
	}
	if got := cacheLifetime(http.Header{}, now); got != 0 {
		t.Fatalf("no headers = %v", got)
	}
}
