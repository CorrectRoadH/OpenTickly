package postgres

import (
	"context"
	"fmt"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/oauthserver/domain"

	"github.com/jackc/pgx/v5"
)

var sprintf = fmt.Sprintf

const tokenColumns = `token_hash, kind, grant_id, scopes, expires_at, revoked_at, rotated_at, created_at`

func (store *Store) InsertToken(ctx context.Context, token domain.Token) error {
	_, err := store.db.Exec(ctx, `
		insert into oauth_tokens (token_hash, kind, grant_id, scopes, expires_at, created_at)
		values ($1, $2, $3, $4, $5, $6)`,
		token.Hash, string(token.Kind), token.GrantID, domain.ScopeStrings(token.Scopes), token.ExpiresAt, token.CreatedAt)
	return err
}

func (store *Store) Token(ctx context.Context, hash string) (domain.Token, error) {
	return scanToken(store.db.QueryRow(ctx, `select `+tokenColumns+` from oauth_tokens where token_hash = $1`, hash))
}

func (store *Store) TokenForUpdate(ctx context.Context, hash string) (domain.Token, error) {
	return scanToken(store.db.QueryRow(ctx, `select `+tokenColumns+` from oauth_tokens where token_hash = $1 for update`, hash))
}

func scanToken(row pgx.Row) (domain.Token, error) {
	var token domain.Token
	var kind string
	var scopes []string
	err := row.Scan(&token.Hash, &kind, &token.GrantID, &scopes, &token.ExpiresAt, &token.RevokedAt, &token.RotatedAt, &token.CreatedAt)
	token.Kind = domain.TokenKind(kind)
	token.Scopes = domain.ScopesFromStrings(scopes)
	return token, notFound(err)
}

func (store *Store) RotateToken(ctx context.Context, hash string, at time.Time) error {
	_, err := store.db.Exec(ctx, `update oauth_tokens set rotated_at = $2 where token_hash = $1 and rotated_at is null`, hash, at)
	return err
}

// Retention after expiry keeps consumed codes and rotated refresh tokens long
// enough to detect replays, and revoked grants briefly for support.
const (
	codeRetention         = 24 * time.Hour
	revokedGrantRetention = 30 * 24 * time.Hour
	unusedClientRetention = 30 * 24 * time.Hour
)

func (store *Store) Cleanup(ctx context.Context, now time.Time) (application.CleanupResult, error) {
	var result application.CleanupResult
	steps := []struct {
		count *int64
		sql   string
		args  []any
	}{
		{&result.AuthorizationRequests, `delete from oauth_authorization_requests where expires_at < $1`, []any{now}},
		{&result.AuthorizationCodes, `delete from oauth_authorization_codes where expires_at < $1`, []any{now.Add(-codeRetention)}},
		{&result.Tokens, `delete from oauth_tokens where expires_at < $1`, []any{now}},
		// A grant dies when revoked for 30 days, when it outlives its maximum
		// lifetime, or when it was approved but never redeemed.
		{&result.Grants, `
			delete from oauth_grants g
			where g.revoked_at < $1
				or g.created_at < $2
				or (g.created_at < $3
					and not exists (select 1 from oauth_tokens t where t.grant_id = g.id)
					and not exists (select 1 from oauth_authorization_codes c where c.grant_id = g.id))`,
			[]any{now.Add(-revokedGrantRetention), now.Add(-domain.GrantMaxLifetime), now.Add(-codeRetention)}},
		{&result.MetadataDocuments, `delete from oauth_client_metadata_cache where expires_at < $1`, []any{now}},
		{&result.RegisteredClients, `
			delete from oauth_clients c
			where c.created_at < $1
				and not exists (select 1 from oauth_grants g where g.client_id = c.client_id)`,
			[]any{now.Add(-unusedClientRetention)}},
	}
	for _, step := range steps {
		tag, err := store.db.Exec(ctx, step.sql, step.args...)
		if err != nil {
			return result, err
		}
		*step.count = tag.RowsAffected()
	}
	return result, nil
}
