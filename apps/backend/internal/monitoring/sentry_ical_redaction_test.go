package monitoring

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"
)

// TestSentryErrorEventsRedactICalFeedToken checks the final send boundary:
// the feed token must not reach Sentry, whether or not something already
// filled event.Request before the middleware's processor ran.
func TestSentryErrorEventsRedactICalFeedToken(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for name, prefill := range map[string]bool{"request filled by middleware": false, "request already filled": true} {
		t.Run(name, func(t *testing.T) {
			transport := &captureTransport{}
			client, err := sentry.NewClient(Options("https://public@example.com/1", "production", "api@test", transport))
			if err != nil {
				t.Fatal(err)
			}
			e := echo.New()
			e.Use(Middleware(client))
			e.GET("/api/v9/ical/workspace_user/:token", func(c *echo.Context) error {
				if prefill {
					hub := sentry.GetHubFromContext(c.Request().Context())
					hub.Scope().AddEventProcessor(func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
						event.Request = sentry.NewRequest(c.Request())
						return event
					})
				}
				return errors.New("feed failed for " + c.Request().URL.Path)
			})
			request := httptest.NewRequest("GET", "https://track.example.com/api/v9/ical/workspace_user/"+token, nil)
			e.ServeHTTP(httptest.NewRecorder(), request)
			client.Flush(time.Second)

			var sawError bool
			for _, event := range transport.events {
				payload, _ := json.Marshal(event)
				if strings.Contains(string(payload), token) {
					t.Fatalf("token leaked to Sentry: %s", payload)
				}
				if event.Type != "transaction" {
					sawError = true
					if event.Request == nil || !strings.HasSuffix(event.Request.URL, "/api/v9/ical/workspace_user/[redacted]") {
						t.Fatalf("expected redacted request url, got %+v", event.Request)
					}
				}
			}
			if !sawError {
				t.Fatal("expected an error event")
			}
		})
	}
}
