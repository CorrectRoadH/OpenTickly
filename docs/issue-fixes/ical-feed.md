# iCal feed (#203)

Toggl Track offers an iCalendar link on its Integrations page ("Copy URL",
"Pause sync") so users can see their time entries in a calendar app. OpenTickly
implements the Toggl v9 contract from `openapi/toggl-track-api-v9.swagger.json`;
the upstream spec stays unchanged.

## API contract

| Endpoint | Behavior |
| --- | --- |
| `GET /api/v9/ical/workspace_user/{token}` | `text/calendar` feed of the token owner's own time entries that started in the last 14 days. No other authentication: the token is the credential. Unknown, paused, or malformed tokens, removed/disabled members, and deactivated or deleted users all get the same `404`. |
| `POST /api/v9/workspaces/{workspace_id}/ical/toggle` | Turns the caller's feed in that workspace on or off. Returns the feed URL as a JSON string, `""` when now off. |
| `POST /api/v9/workspaces/{workspace_id}/ical/reset` | Rotates the caller's token; the old URL stops working. Keeps the on/off state. Returns the feed URL, `""` when off. |
| `GET /api/v9/workspaces/{workspace_id}`, `GET /api/v9/me/workspaces` | `ical_enabled` and `ical_url` (`""` when off) for the caller. |

- The feed is per workspace user and is off by default (opt-in). The first
  switch-on creates the token; pause keeps it, so resume restores the same URL.
- `ical_url` is `<instance site URL>/api/v9/ical/workspace_user/<token>`. When
  no site URL is configured it is root-relative; the web app resolves it
  against its own origin.
- Toggl limits the feed to paid plans (`403 Paid feature`). OpenTickly has no
  plan gating, so the feed is available on every plan.

## Feed content

RFC 5545 `VCALENDAR` (CRLF lines, folded at 75 octets, escaped TEXT values).
One `VEVENT` per stopped time entry; running and deleted entries are skipped.

- `UID`: `time-entry-<id>@opentickly`, stable so edits update the event in place.
- `SUMMARY`: description, else project name, else `(no description)`.
- `DESCRIPTION`: project, task, client, tags, and "Billable" when present.
- `DTSTART`/`DTEND` in UTC; `DTSTAMP`/`LAST-MODIFIED` from the entry's update time.

## Storage

Table `membership_workspace_ical_feeds` (migration `00025`): one row per
`(workspace_id, user_id)` with a unique 64-hex token and an `enabled` flag.
Rows are removed with their workspace or user. The token is stored in plain
text because the user must be able to copy the URL again, like Toggl.

## UI

Integrations page, "Calendar (iCal)" card: Enable calendar feed, Copy URL,
Pause sync, and Reset URL (with a confirmation, because the old link stops
working).
