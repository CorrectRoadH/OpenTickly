package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"
)

const (
	AccessTokenPrefix  = "otk_at_"
	RefreshTokenPrefix = "otk_rt_"

	AccessTokenLifetime      = time.Hour
	RefreshTokenIdleLifetime = 30 * 24 * time.Hour
	GrantMaxLifetime         = 180 * 24 * time.Hour
	AuthorizationCodeTTL     = 60 * time.Second
	AuthorizationRequestTTL  = 10 * time.Minute
)

// TokenKind distinguishes the two kinds of stored token.
type TokenKind string

const (
	TokenKindAccess  TokenKind = "access"
	TokenKindRefresh TokenKind = "refresh"
)

// NewSecret returns 32 random bytes encoded as unpadded base64url.
func NewSecret() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

// NewToken returns a new opaque token of the given kind.
func NewToken(kind TokenKind) (string, error) {
	secret, err := NewSecret()
	if err != nil {
		return "", err
	}
	if kind == TokenKindAccess {
		return AccessTokenPrefix + secret, nil
	}
	return RefreshTokenPrefix + secret, nil
}

// HashSecret is the stored form of codes and tokens: SHA-256, hex encoded.
func HashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// IsAccessToken reports whether a bearer credential is an OAuth access token.
func IsAccessToken(token string) bool {
	return strings.HasPrefix(token, AccessTokenPrefix)
}

// RefreshTokenExpiry is 30 days from now, capped at 180 days from the grant.
func RefreshTokenExpiry(now, grantCreatedAt time.Time) time.Time {
	idle := now.Add(RefreshTokenIdleLifetime)
	limit := grantCreatedAt.Add(GrantMaxLifetime)
	if idle.After(limit) {
		return limit
	}
	return idle
}
