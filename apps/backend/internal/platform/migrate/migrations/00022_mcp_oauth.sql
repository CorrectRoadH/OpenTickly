-- +goose Up
create table oauth_clients (
    client_id text primary key,
    client_name text not null,
    redirect_uris text[] not null,
    created_at timestamptz not null default now(),
    last_used_at timestamptz
);
create index oauth_clients_created_at_idx on oauth_clients(created_at);

create table oauth_client_metadata_cache (
    client_id text primary key,
    document jsonb not null,
    fetched_at timestamptz not null,
    expires_at timestamptz not null
);
create index oauth_client_metadata_cache_expires_at_idx on oauth_client_metadata_cache(expires_at);

create table oauth_authorization_requests (
    id text primary key,
    client_id text not null,
    client_name text not null,
    redirect_uri text not null,
    state text not null,
    code_challenge text not null,
    scopes text[] not null,
    resource text not null,
    expires_at timestamptz not null,
    consumed_at timestamptz,
    created_at timestamptz not null default now()
);
create index oauth_authorization_requests_expires_at_idx on oauth_authorization_requests(expires_at);

create table oauth_grants (
    id bigserial primary key,
    user_id bigint not null references identity_users(id) on delete cascade,
    client_id text not null,
    client_name text not null,
    scopes text[] not null,
    resource text not null,
    created_at timestamptz not null default now(),
    last_used_at timestamptz,
    revoked_at timestamptz
);
create index oauth_grants_user_id_idx on oauth_grants(user_id);
create index oauth_grants_client_id_idx on oauth_grants(client_id);

create table oauth_authorization_codes (
    code_hash text primary key,
    grant_id bigint not null references oauth_grants(id) on delete cascade,
    client_id text not null,
    user_id bigint not null references identity_users(id) on delete cascade,
    redirect_uri text not null,
    code_challenge text not null,
    scopes text[] not null,
    resource text not null,
    expires_at timestamptz not null,
    consumed_at timestamptz,
    created_at timestamptz not null default now()
);
create index oauth_authorization_codes_grant_id_idx on oauth_authorization_codes(grant_id);
create index oauth_authorization_codes_expires_at_idx on oauth_authorization_codes(expires_at);

create table oauth_tokens (
    token_hash text primary key,
    kind text not null check (kind in ('access', 'refresh')),
    grant_id bigint not null references oauth_grants(id) on delete cascade,
    scopes text[] not null,
    expires_at timestamptz not null,
    revoked_at timestamptz,
    rotated_at timestamptz,
    created_at timestamptz not null default now()
);
create index oauth_tokens_grant_id_idx on oauth_tokens(grant_id);
create index oauth_tokens_expires_at_idx on oauth_tokens(expires_at);

-- +goose Down
drop table oauth_tokens;
drop table oauth_authorization_codes;
drop table oauth_grants;
drop table oauth_authorization_requests;
drop table oauth_client_metadata_cache;
drop table oauth_clients;
