# Changelog

All notable changes to OpenTickly are documented here.

## Unreleased

### Breaking changes

- Self-hosted Docker Compose now runs PostgreSQL 19 and uses a new database
  volume. The first startup with an existing PostgreSQL 17 volume requires
  internet access to the Alpine package repositories and free disk space of
  at least 1.2 times the old cluster size. Keep the old Compose file and volume
  for rollback. See the [upgrade guide](https://opentoggl.com/docs/backup-and-upgrade).
- `GET /api/v9/me/time_entries` now matches Toggl: date-only `end_date` and
  `before` evaluate at `00:00:00Z` UTC (`<=` on the parsed timestamp) instead of
  expanding to `23:59:59Z`, and entries are returned newest first. API clients
  that relied on date-only `end_date` covering the whole end day should pass an
  RFC3339 end-of-day timestamp or the following day.

### Features

- `GET /api/v9/me?with_related_data=true` returns clients, projects, tags,
  tasks, workspaces and the last nine days of time entries.
- `POST /api/v9/time_entries` creates an entry in the workspace named in the
  request body, as Toggl's web app does.

## 0.3.0

### Features

- Workspace-level SAML2 single sign-on (Toggl-compatible). Workspace admins
  configure their own identity provider under Settings → SSO, claim an email
  domain, and members log in with their work email. The login page resolves a
  typed email to the right workspace and redirects to its IdP; new users are
  provisioned just-in-time into the workspace.
- SSO configuration diagnostics: a "Test configuration" action on the settings
  page validates the setup (Site URL, email domain, certificate, IdP metadata
  reachability) before SSO is enabled.

### Changes

- Instance announcement updates now surface as a dismiss-once modal for
  warning/critical notices; informational notices stay in the admin card list.
