package publicapi

import (
	"strings"
	"testing"
	"time"

	trackingapplication "opentoggl/backend/apps/backend/internal/tracking/application"

	"github.com/samber/lo"
)

func TestRenderICalendarWritesStoppedEntriesAsEvents(t *testing.T) {
	start := time.Date(2026, 12, 14, 9, 0, 0, 0, time.FixedZone("CET", 3600))
	stop := start.Add(90 * time.Minute)
	updated := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	entries := []trackingapplication.TimeEntryView{
		{
			ID: 7, Description: "Review; plan, write\\ship\nnext", Start: start, Stop: &stop, UpdatedAt: updated,
			ProjectName: lo.ToPtr("Website"), ClientName: lo.ToPtr("Acme"), TagNames: []string{"a", "b"}, Billable: true,
		},
		{ID: 8, Start: start, Stop: &stop, UpdatedAt: updated, ProjectName: lo.ToPtr("Only project")},
		{ID: 9, Start: start, Stop: &stop, UpdatedAt: updated},
		{ID: 10, Description: "running", Start: start, UpdatedAt: updated},
		{ID: 11, Description: "deleted", Start: start, Stop: &stop, UpdatedAt: updated, DeletedAt: &updated},
	}

	calendar := renderICalendar(entries)

	for _, line := range []string{
		"BEGIN:VCALENDAR\r\n",
		"UID:time-entry-7@opentickly\r\n",
		"DTSTART:20261214T080000Z\r\n",
		"DTEND:20261214T093000Z\r\n",
		"DTSTAMP:20261214T120000Z\r\n",
		`SUMMARY:Review\; plan\, write\\ship\nnext` + "\r\n",
		`DESCRIPTION:Project: Website\nClient: Acme\nTags: a\, b\nBillable` + "\r\n",
		"SUMMARY:Only project\r\n",
		"SUMMARY:(no description)\r\n",
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(calendar, line) {
			t.Fatalf("calendar is missing %q:\n%s", line, calendar)
		}
	}
	if strings.Count(calendar, "BEGIN:VEVENT") != 3 {
		t.Fatalf("expected 3 events (running and deleted entries skipped):\n%s", calendar)
	}
}

func TestFoldICalLineKeepsLinesWithin75OctetsAndRunesWhole(t *testing.T) {
	line := "SUMMARY:" + strings.Repeat("é", 100)
	folded := foldICalLine(line)

	parts := strings.Split(folded, "\r\n")
	if len(parts) < 2 {
		t.Fatalf("expected the line to fold, got %q", folded)
	}
	for index, part := range parts {
		if len(part) > icalMaxLineOctets {
			t.Fatalf("part %d has %d octets", index, len(part))
		}
		if index > 0 && !strings.HasPrefix(part, " ") {
			t.Fatalf("continuation part %d does not start with a space", index)
		}
	}
	if unfolded := strings.ReplaceAll(folded, "\r\n ", ""); unfolded != line {
		t.Fatalf("unfolding does not restore the line")
	}
}
