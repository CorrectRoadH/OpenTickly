package monitoring

import "testing"

func TestRedactRequestPathHidesICalFeedToken(t *testing.T) {
	cases := map[string]string{
		"/api/v9/ical/workspace_user/abc123":                           "/api/v9/ical/workspace_user/[redacted]",
		"https://track.example.com/api/v9/ical/workspace_user/abc?x=1": "https://track.example.com/api/v9/ical/workspace_user/[redacted]?x=1",
		"feed failed for /api/v9/ical/workspace_user/abc123":           "feed failed for /api/v9/ical/workspace_user/[redacted]",
		"/api/v9/ical/workspace_user/":                                 "/api/v9/ical/workspace_user/",
		"/api/v9/workspaces/1/ical/toggle":                             "/api/v9/workspaces/1/ical/toggle",
		"/api/v9/me/time_entries":                                      "/api/v9/me/time_entries",
	}
	for value, expected := range cases {
		if got := RedactRequestPath(value); got != expected {
			t.Fatalf("RedactRequestPath(%q) = %q, want %q", value, got, expected)
		}
	}
}
