package postgres

import (
	"context"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"

	"github.com/jackc/pgx/v5"
)

const grantColumns = `id, user_id, client_id, client_name, scopes, resource, created_at, last_used_at, revoked_at`

func (store *Store) InsertGrant(ctx context.Context, grant domain.Grant) (int64, error) {
	var id int64
	err := store.db.QueryRow(ctx, `
		insert into oauth_grants (user_id, client_id, client_name, scopes, resource, created_at)
		values ($1, $2, $3, $4, $5, $6) returning id`,
		grant.UserID, grant.ClientID, grant.ClientName, domain.ScopeStrings(grant.Scopes), grant.Resource, grant.CreatedAt).Scan(&id)
	return id, err
}

func (store *Store) Grant(ctx context.Context, id int64) (domain.Grant, error) {
	return scanGrant(store.db.QueryRow(ctx, `select `+grantColumns+` from oauth_grants where id = $1`, id))
}

func (store *Store) GrantForUpdate(ctx context.Context, id int64) (domain.Grant, error) {
	return scanGrant(store.db.QueryRow(ctx, `select `+grantColumns+` from oauth_grants where id = $1 for update`, id))
}

func scanGrant(row pgx.Row) (domain.Grant, error) {
	var grant domain.Grant
	var scopes []string
	err := row.Scan(&grant.ID, &grant.UserID, &grant.ClientID, &grant.ClientName, &scopes, &grant.Resource,
		&grant.CreatedAt, &grant.LastUsedAt, &grant.RevokedAt)
	grant.Scopes = domain.ScopesFromStrings(scopes)
	return grant, notFound(err)
}

func (store *Store) TouchGrant(ctx context.Context, id int64, at time.Time) error {
	_, err := store.db.Exec(ctx, `
		update oauth_grants set last_used_at = $2
		where id = $1 and (last_used_at is null or last_used_at < $2)`, id, at)
	return err
}

// revokeGrants marks matching grants and all of their tokens revoked.
const revokeGrants = `
	with revoked as (
		update oauth_grants set revoked_at = $1
		where revoked_at is null and %s
		returning id
	)
	update oauth_tokens set revoked_at = $1
	where revoked_at is null and grant_id in (select id from revoked)`

func (store *Store) RevokeGrant(ctx context.Context, id int64, at time.Time) error {
	if _, err := store.db.Exec(ctx, sprintf(revokeGrants, "id = $2"), at, id); err != nil {
		return err
	}
	// Tokens of an already revoked grant are revoked too (idempotent).
	_, err := store.db.Exec(ctx, `update oauth_tokens set revoked_at = $1 where revoked_at is null and grant_id = $2`, at, id)
	return err
}

func (store *Store) RevokeUserGrant(ctx context.Context, userID, grantID int64, at time.Time) (bool, error) {
	var revoked bool
	err := store.db.QueryRow(ctx, `
		with revoked as (
			update oauth_grants set revoked_at = $1
			where revoked_at is null and id = $2 and user_id = $3
			returning id
		), tokens as (
			update oauth_tokens set revoked_at = $1
			where revoked_at is null and grant_id in (select id from revoked)
		)
		select exists(select 1 from revoked)`, at, grantID, userID).Scan(&revoked)
	return revoked, err
}

func (store *Store) RevokeUserGrants(ctx context.Context, userID int64, at time.Time) error {
	_, err := store.db.Exec(ctx, sprintf(revokeGrants, "user_id = $2"), at, userID)
	return err
}

// ListActiveGrants lists unrevoked grants that still hold a usable refresh
// token; approved grants whose code was never redeemed are not apps yet.
func (store *Store) ListActiveGrants(ctx context.Context, userID int64, now time.Time) ([]domain.Grant, error) {
	rows, err := store.db.Query(ctx, `
		select `+grantColumns+` from oauth_grants g
		where g.user_id = $1 and g.revoked_at is null
			and exists (
				select 1 from oauth_tokens t
				where t.grant_id = g.id and t.kind = 'refresh'
					and t.revoked_at is null and t.rotated_at is null and t.expires_at > $2
			)
		order by g.created_at desc, g.id desc`, userID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := []domain.Grant{}
	for rows.Next() {
		grant, err := scanGrant(rows)
		if err != nil {
			return nil, err
		}
		grants = append(grants, grant)
	}
	return grants, rows.Err()
}
