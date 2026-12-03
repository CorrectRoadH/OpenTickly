package application

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

type importedDateFormat struct {
	pattern   *regexp.Regexp
	layout    string
	alternate string
}

var importedDateFormats = []importedDateFormat{
	{pattern: regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`), layout: time.DateOnly},
	{pattern: regexp.MustCompile(`^[0-9]{2}\.[0-9]{2}\.[0-9]{4}$`), layout: "02.01.2006"},
	{pattern: regexp.MustCompile(`^[0-9]{2}/[0-9]{2}/[0-9]{4}$`), layout: "01/02/2006", alternate: "02/01/2006"},
	{pattern: regexp.MustCompile(`^[0-9]{2}-[0-9]{2}-[0-9]{4}$`), layout: "01-02-2006", alternate: "02-01-2006"},
}

func (header importedTimeEntryCSVHeader) inferDateLayout(rows [][]string) (string, error) {
	var format *importedDateFormat
	var layout string
	dateColumns := []string{header.startDate, "End date"}
	firstColumn, firstValue := "", ""
	for rowIndex, row := range rows {
		for _, column := range dateColumns {
			raw := header.rawValue(row, column)
			value := strings.TrimSpace(raw)
			if column == "End date" && value == "" {
				continue
			}
			current := matchImportedDateFormat(value)
			if current == nil {
				return "", fmt.Errorf("%w: row %d", invalidImportedDate(column, raw), rowIndex+2)
			}
			if format == nil {
				format, firstColumn, firstValue = current, column, raw
			}
			if current != format {
				return "", importedDateOrderError("mixed date formats", column, raw, rowIndex+2)
			}
			detected, err := current.validLayout(value, column, raw)
			if err != nil {
				return "", fmt.Errorf("%w: row %d", err, rowIndex+2)
			}
			if detected != "" {
				if layout != "" && layout != detected {
					return "", importedDateOrderError("mixed date orders", column, raw, rowIndex+2)
				}
				layout = detected
			}
		}
	}
	if layout != "" || format == nil {
		return layout, nil
	}
	layout, err := header.inferDateLayoutFromDuration(rows, format)
	if err != nil || layout != "" {
		return layout, err
	}
	return "", importedDateOrderError("ambiguous date order", firstColumn, firstValue, 2)
}

func matchImportedDateFormat(value string) *importedDateFormat {
	for index := range importedDateFormats {
		if importedDateFormats[index].pattern.MatchString(value) {
			return &importedDateFormats[index]
		}
	}
	return nil
}

func (format importedDateFormat) validLayout(value, column, raw string) (string, error) {
	_, primaryErr := time.Parse(format.layout, value)
	if format.alternate != "" {
		_, alternateErr := time.Parse(format.alternate, value)
		if alternateErr == nil {
			if primaryErr == nil {
				return "", nil
			}
			return format.alternate, nil
		}
	}
	if primaryErr != nil {
		return "", invalidImportedDate(column, raw)
	}
	return format.layout, nil
}

func (header importedTimeEntryCSVHeader) inferDateLayoutFromDuration(rows [][]string, format *importedDateFormat) (string, error) {
	var layout string
	for rowIndex, row := range rows {
		if header.value(row, "End date") == "" || header.value(row, "End time") == "" {
			continue
		}
		value := header.value(row, header.duration)
		seconds, err := parseImportedDuration(value)
		if err != nil {
			continue
		}
		var matched []string
		for _, candidate := range []string{format.layout, format.alternate} {
			header.dateLayout = candidate
			start, err := header.parseDateTime(row, header.startDate, "Start time")
			if err != nil {
				return "", fmt.Errorf("%w: row %d", err, rowIndex+2)
			}
			end, err := header.parseEnd(row, start)
			if err != nil {
				return "", fmt.Errorf("%w: row %d", err, rowIndex+2)
			}
			if !end.Before(start) && matchesImportedDuration(value, seconds, end.Sub(start).Seconds()) {
				matched = append(matched, candidate)
			}
		}
		if len(matched) != 1 {
			continue
		}
		if layout != "" && layout != matched[0] {
			return "", importedDateOrderError("mixed date orders inferred from row durations", header.startDate, header.rawValue(row, header.startDate), rowIndex+2)
		}
		layout = matched[0]
	}
	return layout, nil
}

func importedDateOrderError(reason, column, value string, row int) error {
	return fmt.Errorf("%w: %s in %s %q (set the Toggl date format to YYYY-MM-DD and re-export): row %d", ErrImportArchiveInvalid, reason, column, value, row)
}

func invalidImportedDate(column, value string) error {
	return fmt.Errorf("%w: invalid date in %s %q (expected a Toggl date format such as YYYY-MM-DD)", ErrImportArchiveInvalid, column, value)
}

var importedClock12 = regexp.MustCompile(`^((?:0?[1-9]|1[0-2]):[0-9]{2})(:[0-9]{2})?[ \t]*(AM|PM)$`)

func (header importedTimeEntryCSVHeader) parseDateTime(row []string, dateColumn string, timeColumn string) (time.Time, error) {
	dateValue := header.rawValue(row, dateColumn)
	date, err := time.Parse(header.dateLayout, strings.TrimSpace(dateValue))
	if err != nil {
		return time.Time{}, invalidImportedDate(dateColumn, dateValue)
	}
	timeValue := header.rawValue(row, timeColumn)
	clock, err := parseImportedClock(timeValue)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: invalid time in %s %q (expected HH:MM:SS, HH:MM, or a 12-hour time with AM or PM)", ErrImportArchiveInvalid, timeColumn, timeValue)
	}
	return time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), clock.Second(), clock.Nanosecond(), time.UTC), nil
}

func parseImportedClock(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if matches := importedClock12.FindStringSubmatch(strings.ToUpper(value)); matches != nil {
		seconds := matches[2]
		if seconds == "" {
			seconds = ":00"
		}
		return time.Parse("3:04:05PM", matches[1]+seconds+matches[3])
	}
	if strings.Count(value, ":") == 1 {
		return time.Parse("15:04", value)
	}
	return time.Parse(time.TimeOnly, value)
}
