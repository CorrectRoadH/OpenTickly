# Project creation defaults

The new project dialog initializes privacy and billable status from the current
workspace's `projects_private_by_default` and `projects_billable_by_default`
settings. Users can change either value before creating a project. Editing an
existing project uses that project's saved values instead of workspace defaults.

The backend applies workspace defaults when an API caller omits either field.
After workspace settings are saved, the session bootstrap is refreshed before
the save finishes so the next project dialog reads current defaults.
