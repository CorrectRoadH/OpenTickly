package application

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"math"
	"strings"
	"time"

	"opentoggl/backend/apps/backend/internal/monitoring"
)

func (service *Service) StartWorkspaceTimeEntriesImport(
	ctx context.Context,
	workspaceID int64,
	requestedBy int64,
	source string,
	content []byte,
) (traceResult ImportJobView, traceErr error) {
	traceSpan, traceFinish := monitoring.StartBusiness(ctx, monitoring.Operation("import.run"))
	if traceSpan != nil {
		ctx = traceSpan.Context()
	}
	defer monitoring.FinishBusiness(traceFinish, &traceErr, telemetryRejectedErrors...)

	if workspaceID <= 0 || requestedBy <= 0 {
		return ImportJobView{}, ErrInvalidScopeID
	}
	if strings.TrimSpace(source) != ImportSourceTimeEntriesCSV {
		return ImportJobView{}, ErrImportSourceInvalid
	}
	if len(content) == 0 {
		return ImportJobView{}, ErrImportArchiveRequired
	}

	entries, err := parseImportedTimeEntriesCSV(content)
	if err != nil {
		return ImportJobView{}, err
	}

	jobID, err := newExportToken()
	if err != nil {
		return ImportJobView{}, err
	}
	_, err = service.store.SaveImportJob(ctx, SaveImportJobCommand{
		ArchiveContent: content,
		JobID:          jobID,
		RequestedBy:    requestedBy,
		Source:         source,
		Status:         ImportStatusQueued,
		WorkspaceID:    workspaceID,
	})
	if err != nil {
		return ImportJobView{}, err
	}
	if err := service.store.ImportTimeEntries(ctx, ImportTimeEntriesCommand{
		Entries:     entries,
		JobID:       jobID,
		RequestedBy: requestedBy,
		WorkspaceID: workspaceID,
	}); err != nil {
		failedJob, updateErr := service.store.UpdateImportJob(ctx, UpdateImportJobCommand{
			ErrorMessage: err.Error(),
			JobID:        jobID,
			Status:       ImportStatusFailed,
		})
		if updateErr != nil {
			return ImportJobView{}, updateErr
		}
		return failedJob, nil
	}
	return service.store.UpdateImportJob(ctx, UpdateImportJobCommand{
		JobID:  jobID,
		Status: ImportStatusCompleted,
	})
}

// stripUTF8BOM removes the UTF-8 byte order mark (EF BB BF) that Toggl CSV exports include.
func stripUTF8BOM(content []byte) []byte {
	if len(content) >= 3 && content[0] == 0xEF && content[1] == 0xBB && content[2] == 0xBF {
		return content[3:]
	}
	return content
}

func parseImportedTimeEntriesCSV(content []byte) (ImportedTimeEntries, error) {
	reader := csv.NewReader(bytes.NewReader(stripUTF8BOM(content)))
	reader.FieldsPerRecord = -1

	rows, err := reader.ReadAll()
	if err != nil {
		return ImportedTimeEntries{}, fmt.Errorf("%w: invalid time entry csv", ErrImportArchiveInvalid)
	}
	if len(rows) < 2 {
		return ImportedTimeEntries{}, fmt.Errorf("%w: empty time entry csv", ErrImportArchiveInvalid)
	}

	header, err := newImportedTimeEntryCSVHeader(rows[0])
	if err != nil {
		return ImportedTimeEntries{}, err
	}
	entries := ImportedTimeEntries{
		Items: make([]ImportedTimeEntry, 0, len(rows)-1),
	}
	for rowIndex := 1; rowIndex < len(rows); rowIndex++ {
		entry, err := parseImportedTimeEntryRow(rows[rowIndex], header)
		if err != nil {
			return ImportedTimeEntries{}, fmt.Errorf("%w: row %d", err, rowIndex+1)
		}
		entries.Items = append(entries.Items, entry)
	}
	return entries, nil
}

type importedTimeEntryCSVHeader struct {
	columns   map[string]int
	user      string
	startDate string
	duration  string
}

func newImportedTimeEntryCSVHeader(row []string) (importedTimeEntryCSVHeader, error) {
	header := importedTimeEntryCSVHeader{
		columns:   make(map[string]int, len(row)),
		user:      "User",
		startDate: "Start date",
		duration:  "Duration",
	}
	for index, value := range row {
		header.columns[strings.TrimSpace(value)] = index
	}
	if !header.hasColumns(header.user, header.startDate, header.duration) {
		header.user, header.startDate, header.duration = "Member", "Date", "Logged time"
	}
	if !header.hasColumns(header.user, "Email", "Description", header.startDate, "Start time", header.duration) {
		return importedTimeEntryCSVHeader{}, fmt.Errorf("%w: missing required time entry csv headers", ErrImportArchiveInvalid)
	}
	return header, nil
}

func (header importedTimeEntryCSVHeader) hasColumns(columns ...string) bool {
	for _, column := range columns {
		if _, present := header.columns[column]; !present {
			return false
		}
	}
	return true
}

func parseImportedTimeEntryRow(row []string, header importedTimeEntryCSVHeader) (ImportedTimeEntry, error) {
	start, err := header.parseDateTime(row, header.startDate, "Start time")
	if err != nil {
		return ImportedTimeEntry{}, err
	}
	end, err := header.parseEnd(row, start)
	if err != nil {
		return ImportedTimeEntry{}, err
	}
	var fallbackDuration int
	if end == nil {
		value := header.rawValue(row, header.duration)
		fallbackDuration, err = parseImportedDuration(value)
		if err != nil || fallbackDuration > math.MaxInt32 {
			return ImportedTimeEntry{}, fmt.Errorf("%w: invalid duration in %s %q", ErrImportArchiveInvalid, header.duration, value)
		}
	}

	return ImportedTimeEntry{
		Billable:         parseImportedBillable(header.value(row, "Billable")),
		ClientName:       header.value(row, "Client"),
		Description:      header.value(row, "Description"),
		Email:            header.value(row, "Email"),
		ProjectName:      header.value(row, "Project"),
		TagNames:         parseImportedTags(header.value(row, "Tags")),
		TaskName:         header.value(row, "Task"),
		UserName:         header.value(row, header.user),
		start:            start,
		end:              end,
		fallbackDuration: fallbackDuration,
	}, nil
}

func (header importedTimeEntryCSVHeader) rawValue(row []string, column string) string {
	index, present := header.columns[column]
	if !present || index >= len(row) {
		return ""
	}
	return row[index]
}

func (header importedTimeEntryCSVHeader) value(row []string, column string) string {
	return strings.TrimSpace(header.rawValue(row, column))
}

func parseImportedBillable(value string) bool {
	return strings.EqualFold(value, "yes") || strings.EqualFold(value, "true")
}

func (header importedTimeEntryCSVHeader) parseDateTime(row []string, dateColumn string, timeColumn string) (time.Time, error) {
	dateValue := header.rawValue(row, dateColumn)
	timeValue := header.rawValue(row, timeColumn)
	parsed, err := time.Parse("2006-01-02 15:04:05", strings.TrimSpace(dateValue)+" "+strings.TrimSpace(timeValue))
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: invalid date/time in %s %q, %s %q", ErrImportArchiveInvalid, dateColumn, dateValue, timeColumn, timeValue)
	}
	return parsed, nil
}

func (header importedTimeEntryCSVHeader) parseEnd(row []string, start time.Time) (*time.Time, error) {
	if header.value(row, "End time") == "" {
		return nil, nil
	}
	dateColumn := "End date"
	if header.startDate == "Date" && !header.hasColumns(dateColumn) {
		dateColumn = header.startDate
	}
	end, err := header.parseDateTime(row, dateColumn, "End time")
	if err != nil {
		return nil, err
	}
	if dateColumn == header.startDate && end.Before(start) {
		end = end.AddDate(0, 0, 1)
	}
	return &end, nil
}

func (entry ImportedTimeEntry) Timing(timezone string) (time.Time, time.Time, int) {
	timezone = strings.TrimSpace(timezone)
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
	}
	start := importedClockTimeInLocation(entry.start, location)
	if entry.end == nil {
		return start, start.Add(time.Duration(entry.fallbackDuration) * time.Second), entry.fallbackDuration
	}
	end := importedClockTimeInLocation(*entry.end, location)
	return start, end, int(end.Sub(start) / time.Second)
}

func importedClockTimeInLocation(clock time.Time, location *time.Location) time.Time {
	year, month, day := clock.Date()
	hour, minute, second := clock.Clock()
	return time.Date(year, month, day, hour, minute, second, clock.Nanosecond(), location).UTC()
}

func parseImportedTags(value string) []string {
	normalized := strings.TrimSpace(value)
	if normalized == "" {
		return nil
	}
	parts := strings.Split(normalized, ",")
	tags := make([]string, 0, len(parts))
	for _, part := range parts {
		tag := strings.TrimSpace(part)
		if tag == "" {
			continue
		}
		tags = append(tags, tag)
	}
	return tags
}
