// Package postgres is the PostgreSQL store of the OAuth authorization server.
package postgres

import (
	"context"
	"errors"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/oauthserver/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store implements application.Store. Outside InTx each call runs on the pool.
type Store struct {
	pool *pgxpool.Pool
	db   querier
}

var _ application.Store = (*Store)(nil)

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, db: pool}
}

func (store *Store) InTx(ctx context.Context, fn func(application.Tx) error) error {
	return pgx.BeginFunc(ctx, store.pool, func(tx pgx.Tx) error {
		return fn(&Store{pool: store.pool, db: tx})
	})
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

func (store *Store) InsertRegisteredClient(ctx context.Context, client domain.Client, createdAt time.Time) error {
	_, err := store.db.Exec(ctx, `
		insert into oauth_clients (client_id, client_name, redirect_uris, created_at)
		values ($1, $2, $3, $4)`, client.ID, client.Name, client.RedirectURIs, createdAt)
	return err
}

func (store *Store) RegisteredClient(ctx context.Context, clientID string) (domain.Client, error) {
	var client domain.Client
	err := store.db.QueryRow(ctx, `
		select client_id, client_name, redirect_uris from oauth_clients where client_id = $1`,
		clientID).Scan(&client.ID, &client.Name, &client.RedirectURIs)
	return client, notFound(err)
}

func (store *Store) CachedClientMetadata(ctx context.Context, clientID string, now time.Time) ([]byte, error) {
	var document []byte
	err := store.db.QueryRow(ctx, `
		select document from oauth_client_metadata_cache where client_id = $1 and expires_at > $2`,
		clientID, now).Scan(&document)
	return document, notFound(err)
}

func (store *Store) PutClientMetadata(ctx context.Context, clientID string, document []byte, fetchedAt, expiresAt time.Time) error {
	_, err := store.db.Exec(ctx, `
		insert into oauth_client_metadata_cache (client_id, document, fetched_at, expires_at)
		values ($1, $2::jsonb, $3, $4)
		on conflict (client_id) do update
		set document = excluded.document, fetched_at = excluded.fetched_at, expires_at = excluded.expires_at`,
		clientID, string(document), fetchedAt, expiresAt)
	return err
}

func (store *Store) InsertAuthorizationRequest(ctx context.Context, request domain.AuthorizationRequest) error {
	_, err := store.db.Exec(ctx, `
		insert into oauth_authorization_requests
			(id, client_id, client_name, redirect_uri, state, code_challenge, scopes, resource, expires_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		request.ID, request.ClientID, request.ClientName, request.RedirectURI, request.State,
		request.CodeChallenge, domain.ScopeStrings(request.Scopes), request.Resource, request.ExpiresAt)
	return err
}

const authorizationRequestColumns = `id, client_id, client_name, redirect_uri, state, code_challenge, scopes, resource, expires_at, consumed_at`

func (store *Store) AuthorizationRequest(ctx context.Context, id string) (domain.AuthorizationRequest, error) {
	return scanAuthorizationRequest(store.db.QueryRow(ctx,
		`select `+authorizationRequestColumns+` from oauth_authorization_requests where id = $1`, id))
}

func (store *Store) AuthorizationRequestForUpdate(ctx context.Context, id string) (domain.AuthorizationRequest, error) {
	return scanAuthorizationRequest(store.db.QueryRow(ctx,
		`select `+authorizationRequestColumns+` from oauth_authorization_requests where id = $1 for update`, id))
}

func scanAuthorizationRequest(row pgx.Row) (domain.AuthorizationRequest, error) {
	var request domain.AuthorizationRequest
	var scopes []string
	err := row.Scan(&request.ID, &request.ClientID, &request.ClientName, &request.RedirectURI, &request.State,
		&request.CodeChallenge, &scopes, &request.Resource, &request.ExpiresAt, &request.ConsumedAt)
	request.Scopes = domain.ScopesFromStrings(scopes)
	return request, notFound(err)
}

func (store *Store) ConsumeAuthorizationRequest(ctx context.Context, id string, at time.Time) error {
	_, err := store.db.Exec(ctx, `update oauth_authorization_requests set consumed_at = $2 where id = $1`, id, at)
	return err
}

func (store *Store) InsertAuthorizationCode(ctx context.Context, code domain.AuthorizationCode) error {
	_, err := store.db.Exec(ctx, `
		insert into oauth_authorization_codes
			(code_hash, grant_id, client_id, user_id, redirect_uri, code_challenge, scopes, resource, expires_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		code.Hash, code.GrantID, code.ClientID, code.UserID, code.RedirectURI, code.CodeChallenge,
		domain.ScopeStrings(code.Scopes), code.Resource, code.ExpiresAt)
	return err
}

func (store *Store) AuthorizationCodeForUpdate(ctx context.Context, hash string) (domain.AuthorizationCode, error) {
	var code domain.AuthorizationCode
	var scopes []string
	err := store.db.QueryRow(ctx, `
		select code_hash, grant_id, client_id, user_id, redirect_uri, code_challenge, scopes, resource, expires_at, consumed_at
		from oauth_authorization_codes where code_hash = $1 for update`, hash).
		Scan(&code.Hash, &code.GrantID, &code.ClientID, &code.UserID, &code.RedirectURI, &code.CodeChallenge,
			&scopes, &code.Resource, &code.ExpiresAt, &code.ConsumedAt)
	code.Scopes = domain.ScopesFromStrings(scopes)
	return code, notFound(err)
}

func (store *Store) ConsumeAuthorizationCode(ctx context.Context, hash string, at time.Time) error {
	_, err := store.db.Exec(ctx, `update oauth_authorization_codes set consumed_at = $2 where code_hash = $1`, hash, at)
	return err
}
