package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	oauthhttp "opentoggl/backend/apps/backend/internal/oauthserver/transport/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v5"
)

type siteURLQuery struct {
	failures []error
	calls    int
}

func (q *siteURLQuery) QueryRow(context.Context, string, ...any) pgx.Row {
	q.calls++
	return q
}

func (q *siteURLQuery) Scan(dest ...any) error {
	if q.calls <= len(q.failures) {
		return q.failures[q.calls-1]
	}
	*dest[0].(*string) = oauthTestSite
	return nil
}

func TestDiscoverySiteRead(t *testing.T) {
	shutdown := &pgconn.PgError{Code: "57P01"}
	starting := &pgconn.PgError{Code: "57P03"}
	for _, tc := range []struct {
		name          string
		failures      []error
		status, calls int
	}{
		{"healthy", nil, 200, 1},
		{"restart", []error{shutdown, starting}, 200, 3},
		{"listener down", []error{syscall.ECONNREFUSED}, 200, 2},
		{"still down", []error{starting, starting, starting}, 503, 3},
		{"not configured", []error{pgx.ErrNoRows}, 503, 1},
		{"permission denied", []error{&pgconn.PgError{Code: "42501", Message: "private details"}}, 503, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pool := &siteURLQuery{failures: tc.failures}
				service := application.NewService(application.Config{SiteURL: &siteURLReaderFromDB{pool: pool}})
				server := echo.New()
				oauthhttp.NewHandler(service, nil).Register(server)
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil)
				server.ServeHTTP(rec, req)
				if rec.Code != tc.status || pool.calls != tc.calls {
					t.Fatalf("status=%d reads=%d body=%s", rec.Code, pool.calls, rec.Body)
				}
				if tc.status == 200 && !strings.Contains(rec.Body.String(), oauthTestSite+"/mcp") {
					t.Fatalf("missing resource: %s", rec.Body)
				}
				if strings.Contains(rec.Body.String(), "private details") {
					t.Fatal("database error exposed")
				}
			})
		})
	}
}

func TestSiteReadStopsOnCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pool := &siteURLQuery{failures: []error{syscall.ECONNREFUSED}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		reader := &siteURLReaderFromDB{pool: pool}
		if site := reader.ReadSiteURL(ctx); site != "" || pool.calls != 1 || ctx.Err() == nil {
			t.Fatalf("site=%q reads=%d err=%v", site, pool.calls, ctx.Err())
		}
	})
}
