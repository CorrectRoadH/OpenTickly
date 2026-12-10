package application

import (
	"context"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

// ListGrants returns the user's active grants that have issued tokens.
func (service *Service) ListGrants(ctx context.Context, userID int64) ([]domain.Grant, error) {
	return service.store.ListActiveGrants(ctx, userID, service.now())
}

// RevokeGrant revokes one of the user's grants and all of its tokens.
func (service *Service) RevokeGrant(ctx context.Context, userID, grantID int64) error {
	revoked, err := service.store.RevokeUserGrant(ctx, userID, grantID, service.now())
	if err != nil {
		return err
	}
	if !revoked {
		return ErrGrantNotFound
	}
	return nil
}

// RevokeUserGrants revokes every grant of a user. Identity calls it when the
// password changes, 2FA is enabled or disabled, or the account is deactivated.
func (service *Service) RevokeUserGrants(ctx context.Context, userID int64) error {
	return service.store.RevokeUserGrants(ctx, userID, service.now())
}
