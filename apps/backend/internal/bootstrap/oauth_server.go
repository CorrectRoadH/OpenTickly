package bootstrap

import (
	"context"
	"errors"
	"time"

	httpapp "opentoggl/backend/apps/backend/internal/http"
	identityapplication "opentoggl/backend/apps/backend/internal/identity/application"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	instanceadminapplication "opentoggl/backend/apps/backend/internal/instance-admin/application"
	mcpserver "opentoggl/backend/apps/backend/internal/mcp"
	oauthapplication "opentoggl/backend/apps/backend/internal/oauthserver/application"
	oauthdomain "opentoggl/backend/apps/backend/internal/oauthserver/domain"
	oauthcimd "opentoggl/backend/apps/backend/internal/oauthserver/infra/cimd"
	oauthpostgres "opentoggl/backend/apps/backend/internal/oauthserver/infra/postgres"
	oauthhttp "opentoggl/backend/apps/backend/internal/oauthserver/transport/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
)

const (
	oauthRegisterIPRateLimitBurst    = 10
	oauthRegisterIPRateLimitInterval = time.Minute
)

// identityActiveUsers lets the OAuth server ask identity whether a grant's
// user may still sign in. identity is set once the identity service exists,
// because identity in turn revokes OAuth grants.
type identityActiveUsers struct {
	identity *identityapplication.Service
}

func (users *identityActiveUsers) IsActiveUser(ctx context.Context, userID int64) (bool, error) {
	_, err := users.identity.ResolveUserByID(ctx, userID)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, identitydomain.ErrUserNotFound),
		errors.Is(err, identitydomain.ErrInvalidCredentials),
		errors.Is(err, identitydomain.ErrUserDeactivated),
		errors.Is(err, identitydomain.ErrUserDeleted):
		return false, nil
	default:
		return false, err
	}
}

func newOAuthService(pool *pgxpool.Pool, siteURL oauthapplication.SiteURLReader) (*oauthapplication.Service, *identityActiveUsers) {
	users := &identityActiveUsers{}
	return oauthapplication.NewService(oauthapplication.Config{
		Store:   oauthpostgres.NewStore(pool),
		SiteURL: siteURL,
		Fetcher: oauthcimd.NewFetcher(),
		Users:   users,
	}), users
}

// keyedLimiter adapts keyedRateLimiter to the OAuth transport's Limiter.
type keyedLimiter struct{ limiter *keyedRateLimiter }

func (adapter keyedLimiter) Allow(key string) (bool, error) { return adapter.limiter.allow(key) }

func newOAuthRoutes(handlers *routeHandlers) httpapp.RouteRegistrar {
	limiter := keyedLimiter{newKeyedRateLimiter(oauthRegisterIPRateLimitInterval, oauthRegisterIPRateLimitBurst, time.Hour)}
	handler := oauthhttp.NewHandler(handlers.oauthApp, limiter)
	return func(server *echo.Echo) { handler.Register(server) }
}

// oauthRevokingInstanceUsers revokes a user's OAuth grants when an instance
// admin disables the account.
type oauthRevokingInstanceUsers struct {
	instanceadminapplication.InstanceUserStore
	oauth *oauthapplication.Service
}

func (store oauthRevokingInstanceUsers) DisableUser(ctx context.Context, userID int64) error {
	if err := store.InstanceUserStore.DisableUser(ctx, userID); err != nil {
		return err
	}
	return store.oauth.RevokeUserGrants(ctx, userID)
}

// newMCPOAuth lets /mcp accept OAuth access tokens issued by this server.
func newMCPOAuth(handlers *routeHandlers) *mcpserver.OAuth {
	return &mcpserver.OAuth{
		Verify: func(ctx context.Context, token string) (int64, []string, time.Time, bool, error) {
			info, ok, err := handlers.oauthApp.VerifyAccessToken(ctx, token)
			if err != nil || !ok {
				return 0, nil, time.Time{}, false, err
			}
			return info.UserID, oauthdomain.ScopeStrings(info.Scopes), info.ExpiresAt, true, nil
		},
		ResourceMetadataURL: func(ctx context.Context) (string, bool) {
			site, err := handlers.oauthApp.Site(ctx)
			if err != nil {
				return "", false
			}
			return site.ProtectedResourceMetadataURL(), true
		},
	}
}
