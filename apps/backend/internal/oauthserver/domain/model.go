package domain

import (
	"errors"
	"time"
)

var (
	ErrNotFound = errors.New("oauth record not found")
)

// Client is a validated public OAuth client, from a CIMD document or DCR.
type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// Host is the client_id host shown on the consent screen. Only CIMD clients
// have one; a DCR client_id is an opaque identifier.
func (client Client) Host() string {
	return ClientIDHost(client.ID)
}

// AuthorizationRequest is a validated /oauth/authorize request awaiting the
// user's decision.
type AuthorizationRequest struct {
	ID            string
	ClientID      string
	ClientName    string
	RedirectURI   string
	State         string
	CodeChallenge string
	Scopes        []Scope
	Resource      string
	ExpiresAt     time.Time
	ConsumedAt    *time.Time
}

// Pending reports whether the request can still be decided.
func (request AuthorizationRequest) Pending(now time.Time) bool {
	return request.ConsumedAt == nil && now.Before(request.ExpiresAt)
}

// AuthorizationCode is a single-use code bound to a grant.
type AuthorizationCode struct {
	Hash          string
	GrantID       int64
	ClientID      string
	UserID        int64
	RedirectURI   string
	CodeChallenge string
	Scopes        []Scope
	Resource      string
	ExpiresAt     time.Time
	ConsumedAt    *time.Time
}

// Grant is one approved authorization and the family of its tokens.
type Grant struct {
	ID         int64
	UserID     int64
	ClientID   string
	ClientName string
	Scopes     []Scope
	Resource   string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
}

// Token is a stored access or refresh token.
type Token struct {
	Hash      string
	Kind      TokenKind
	GrantID   int64
	Scopes    []Scope
	ExpiresAt time.Time
	RevokedAt *time.Time
	RotatedAt *time.Time
	CreatedAt time.Time
}

// Usable reports whether the token is neither revoked, rotated nor expired.
func (token Token) Usable(now time.Time) bool {
	return token.RevokedAt == nil && token.RotatedAt == nil && now.Before(token.ExpiresAt)
}
