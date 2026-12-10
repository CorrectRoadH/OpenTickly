package application

import (
	"context"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

// SiteURLReader reads the instance site URL (the same setting SAML uses).
type SiteURLReader interface {
	ReadSiteURL(ctx context.Context) string
}

// FetchedDocument is a CIMD document and the cache lifetime its HTTP headers
// asked for (zero when the headers say nothing).
type FetchedDocument struct {
	Body     []byte
	CacheFor time.Duration
}

// ClientMetadataFetcher fetches Client ID Metadata Documents over the SSRF
// guarded HTTP client.
type ClientMetadataFetcher interface {
	Fetch(ctx context.Context, clientID string) (FetchedDocument, error)
}

// UserStatus reports whether a user may still authenticate (not deactivated,
// not deleted).
type UserStatus interface {
	IsActiveUser(ctx context.Context, userID int64) (bool, error)
}

// Store persists OAuth state. InTx runs fn in one database transaction.
type Store interface {
	Tx
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx is the set of persistence operations; the *ForUpdate reads lock the row.
type Tx interface {
	InsertRegisteredClient(ctx context.Context, client domain.Client, createdAt time.Time) error
	RegisteredClient(ctx context.Context, clientID string) (domain.Client, error)
	CachedClientMetadata(ctx context.Context, clientID string, now time.Time) ([]byte, error)
	PutClientMetadata(ctx context.Context, clientID string, document []byte, fetchedAt, expiresAt time.Time) error

	InsertAuthorizationRequest(ctx context.Context, request domain.AuthorizationRequest) error
	AuthorizationRequest(ctx context.Context, id string) (domain.AuthorizationRequest, error)
	AuthorizationRequestForUpdate(ctx context.Context, id string) (domain.AuthorizationRequest, error)
	ConsumeAuthorizationRequest(ctx context.Context, id string, at time.Time) error

	InsertGrant(ctx context.Context, grant domain.Grant) (int64, error)
	GrantForUpdate(ctx context.Context, id int64) (domain.Grant, error)
	TouchGrant(ctx context.Context, id int64, at time.Time) error
	RevokeGrant(ctx context.Context, id int64, at time.Time) error
	RevokeUserGrant(ctx context.Context, userID, grantID int64, at time.Time) (bool, error)
	RevokeUserGrants(ctx context.Context, userID int64, at time.Time) error
	ListActiveGrants(ctx context.Context, userID int64, now time.Time) ([]domain.Grant, error)

	InsertAuthorizationCode(ctx context.Context, code domain.AuthorizationCode) error
	AuthorizationCodeForUpdate(ctx context.Context, hash string) (domain.AuthorizationCode, error)
	ConsumeAuthorizationCode(ctx context.Context, hash string, at time.Time) error

	InsertToken(ctx context.Context, token domain.Token) error
	Token(ctx context.Context, hash string) (domain.Token, error)
	TokenForUpdate(ctx context.Context, hash string) (domain.Token, error)
	RotateToken(ctx context.Context, hash string, at time.Time) error
	Grant(ctx context.Context, id int64) (domain.Grant, error)

	Cleanup(ctx context.Context, now time.Time) (CleanupResult, error)
}

// CleanupResult counts rows removed by one maintenance pass.
type CleanupResult struct {
	AuthorizationRequests int64
	AuthorizationCodes    int64
	Tokens                int64
	Grants                int64
	MetadataDocuments     int64
	RegisteredClients     int64
}
