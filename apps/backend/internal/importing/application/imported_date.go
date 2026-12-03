package application

import (
	"fmt"
	"strings"
	"time"
)

const (
	importedMonthFirstDate = "01/02/2006"
	importedDayFirstDate   = "02/01/2006"
)

func (header importedTimeEntryCSVHeader) inferSlashDateLayout(rows [][]string) (string, error) {
	if header.startDate != "Date" {
		return "", nil
	}
	dateColumns := []string{header.startDate}
	if header.hasColumns("End date", "End time") {
		dateColumns = append(dateColumns, "End date")
	}
	var layout string
	var firstSlashRow int
	var firstSlashColumn, firstSlashValue string
	for rowIndex, row := range rows {
		for _, column := range dateColumns {
			if column == "End date" && header.value(row, "End time") == "" {
				continue
			}
			raw := header.rawValue(row, column)
			value := strings.TrimSpace(raw)
			if !strings.Contains(value, "/") {
				continue
			}
			rowNumber := rowIndex + 2
			_, monthFirstError := time.Parse(importedMonthFirstDate, value)
			_, dayFirstError := time.Parse(importedDayFirstDate, value)
			var detected string
			switch {
			case monthFirstError != nil && dayFirstError != nil:
				return "", fmt.Errorf("%w: row %d", header.invalidDate(column, raw), rowNumber)
			case monthFirstError == nil && dayFirstError == nil:
				if firstSlashRow == 0 {
					firstSlashRow, firstSlashColumn, firstSlashValue = rowNumber, column, raw
				}
				continue
			case monthFirstError == nil:
				detected = importedMonthFirstDate
			default:
				detected = importedDayFirstDate
			}
			if layout != "" && layout != detected {
				return "", fmt.Errorf("%w: mixed slash date order in %s %q (use YYYY-MM-DD): row %d", ErrImportArchiveInvalid, column, raw, rowNumber)
			}
			layout = detected
		}
	}
	if layout == "" && firstSlashRow != 0 {
		return "", fmt.Errorf("%w: ambiguous slash date order in %s %q (use YYYY-MM-DD): row %d", ErrImportArchiveInvalid, firstSlashColumn, firstSlashValue, firstSlashRow)
	}
	return layout, nil
}

func (header importedTimeEntryCSVHeader) parseDateTime(row []string, dateColumn string, timeColumn string) (time.Time, error) {
	dateValue := header.rawValue(row, dateColumn)
	layout := time.DateOnly
	if header.slashDateLayout != "" && strings.Contains(dateValue, "/") {
		layout = header.slashDateLayout
	}
	date, err := time.Parse(layout, strings.TrimSpace(dateValue))
	if err != nil {
		return time.Time{}, header.invalidDate(dateColumn, dateValue)
	}
	timeValue := header.rawValue(row, timeColumn)
	clock, err := time.Parse(time.TimeOnly, strings.TrimSpace(timeValue))
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: invalid time in %s %q (expected HH:MM:SS)", ErrImportArchiveInvalid, timeColumn, timeValue)
	}
	return time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), clock.Second(), clock.Nanosecond(), time.UTC), nil
}

func (header importedTimeEntryCSVHeader) invalidDate(column, value string) error {
	formats := "YYYY-MM-DD"
	if header.startDate == "Date" {
		formats += " or a consistent, unambiguous MM/DD/YYYY or DD/MM/YYYY format"
	}
	return fmt.Errorf("%w: invalid date in %s %q (expected %s)", ErrImportArchiveInvalid, column, value, formats)
}
