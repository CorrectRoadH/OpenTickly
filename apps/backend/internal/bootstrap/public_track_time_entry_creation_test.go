package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

const trackTimeEntryCreationPath = "/api/v9/time_entries"

func webAppTimeEntry(fields map[string]any) map[string]any {
	entry := map[string]any{
		"created_with":     "Snowball",
		"pid":              nil,
		"tid":              nil,
		"description":      "Test",
		"tags":             []string{"code"},
		"billable":         false,
		"duration":         -1798586751,
		"groupBy":          "",
		"start":            "2026-12-29T23:25:50.000Z",
		"project_color":    "#2da608",
		"project_name":     "toggl-cli",
		"project_billable": false,
		"task_name":        nil,
		"at":               "2026-12-29T23:25:50.574Z",
		"event_metadata":   map[string]any{"origin_feature": "timer_play_button"},
	}
	for name, value := range fields {
		entry[name] = value
	}
	return entry
}

func countTimeEntries(t *testing.T, app *App, workspaceID int64) int {
	t.Helper()
	var count int
	if err := app.Platform.Database.Pool().QueryRow(context.Background(),
		"select count(*) from tracking_time_entries where workspace_id = $1", workspaceID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestPostTimeEntriesUsesTheWorkspaceInTheBody(t *testing.T) {
	app := newAuditSecurityApp(t)
	user := registerAuditUser(t, app)
	created := performAuthorizedJSONRequest(t, app, http.MethodPost,
		fmt.Sprintf("/api/v9/organizations/%d/workspaces", user.OrganizationID), auditTestPayload{"Second"}, user.Authorization)
	if created.Code != http.StatusOK {
		t.Fatalf("create workspace: %d %s", created.Code, created.Body)
	}
	var second struct {
		ID int64 `json:"id"`
	}
	mustDecodeJSON(t, created.Body.Bytes(), &second)

	for _, test := range []struct {
		name        string
		fields      map[string]any
		workspaceID int64
	}{
		{"home wid", map[string]any{"wid": user.WorkspaceID}, user.WorkspaceID},
		{"other wid", map[string]any{"wid": second.ID}, second.ID},
		{"other workspace_id", map[string]any{"workspace_id": second.ID}, second.ID},
		{"workspace_id wins", map[string]any{"workspace_id": second.ID, "wid": user.WorkspaceID}, second.ID},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := performAuthorizedJSONRequest(t, app, http.MethodPost,
				trackTimeEntryCreationPath+"?meta=true", webAppTimeEntry(test.fields), user.Authorization)
			if response.Code != http.StatusOK {
				t.Fatalf("create entry: %d %s", response.Code, response.Body)
			}
			var entry struct {
				WorkspaceID int64    `json:"workspace_id"`
				Description string   `json:"description"`
				Tags        []string `json:"tags"`
				Duration    int      `json:"duration"`
			}
			mustDecodeJSON(t, response.Body.Bytes(), &entry)
			if entry.WorkspaceID != test.workspaceID || entry.Description != "Test" ||
				len(entry.Tags) != 1 || entry.Tags[0] != "code" || entry.Duration >= 0 {
				t.Fatalf("unexpected entry %+v", entry)
			}
			var auditedWorkspaceID int64
			awaitAuditRecord(t, app, user.ID, "POST "+trackTimeEntryCreationPath)
			if err := app.Platform.Database.Pool().QueryRow(context.Background(),
				"select workspace_id from governance_audit_logs where user_id = $1 and action = $2 order by id desc limit 1",
				user.ID, "POST "+trackTimeEntryCreationPath).Scan(&auditedWorkspaceID); err != nil {
				t.Fatal(err)
			}
			if auditedWorkspaceID != test.workspaceID {
				t.Fatalf("audited workspace %d, want %d", auditedWorkspaceID, test.workspaceID)
			}
		})
	}
}

func TestPostTimeEntriesRejectsUnusableRequests(t *testing.T) {
	app := newAuditSecurityApp(t)
	user, stranger := registerAuditUser(t, app), registerAuditUser(t, app)
	for _, test := range []struct {
		name          string
		fields        map[string]any
		authorization string
		status        int
	}{
		{"missing workspace", nil, user.Authorization, http.StatusBadRequest},
		{"malformed workspace", map[string]any{"wid": "one"}, user.Authorization, http.StatusBadRequest},
		{"inaccessible workspace", map[string]any{"wid": stranger.WorkspaceID}, user.Authorization, http.StatusForbidden},
		{"no credentials", map[string]any{"wid": user.WorkspaceID}, "", http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := performAuthorizedJSONRequest(t, app, http.MethodPost,
				trackTimeEntryCreationPath, webAppTimeEntry(test.fields), test.authorization)
			if response.Code != test.status {
				t.Fatalf("status %d, want %d: %s", response.Code, test.status, response.Body)
			}
		})
	}
	if count := countTimeEntries(t, app, user.WorkspaceID) + countTimeEntries(t, app, stranger.WorkspaceID); count != 0 {
		t.Fatalf("rejected requests created %d entries", count)
	}
}
