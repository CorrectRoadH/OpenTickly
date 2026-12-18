-- +goose Up

-- Toggl-compatible iCalendar feed of a workspace user's own time entries
-- (GET /api/v9/ical/workspace_user/{token}). The feed is opt-in; the token is
-- a read-only bearer capability that the user can rotate.
create table membership_workspace_ical_feeds (
    workspace_id bigint not null references tenant_workspaces (id) on delete cascade,
    user_id bigint not null references identity_users (id) on delete cascade,
    token text not null,
    enabled boolean not null default false,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    primary key (workspace_id, user_id)
);
create unique index membership_workspace_ical_feeds_token_key on membership_workspace_ical_feeds (token);
create index membership_workspace_ical_feeds_user_id_idx on membership_workspace_ical_feeds (user_id);

-- +goose Down
drop table membership_workspace_ical_feeds;
