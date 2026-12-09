# Duration entry (#176)

Toggl lets people type a duration instead of a stop time. OpenTickly offers the
same editable duration field in the desktop and mobile time entry editors
(stopped entries) and in the manual-mode timer bar.

## Accepted input

Input is trimmed, case-insensitive, and accepts `,` as a decimal separator.

| Input | Meaning | Example |
| --- | --- | --- |
| Whole number | Minutes (Toggl timer default unit) | `25` → 0:25:00, `90` → 1:30:00 |
| Decimal number | Hours | `1.2` → 1:12:00, `0.25` → 0:15:00 |
| `h:mm` / `h:mm:ss` | Hours, minutes, seconds (`mm`, `ss` < 60) | `1:30` → 1:30:00 |
| Hours + trailing bare minutes | Hours plus minutes shorthand | `1h30` → 1:30:00, `1h 30` → 1:30:00 |
| Unit tokens `h`, `m`, `s` (also `hr`, `min`, `sec` forms) in that order, optionally spaced | Sum of the parts | `1.1h` → 1:06:00, `1h 30m`, `45m`, `90s` |

The result is rounded to whole seconds. Zero, negative, more than 999 hours, or
unparseable input is rejected:

- On **Enter**, the invalid draft stays in place with `aria-invalid="true"` so
  the user can fix the typo without losing what they typed, and no times change.
- On **blur** or **Escape**, the field reverts to the previous valid duration
  and clears the error state.

## Commit behaviour

- **Desktop & mobile time entry editors (stopped entries)**: Enter or blur
  commits; Escape cancels. The start time stays fixed and the stop time becomes
  `start + duration`. Running entries keep a read-only live duration.
- **Manual-mode timer bar**:
  - Time fields have minute precision, so committed ranges anchor to whole
    minutes with a duration rounded to whole minutes (at least 1 minute).
  - If neither start nor stop was edited, the range ends at the current time and
    moves start back (`now - duration`, rolling the start date back across
    midnight).
  - If start was edited (and stop was not), start stays fixed and stop moves
    forward (`start + duration`, rolling the stop date forward across midnight).
  - If stop was edited, stop stays fixed and start moves back (`stop - duration`,
    rolling the start date back across midnight).
  - Pressing **Enter** in the duration field commits and submits the entry
    immediately (when valid); **blur** updates the time fields without
    submitting.
- The field displays the duration in the user's duration format preference when
  not being edited, and selects the current value on focus.
