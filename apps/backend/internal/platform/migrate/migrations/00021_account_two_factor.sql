-- +goose Up
create table identity_user_totp (
    user_id bigint primary key references identity_users(id) on delete cascade,
    secret_ciphertext bytea not null,
    enabled_at timestamptz,
    last_used_step bigint,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table identity_user_recovery_codes (
    user_id bigint not null references identity_users(id) on delete cascade,
    code_hash text not null,
    used_at timestamptz,
    created_at timestamptz not null default now(),
    primary key (user_id, code_hash)
);

create table identity_two_factor_challenges (
    token_hash text primary key,
    user_id bigint not null references identity_users(id) on delete cascade,
    failed_attempts int not null default 0,
    expires_at timestamptz not null,
    created_at timestamptz not null default now()
);
create index identity_two_factor_challenges_user_idx on identity_two_factor_challenges(user_id);

-- +goose Down
drop table identity_two_factor_challenges;
drop table identity_user_recovery_codes;
drop table identity_user_totp;
