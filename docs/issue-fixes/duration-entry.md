# Duration entry (#176)

Toggl lets people type a duration instead of a stop time. OpenTickly offers the
same editable duration field in the time entry editor (stopped entries) and in
the manual-mode timer bar.

## Accepted input

Input is trimmed, case-insensitive, and accepts `,` as a decimal separator.

| Input | Meaning | Example |
| --- | --- | --- |
| Whole number | Minutes (Toggl timer default unit) | `90` → 1:30:00 |
| Decimal number | Hours | `1.2` → 1:12:00, `0.25` → 0:15:00 |
| `h:mm` / `h:mm:ss` | Hours, minutes, seconds (`mm`, `ss` < 60) | `1:30` → 1:30:00 |
| Unit tokens `h`, `m`, `s` (also `hr`, `min`, `sec` forms) in that order, optionally spaced | Sum of the parts | `1.1h` → 1:06:00, `1h 30m`, `45m`, `90s` |

The result is rounded to whole seconds. Zero, negative, more than 999 hours, or
unparseable input is rejected: the field shows an error state and keeps the
previous duration.

## Commit behaviour

- Enter or blur commits; Escape cancels the edit.
- The start time stays fixed and the stop time becomes start + duration
  (editor: the entry's stop; manual mode: the stop time and date fields).
- The field shows the duration in the user's duration display format when not
  being edited, and the current value is selected on focus.
- Running entries keep the read-only live duration.
