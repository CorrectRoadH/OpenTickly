package publicapi

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	trackingapplication "opentoggl/backend/apps/backend/internal/tracking/application"
)

const (
	icalDateTimeLayout = "20060102T150405Z"
	icalMaxLineOctets  = 75
)

/*
renderICalendar writes stopped time entries as an RFC 5545 VCALENDAR. Running
and deleted entries are skipped: a calendar event needs a fixed end. Each
event UID is stable per time entry, so calendar apps update edited entries in
place instead of duplicating them.
*/
func renderICalendar(entries []trackingapplication.TimeEntryView) string {
	var builder strings.Builder
	writeLine := func(line string) {
		builder.WriteString(foldICalLine(line))
		builder.WriteString("\r\n")
	}

	writeLine("BEGIN:VCALENDAR")
	writeLine("VERSION:2.0")
	writeLine("PRODID:-//OpenTickly//Time Entries//EN")
	writeLine("CALSCALE:GREGORIAN")
	writeLine("METHOD:PUBLISH")
	writeLine("X-WR-CALNAME:OpenTickly")
	writeLine("REFRESH-INTERVAL;VALUE=DURATION:PT1H")
	writeLine("X-PUBLISHED-TTL:PT1H")
	for _, entry := range entries {
		if entry.Stop == nil || entry.DeletedAt != nil {
			continue
		}
		writeLine("BEGIN:VEVENT")
		writeLine(fmt.Sprintf("UID:time-entry-%d@opentickly", entry.ID))
		writeLine("DTSTAMP:" + formatICalTime(entry.UpdatedAt))
		writeLine("LAST-MODIFIED:" + formatICalTime(entry.UpdatedAt))
		writeLine("DTSTART:" + formatICalTime(entry.Start))
		writeLine("DTEND:" + formatICalTime(*entry.Stop))
		writeLine("SUMMARY:" + escapeICalText(icalEventSummary(entry)))
		if details := icalEventDescription(entry); details != "" {
			writeLine("DESCRIPTION:" + escapeICalText(details))
		}
		writeLine("TRANSP:TRANSPARENT")
		writeLine("END:VEVENT")
	}
	writeLine("END:VCALENDAR")
	return builder.String()
}

func icalEventSummary(entry trackingapplication.TimeEntryView) string {
	if description := strings.TrimSpace(entry.Description); description != "" {
		return description
	}
	if entry.ProjectName != nil && strings.TrimSpace(*entry.ProjectName) != "" {
		return *entry.ProjectName
	}
	return "(no description)"
}

func icalEventDescription(entry trackingapplication.TimeEntryView) string {
	lines := make([]string, 0, 5)
	appendNamed := func(label string, value *string) {
		if value != nil && strings.TrimSpace(*value) != "" {
			lines = append(lines, label+": "+*value)
		}
	}
	appendNamed("Project", entry.ProjectName)
	appendNamed("Task", entry.TaskName)
	appendNamed("Client", entry.ClientName)
	if len(entry.TagNames) > 0 {
		lines = append(lines, "Tags: "+strings.Join(entry.TagNames, ", "))
	}
	if entry.Billable {
		lines = append(lines, "Billable")
	}
	return strings.Join(lines, "\n")
}

func formatICalTime(value time.Time) string {
	return value.UTC().Format(icalDateTimeLayout)
}

// escapeICalText escapes a TEXT value (RFC 5545 section 3.3.11).
func escapeICalText(value string) string {
	return strings.NewReplacer(
		`\`, `\\`,
		";", `\;`,
		",", `\,`,
		"\r\n", `\n`,
		"\n", `\n`,
		"\r", `\n`,
	).Replace(value)
}

// foldICalLine splits a content line into 75-octet lines (RFC 5545 section
// 3.1) without cutting a UTF-8 character. Continuation lines start with a
// space, which counts toward their 75 octets.
func foldICalLine(line string) string {
	if len(line) <= icalMaxLineOctets {
		return line
	}
	var builder strings.Builder
	limit := icalMaxLineOctets
	for len(line) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		builder.WriteString(line[:cut])
		builder.WriteString("\r\n ")
		line = line[cut:]
		limit = icalMaxLineOctets - 1
	}
	builder.WriteString(line)
	return builder.String()
}
