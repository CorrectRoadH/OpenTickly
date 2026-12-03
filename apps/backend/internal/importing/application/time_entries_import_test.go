package application

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseImportedDuration(t *testing.T) {
	for _, test := range []struct {
		input string
		want  int
	}{
		{"00:18:25", 1105},
		{"25:00:01", 90001},
		{"18:25 min", 1105},
		{"0:05 min", 5},
		{"90:00 min", 5400},
		{"45 sec", 45},
		{"0 sec", 0},
		{"1.5 h", 5400},
		{"11.76", 42336},
		{"0.00125", 5},
		{"2 h", 7200},
		{"0.0001 h", 0},
		{"0.00125 h", 5},
		{" 18:25 min ", 1105},
	} {
		t.Run(test.input, func(t *testing.T) {
			got, err := parseImportedDuration(test.input)
			if err != nil || got != test.want {
				t.Fatalf("parseImportedDuration(%q) = %d, %v; want %d", test.input, got, err, test.want)
			}
		})
	}
}

func TestParseImportedDurationRejectsInvalidValues(t *testing.T) {
	maxInt := strconv.Itoa(int(^uint(0) >> 1))
	for _, input := range []string{
		"", "18:25", "garbage", "-1:00:00", "00:60:00", "00:00:60",
		"18:60 min", "-1 sec", "+1 sec", "1.5 sec", "-1 h", "NaN h",
		"Inf h", "1e3 h", "1/2 h", "1.2.3 h", "1 h trailing", "11", "1e3", "-1.5",
		maxInt + ":00:00", maxInt + ":00 min", maxInt + " h", maxInt + "0 sec",
	} {
		t.Run(input, func(t *testing.T) {
			if got, err := parseImportedDuration(input); err == nil {
				t.Fatalf("accepted invalid duration %q as %d", input, got)
			}
		})
	}
}

func TestParseImportedTimeEntriesCSVIssue84Legacy(t *testing.T) {
	const content = `"User","Email","Client","Project","Task","Description","Billable","Start date","Start time","End date","End time","Duration","Tags"
"Andy","email@gmail.com","Customer Name","Project Name","","Update new/changed healthchecks","No","2026-08-21","19:21:21","2026-08-21","19:39:46","18:25 min","Maintenance"
`
	entries, err := parseImportedTimeEntriesCSV([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries.Items) != 1 {
		t.Fatalf("expected one entry, got %+v", entries)
	}
	if _, _, duration := entries.Items[0].Timing("UTC"); duration != 1105 {
		t.Fatalf("expected duration 1105, got %d", duration)
	}
	const noEnd = `User,Email,Description,Start date,Start time,Duration
Andy,email@gmail.com,No end,2026-08-21,19:21:21,bad duration`
	_, err = parseImportedTimeEntriesCSV([]byte(noEnd))
	if !errors.Is(err, ErrImportArchiveInvalid) || !strings.Contains(err.Error(), `Duration "bad duration"`) || !strings.Contains(err.Error(), "row 2") {
		t.Fatalf("expected invalid duration value and row number, got %v", err)
	}
}

func TestParseImportedTimeEntriesCSVIssue84DecimalHours(t *testing.T) {
	const content = "\ufeff" + `"User","Email","Client","Project","Task","Description","Billable","Start date","Start time","End date","End time","Duration","Tags"
"My user","my@email.com","ProjectName","Task name","","Description","No","2026-11-26","15:41:24","2026-11-27","03:26:44","11.76",""
`
	entries, err := parseImportedTimeEntriesCSV([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries.Items) != 1 {
		t.Fatalf("expected one entry, got %+v", entries)
	}
	if _, _, duration := entries.Items[0].Timing("UTC"); duration != 42320 {
		t.Fatalf("expected duration 42320, got %d", duration)
	}
}

func TestParseImportedTimeEntriesCSVIssue84Modern(t *testing.T) {
	const content = `Task,Description,Date,Start time,End time,Logged time,Project,Member,Email,Role,Client,Billable,Amount,Tags
,Customer work,2026-11-30,23:50:00,00:08:25,bad duration,Consulting,Alex,alex@example.com,,Customer,Yes,,Support
`
	entries, err := parseImportedTimeEntriesCSV([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries.Items) != 1 {
		t.Fatalf("expected one entry, got %+v", entries)
	}
	entry := entries.Items[0]
	start, stop, duration := entry.Timing("UTC")
	wantStart := time.Date(2026, time.November, 30, 23, 50, 0, 0, time.UTC)
	wantStop := time.Date(2026, time.December, 1, 0, 8, 25, 0, time.UTC)
	if !start.Equal(wantStart) || !stop.Equal(wantStop) || duration != 1105 {
		t.Fatalf("expected %s to %s (1105 seconds), got %s to %v (%d seconds)", wantStart, wantStop, start, stop, duration)
	}
	if entry.UserName != "Alex" || entry.TaskName != "" {
		t.Fatalf("expected Alex with no task, got %+v", entry)
	}
}

func TestParseImportedTimeEntriesCSVModernWithoutTaskColumn(t *testing.T) {
	const content = `Description,Date,Start time,Logged time,Member,Email
Customer work,2026-11-30,23:50:00,11.76,Alex,alex@example.com
`
	entries, err := parseImportedTimeEntriesCSV([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries.Items) != 1 {
		t.Fatalf("expected one entry, got %+v", entries)
	}
	entry := entries.Items[0]
	start, stop, duration := entry.Timing("UTC")
	wantStop := time.Date(2026, time.December, 1, 11, 35, 36, 0, time.UTC)
	if !stop.Equal(wantStop) || duration != 42336 || entry.TaskName != "" {
		t.Fatalf("expected %s to %s (42336 seconds) with no task, got stop %v, duration %d, task %q", start, wantStop, stop, duration, entry.TaskName)
	}
	for _, test := range []struct{ old, invalid, message string }{
		{"2026-11-30", "11/30/2026", `Date "11/30/2026"`},
		{"23:50:00", "23:60:00", `Start time "23:60:00"`},
		{"11.76", "bogus", `Logged time "bogus"`},
		{"11.76", "2147483648 sec", `Logged time "2147483648 sec"`},
	} {
		_, err := parseImportedTimeEntriesCSV([]byte(strings.Replace(content, test.old, test.invalid, 1)))
		if !errors.Is(err, ErrImportArchiveInvalid) || !strings.Contains(err.Error(), test.message) || !strings.Contains(err.Error(), "row 2") {
			t.Errorf("expected invalid %s at row 2, got %v", test.message, err)
		}
	}
}

func TestParseImportedTimeEntriesCSVZeroDurationWithoutEnd(t *testing.T) {
	const content = `User,Email,Description,Start date,Start time,End date,End time,Duration
Alex,alex@example.com,No end,2026-11-30,23:50:00,2026-11-30,,0 sec
`
	entries, err := parseImportedTimeEntriesCSV([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	start, stop, duration := entries.Items[0].Timing("UTC")
	if !stop.Equal(start) || duration != 0 {
		t.Fatalf("expected stop %s and zero duration, got stop %s and duration %d", start, stop, duration)
	}
}

func TestParseImportedTimeEntriesCSVUsesElapsedTimeAcrossDST(t *testing.T) {
	const content = `Description,Date,Start time,End time,Logged time,Member,Email
Night work,2026-03-07,23:30:00,03:30:00,,Alex,alex@example.com
`
	entries, err := parseImportedTimeEntriesCSV([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, duration := entries.Items[0].Timing("America/Los_Angeles"); duration != 10800 {
		t.Fatalf("expected 3 elapsed hours across the DST change, got %d seconds", duration)
	}
}
