package application

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestImportedCSVPreferenceCombinations(t *testing.T) {
	for _, date := range []string{"11/23/2026", "23-11-2026", "11-23-2026", "2026-11-23", "23/11/2026", "23.11.2026"} {
		for _, clock := range [][2]string{{"14:37:55", "15:25:01"}, {"2:37:55pm", "03:25:01 PM"}} {
			for _, duration := range []string{"47:06 min", "0:47:06", "0.79 h"} {
				for _, headers := range [][3]string{{"User", "Start date", "Duration"}, {"Member", "Date", "Logged time"}} {
					t.Run(strings.Join([]string{date, clock[0], duration, headers[0]}, "_"), func(t *testing.T) {
						content := fmt.Sprintf("%s,Email,Description,%s,Start time,End date,End time,%s\nAlex,alex@example.com,Work,%s,%s,%s,%s,%s\n", headers[0], headers[1], headers[2], date, clock[0], date, clock[1], duration)
						if headers[0] == "Member" {
							content = strings.Replace(content, ",End date", "", 1)
							content = strings.Replace(content, ","+date+","+clock[1], ","+clock[1], 1)
						}
						assertImportedTiming(t, content, "2026-11-23T14:37:55Z", "2026-11-23T15:25:01Z", 2826)
						content = fmt.Sprintf("%s,Email,Description,%s,Start time,%s\nAlex,alex@example.com,Work,%s,%s,%s\n", headers[0], headers[1], headers[2], date, clock[0], duration)
						if duration == "0.79 h" {
							assertImportedTiming(t, content, "2026-11-23T14:37:55Z", "2026-11-23T15:25:19Z", 2844)
						} else {
							assertImportedTiming(t, content, "2026-11-23T14:37:55Z", "2026-11-23T15:25:01Z", 2826)
						}
					})
				}
			}
		}
	}
}

func TestImportedCSVDateOrderAndClockBoundaries(t *testing.T) {
	const header = "User,Email,Description,Start date,Start time,End date,End time,Duration\n"
	const monthFirst = "Alex,alex@example.com,Work,05-06-2026,12:00 am,05-07-2026,12:00PM,36.00 h\n"
	const dayFirst = "Alex,alex@example.com,Work,06-05-2026,00:00,07-05-2026,12:00,36:00:00\n"
	const endDateEvidence = "Alex,alex@example.com,Work,05/06/2026,12:00 am,05/13/2026,,19992:44 min\n"
	assertImportedTiming(t, header+monthFirst, "2026-05-06T00:00:00Z", "2026-05-07T12:00:00Z", 129600)
	assertImportedTiming(t, header+strings.Replace(monthFirst, "36.00 h", "36.01", 1), "2026-05-06T00:00:00Z", "2026-05-07T12:00:00Z", 129600)
	assertImportedTiming(t, header+dayFirst, "2026-05-06T00:00:00Z", "2026-05-07T12:00:00Z", 129600)
	assertImportedTiming(t, header+endDateEvidence, "2026-05-06T00:00:00Z", "2026-05-19T21:12:44Z", 1199564)
	for _, test := range []struct{ name, rows, message string }{
		{"conflicting elapsed durations", monthFirst + dayFirst, "mixed"},
		{"mixed delimiters", strings.Replace(monthFirst, "05-07-2026", "05/07/2026", 1), "mixed"},
		{"mixed date shapes", strings.Replace(monthFirst, "05-07-2026", "2026-05-07", 1), "mixed"},
		{"ambiguous with identical dates", strings.ReplaceAll(monthFirst, "05-07-2026", "05-06-2026"), `"05-06-2026"`},
		{"duration outside decimal precision", strings.Replace(monthFirst, "36.00 h", "36.02 h", 1), "ambiguous"},
		{"duration outside one second", strings.Replace(dayFirst, "36:00:00", "36:00:02", 1), "ambiguous"},
		{"invalid 12-hour clock", strings.Replace(monthFirst, "12:00 am", "00:00 am", 1), "invalid time"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := parseImportedTimeEntriesCSV([]byte(header + test.rows))
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("expected %q, got %v", test.message, err)
			}
		})
	}
}

func assertImportedTiming(t *testing.T, content, wantStart, wantEnd string, wantDuration int) {
	t.Helper()
	entries, err := parseImportedTimeEntriesCSV([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries.Items) != 1 {
		t.Fatalf("expected one entry, got %d", len(entries.Items))
	}
	start, end, seconds := entries.Items[0].Timing("UTC")
	if start.Format(time.RFC3339) != wantStart || end.Format(time.RFC3339) != wantEnd || seconds != wantDuration {
		t.Fatalf("got %s to %s (%d seconds), want %s to %s (%d seconds)", start, end, seconds, wantStart, wantEnd, wantDuration)
	}
}
