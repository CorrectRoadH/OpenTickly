package monitoring

import "testing"

func TestRedactRequestPathHidesICalFeedToken(t *testing.T) {
	cases := map[string]string{
		"/api/v9/ical/workspace_user/abc123": "/api/v9/ical/workspace_user/[redacted]",
		"/api/v9/ical/workspace_user/":       "/api/v9/ical/workspace_user/",
		"/api/v9/workspaces/1/ical/toggle":   "/api/v9/workspaces/1/ical/toggle",
		"/api/v9/me/time_entries":            "/api/v9/me/time_entries",
	}
	for path, expected := range cases {
		if got := RedactRequestPath(path); got != expected {
			t.Fatalf("RedactRequestPath(%q) = %q, want %q", path, got, expected)
		}
	}
}
