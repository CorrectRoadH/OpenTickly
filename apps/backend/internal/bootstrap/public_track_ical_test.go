package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

type icalWorkspaceBody struct {
	IcalEnabled bool   `json:"ical_enabled"`
	IcalURL     string `json:"ical_url"`
}

// TestPublicTrackICalFeedLifecycle covers issue #203: a workspace user turns
// on the Toggl iCal feed, a calendar app reads it without credentials, and
// pause/reset make old links stop working.
func TestPublicTrackICalFeedLifecycle(t *testing.T) {
	database := pgtest.Open(t)
	app, err := NewApp(Config{
		ServiceName: "opentoggl-api",
		Server:      ServerConfig{ListenAddress: ":0"},
		Database:    DatabaseConfig{PrimaryDSN: database.ConnString()},
		Redis:       RedisConfig{Address: "redis://127.0.0.1:6379/0"},
	})
	if err != nil {
		t.Fatalf("NewApp returned error: %v", err)
	}
	t.Cleanup(app.Platform.Database.Close)

	ownerEmail := uniqueTestEmail("ical-owner")
	workspaceID := registerICalTestUser(t, app, ownerEmail)
	owner := basicAuthorization(ownerEmail, "secret1")
	workspacePath := "/api/v9/workspaces/" + intToString(workspaceID)

	if body := getICalWorkspace(t, app, workspacePath, owner); body.IcalEnabled || body.IcalURL != "" {
		t.Fatalf("expected feed off by default, got %+v", body)
	}

	now := time.Now().UTC().Truncate(time.Second)
	createICalTestEntry(t, app, workspacePath, owner, "Calendar entry", now.Add(-2*time.Hour))
	createICalTestEntry(t, app, workspacePath, owner, "Old entry", now.AddDate(0, 0, -20))

	feedURL := postICalAction(t, app, workspacePath+"/ical/toggle", owner)
	if feedURL == "" {
		t.Fatal("expected toggle on to return the feed url")
	}
	if body := getICalWorkspace(t, app, workspacePath, owner); !body.IcalEnabled || body.IcalURL != feedURL {
		t.Fatalf("expected workspace to expose the enabled feed %q, got %+v", feedURL, body)
	}

	feed := getICalFeed(t, app, feedURL)
	if feed.Code != http.StatusOK {
		t.Fatalf("expected feed status 200, got %d body=%s", feed.Code, feed.Body.String())
	}
	if contentType := feed.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/calendar") {
		t.Fatalf("expected text/calendar, got %q", contentType)
	}
	if body := feed.Body.String(); !strings.Contains(body, "SUMMARY:Calendar entry") || strings.Contains(body, "Old entry") {
		t.Fatalf("expected only entries of the last 14 days, got:\n%s", body)
	}

	strangerEmail := uniqueTestEmail("ical-stranger")
	registerICalTestUser(t, app, strangerEmail)
	stranger := basicAuthorization(strangerEmail, "secret1")
	if response := performAuthorizedJSONRequest(t, app, http.MethodPost, workspacePath+"/ical/reset", nil, stranger); response.Code != http.StatusForbidden {
		t.Fatalf("expected stranger reset to be forbidden, got %d body=%s", response.Code, response.Body.String())
	}

	resetURL := postICalAction(t, app, workspacePath+"/ical/reset", owner)
	if resetURL == "" || resetURL == feedURL {
		t.Fatalf("expected reset to return a new url, got %q", resetURL)
	}
	if response := getICalFeed(t, app, feedURL); response.Code != http.StatusNotFound {
		t.Fatalf("expected old feed url to be gone, got %d", response.Code)
	}
	if response := getICalFeed(t, app, resetURL); response.Code != http.StatusOK {
		t.Fatalf("expected new feed url to work, got %d body=%s", response.Code, response.Body.String())
	}

	if paused := postICalAction(t, app, workspacePath+"/ical/toggle", owner); paused != "" {
		t.Fatalf("expected pause to return an empty url, got %q", paused)
	}
	if response := getICalFeed(t, app, resetURL); response.Code != http.StatusNotFound {
		t.Fatalf("expected paused feed to be gone, got %d", response.Code)
	}
	if response := getICalFeed(t, app, "/api/v9/ical/workspace_user/"+strings.Repeat("0", 64)); response.Code != http.StatusNotFound {
		t.Fatalf("expected unknown token to be not found, got %d", response.Code)
	}
}

func registerICalTestUser(t *testing.T, app *App, email string) int64 {
	t.Helper()
	register := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register", map[string]any{
		"email": email, "fullname": "iCal User", "password": "secret1",
	}, "")
	if register.Code != http.StatusCreated {
		t.Fatalf("expected register status 201, got %d body=%s", register.Code, register.Body.String())
	}
	var body struct {
		CurrentWorkspaceID *int64 `json:"current_workspace_id"`
	}
	mustDecodeJSON(t, register.Body.Bytes(), &body)
	return *body.CurrentWorkspaceID
}

func createICalTestEntry(t *testing.T, app *App, workspacePath, authorization, description string, start time.Time) {
	t.Helper()
	response := performAuthorizedJSONRequest(t, app, http.MethodPost, workspacePath+"/time_entries", map[string]any{
		"created_with": "ical-test",
		"description":  description,
		"duration":     3600,
		"start":        start.Format(time.RFC3339),
		"stop":         start.Add(time.Hour).Format(time.RFC3339),
	}, authorization)
	if response.Code != http.StatusOK {
		t.Fatalf("expected time entry create 200, got %d body=%s", response.Code, response.Body.String())
	}
}

func getICalWorkspace(t *testing.T, app *App, workspacePath, authorization string) icalWorkspaceBody {
	t.Helper()
	response := performAuthorizedJSONRequest(t, app, http.MethodGet, workspacePath, nil, authorization)
	if response.Code != http.StatusOK {
		t.Fatalf("expected workspace 200, got %d body=%s", response.Code, response.Body.String())
	}
	var body icalWorkspaceBody
	mustDecodeJSON(t, response.Body.Bytes(), &body)
	return body
}

func postICalAction(t *testing.T, app *App, path, authorization string) string {
	t.Helper()
	response := performAuthorizedJSONRequest(t, app, http.MethodPost, path, nil, authorization)
	if response.Code != http.StatusOK {
		t.Fatalf("expected %s 200, got %d body=%s", path, response.Code, response.Body.String())
	}
	var feedURL string
	mustDecodeJSON(t, response.Body.Bytes(), &feedURL)
	return feedURL
}

// getICalFeed fetches a feed the way a calendar app does: no credentials.
func getICalFeed(t *testing.T, app *App, feedURL string) *httptest.ResponseRecorder {
	t.Helper()
	parsed, err := url.Parse(feedURL)
	if err != nil {
		t.Fatalf("parse feed url %q: %v", feedURL, err)
	}
	request := httptest.NewRequest(http.MethodGet, parsed.Path, nil)
	recorder := httptest.NewRecorder()
	app.HTTP.ServeHTTP(recorder, request)
	return recorder
}
