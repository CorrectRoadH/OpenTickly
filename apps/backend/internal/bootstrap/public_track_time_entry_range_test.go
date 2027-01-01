package bootstrap

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
)

func TestTimeEntryListsAreNewestFirstAndMatchTogglDateBounds(t *testing.T) {
	app := newAuditSecurityApp(t)
	user := registerAuditUser(t, app)
	for _, start := range []string{
		"2026-12-22T23:59:59Z", "2026-12-23T00:00:00Z", "2026-12-28T23:59:59Z",
		"2026-12-29T00:00:00Z", "2026-12-29T12:00:00Z",
	} {
		response := performAuthorizedJSONRequest(t, app, http.MethodPost,
			fmt.Sprintf("/api/v9/workspaces/%d/time_entries", user.WorkspaceID), map[string]any{
				"created_with": "test", "description": start, "duration": 60,
				"start": start, "workspace_id": user.WorkspaceID,
			}, user.Authorization)
		if response.Code != http.StatusOK {
			t.Fatalf("create %s: %d %s", start, response.Code, response.Body)
		}
	}

	for query, want := range map[string][]string{
		"start_date=2026-12-23&end_date=2026-12-29":                     {"2026-12-29T00:00:00Z", "2026-12-28T23:59:59Z", "2026-12-23T00:00:00Z"},
		"start_date=2026-12-29&end_date=2026-12-29":                     {"2026-12-29T00:00:00Z"},
		"start_date=2026-12-23T00:00:00Z&end_date=2026-12-29T00:00:00Z": {"2026-12-29T00:00:00Z", "2026-12-28T23:59:59Z", "2026-12-23T00:00:00Z"},
		"start_date=2026-12-29T00:00:00Z&end_date=2026-12-29T12:00:00Z": {"2026-12-29T12:00:00Z", "2026-12-29T00:00:00Z"},
		"start_date=2026-12-29&end_date=2026-12-29T23:59:59.999999Z":    {"2026-12-29T12:00:00Z", "2026-12-29T00:00:00Z"},
		"start_date=2026-12-29&end_date=2026-12-30":                     {"2026-12-29T12:00:00Z", "2026-12-29T00:00:00Z"},
		"before=2026-12-23":                                             {"2026-12-23T00:00:00Z", "2026-12-22T23:59:59Z"},
		"before=2026-12-23T00:00:00Z":                                   {"2026-12-23T00:00:00Z", "2026-12-22T23:59:59Z"},
		"before=2026-12-22T23:59:59Z":                                   {"2026-12-22T23:59:59Z"},
	} {
		response := performAuthorizedJSONRequest(t, app, http.MethodGet, "/api/v9/me/time_entries?"+query, nil, user.Authorization)
		var entries []struct {
			Description string `json:"description"`
		}
		mustDecodeJSON(t, response.Body.Bytes(), &entries)
		got := make([]string, 0, len(entries))
		for _, entry := range entries {
			got = append(got, entry.Description)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", query, got, want)
		}
	}
}
