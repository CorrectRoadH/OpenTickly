# Client-scoped project and task names

Toggl Track allows the same project name once per client and the same task
name once per project. A workspace with clients A and B can have a project
"General" for each, both with a "Meeting" task. OpenTickly matches that:

- A project name is unique per workspace and client, case-insensitive
  (`catalog_projects_workspace_client_name_key`). Projects without a client
  form their own group.
- A task name is unique per project, case-insensitive
  (`catalog_tasks_workspace_project_name_key`).

Creating or renaming a project to a name its client already uses is still
rejected, as before.

## Imports

- The time entries CSV import resolves a project by name within the entry's
  client and creates it under that client when the client has none yet. A
  same-named project of another client is never reused. Tasks are resolved
  within that project.
- The Toggl archive import matches an existing project by ID first and then
  by name within the project's client. It no longer reassigns another
  client's same-named project.

## Acceptance

- Real PostgreSQL-backed tests: two clients each create "General" with a
  "Meeting" task; a second "General" for the same client (or without client)
  and a second "Meeting" in the same project are rejected.
- A CSV with "General" for two clients and without client imports into three
  projects, re-importing it reuses them, and every entry's project belongs to
  the entry's client.
- An archive with two same-named projects of different clients keeps both,
  also on a second import.
- Migration and `latest.sql` stay equivalent (migrate tests).
