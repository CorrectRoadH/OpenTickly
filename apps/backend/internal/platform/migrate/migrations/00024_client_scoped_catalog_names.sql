-- +goose Up
-- Toggl allows the same project name once per client ("General" for client A
-- and "General" for client B) and the same task name once per project. The
-- workspace-wide name indexes rejected that, so a Toggl import silently filed
-- every client's same-named project under one project. Scope the uniqueness
-- the way Toggl does. Both indexes still lead with workspace_id, so they keep
-- serving the workspace lookups that 00018 moved onto the old ones.
drop index if exists catalog_projects_workspace_name_key;
create unique index catalog_projects_workspace_client_name_key
    on catalog_projects (workspace_id, coalesce(client_id, 0), lower(name));

drop index if exists catalog_tasks_workspace_name_key;
create unique index catalog_tasks_workspace_project_name_key
    on catalog_tasks (workspace_id, coalesce(project_id, 0), lower(name));

-- +goose Down
-- Fails when a workspace now has two projects (or tasks) with the same name;
-- rename them first.
drop index if exists catalog_tasks_workspace_project_name_key;
create unique index catalog_tasks_workspace_name_key on catalog_tasks (workspace_id, lower(name));

drop index if exists catalog_projects_workspace_client_name_key;
create unique index catalog_projects_workspace_name_key on catalog_projects (workspace_id, lower(name));
