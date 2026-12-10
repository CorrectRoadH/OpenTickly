package application

import (
	"context"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

// lastUsedResolution limits how often verification writes last_used_at.
const lastUsedResolution = 5 * time.Minute

// AccessTokenInfo describes a verified access token.
type AccessTokenInfo struct {
	UserID    int64
	Scopes    []domain.Scope
	ExpiresAt time.Time
}

// VerifyAccessToken checks an otk_at_ token for the /mcp resource. ok is false
// for unknown, expired, or revoked tokens, a foreign resource, or a user who
// can no longer sign in.
func (service *Service) VerifyAccessToken(ctx context.Context, token string) (AccessTokenInfo, bool, error) {
	site, err := service.Site(ctx)
	if err != nil {
		return AccessTokenInfo{}, false, nil
	}
	if !domain.IsAccessToken(token) {
		return AccessTokenInfo{}, false, nil
	}
	now := service.now()
	stored, err := service.store.Token(ctx, domain.HashSecret(token))
	if err == domain.ErrNotFound {
		return AccessTokenInfo{}, false, nil
	}
	if err != nil {
		return AccessTokenInfo{}, false, err
	}
	if stored.Kind != domain.TokenKindAccess || !stored.Usable(now) {
		return AccessTokenInfo{}, false, nil
	}
	grant, err := service.store.Grant(ctx, stored.GrantID)
	if err != nil {
		return AccessTokenInfo{}, false, err
	}
	if grant.RevokedAt != nil || grant.Resource != site.Resource() {
		return AccessTokenInfo{}, false, nil
	}
	active, err := service.users.IsActiveUser(ctx, grant.UserID)
	if err != nil || !active {
		return AccessTokenInfo{}, false, err
	}
	if grant.LastUsedAt == nil || now.Sub(*grant.LastUsedAt) >= lastUsedResolution {
		if err := service.store.TouchGrant(ctx, grant.ID, now); err != nil {
			return AccessTokenInfo{}, false, err
		}
	}
	return AccessTokenInfo{UserID: grant.UserID, Scopes: stored.Scopes, ExpiresAt: stored.ExpiresAt}, true, nil
}
