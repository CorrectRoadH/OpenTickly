package bootstrap

import (
	"errors"
	"net/http"
	"strconv"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	identityapplication "opentoggl/backend/apps/backend/internal/identity/application"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	oauthapplication "opentoggl/backend/apps/backend/internal/oauthserver/application"
	oauthdomain "opentoggl/backend/apps/backend/internal/oauthserver/domain"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

// oauthCrossOrigin rejects cross-origin browser requests (Sec-Fetch-Site and
// Origin), including same-site subdomains that SameSite=Lax cookies allow.
var oauthCrossOrigin = http.NewCrossOriginProtection()

func (server *webOpenAPIServer) GetOauthAuthorizationRequest(ctx *echo.Context, id string) error {
	if _, ok, err := server.oauthSessionUser(ctx); !ok {
		return err
	}
	request, err := server.handlers.oauthApp.PendingAuthorizationRequest(ctx.Request().Context(), id)
	if err != nil {
		return writeOAuthWebError(ctx, err)
	}
	noStoreOAuth(ctx)
	return ctx.JSON(http.StatusOK, webapi.OAuthAuthorizationRequest{
		ClientName:   request.ClientName,
		ClientHost:   optionalHost(request.ClientHost),
		RedirectHost: request.RedirectHost,
		Scopes:       webScopes(request.Scopes),
		ExpiresAt:    request.ExpiresAt,
	})
}

func (server *webOpenAPIServer) ApproveOauthAuthorizationRequest(ctx *echo.Context, id string) error {
	user, ok, err := server.oauthMutationUser(ctx)
	if !ok {
		return err
	}
	redirect, err := server.handlers.oauthApp.ApproveAuthorizationRequest(ctx.Request().Context(), id, user.ID)
	return writeOAuthDecision(ctx, redirect, err)
}

func (server *webOpenAPIServer) DenyOauthAuthorizationRequest(ctx *echo.Context, id string) error {
	if _, ok, err := server.oauthMutationUser(ctx); !ok {
		return err
	}
	redirect, err := server.handlers.oauthApp.DenyAuthorizationRequest(ctx.Request().Context(), id)
	return writeOAuthDecision(ctx, redirect, err)
}

func (server *webOpenAPIServer) ListOauthGrants(ctx *echo.Context) error {
	user, ok, err := server.oauthSessionUser(ctx)
	if !ok {
		return err
	}
	grants, err := server.handlers.oauthApp.ListGrants(ctx.Request().Context(), user.ID)
	if err != nil {
		return writeOAuthWebError(ctx, err)
	}
	body := make(webapi.OAuthGrantList, 0, len(grants))
	for _, grant := range grants {
		body = append(body, webapi.OAuthGrant{
			Id:         strconv.FormatInt(grant.ID, 10),
			ClientName: grant.ClientName,
			ClientHost: optionalHost(oauthdomain.ClientIDHost(grant.ClientID)),
			Scopes:     webScopes(grant.Scopes),
			CreatedAt:  grant.CreatedAt,
			LastUsedAt: grant.LastUsedAt,
		})
	}
	noStoreOAuth(ctx)
	return ctx.JSON(http.StatusOK, body)
}

func (server *webOpenAPIServer) RevokeOauthGrant(ctx *echo.Context, id string) error {
	user, ok, err := server.oauthMutationUser(ctx)
	if !ok {
		return err
	}
	grantID, parseErr := strconv.ParseInt(id, 10, 64)
	if parseErr != nil || grantID <= 0 {
		return writeOAuthWebError(ctx, oauthapplication.ErrGrantNotFound)
	}
	if err := server.handlers.oauthApp.RevokeGrant(ctx.Request().Context(), user.ID, grantID); err != nil {
		return writeOAuthWebError(ctx, err)
	}
	return ctx.NoContent(http.StatusNoContent)
}

// oauthMutationUser applies cross-origin protection before resolving the session.
func (server *webOpenAPIServer) oauthMutationUser(ctx *echo.Context) (identityapplication.UserSnapshot, bool, error) {
	if err := oauthCrossOrigin.Check(ctx.Request()); err != nil {
		noStoreOAuth(ctx)
		return identityapplication.UserSnapshot{}, false, ctx.JSON(http.StatusForbidden, webapi.OAuthWebError{
			Code: "cross_origin_request", Message: "Cross-origin requests are not allowed.",
		})
	}
	return server.oauthSessionUser(ctx)
}

// oauthSessionUser resolves the active session user. When ok is false the
// 401/500 response has been written and err is the write result.
func (server *webOpenAPIServer) oauthSessionUser(ctx *echo.Context) (identityapplication.UserSnapshot, bool, error) {
	user, err := server.handlers.identityApp.ResolveCurrentUser(ctx.Request().Context(), sessionID(ctx))
	switch {
	case err == nil:
		return user, true, nil
	case errors.Is(err, identityapplication.ErrSessionNotFound),
		errors.Is(err, identitydomain.ErrInvalidCredentials),
		errors.Is(err, identitydomain.ErrUserNotFound),
		errors.Is(err, identitydomain.ErrUserDeactivated),
		errors.Is(err, identitydomain.ErrUserDeleted):
		noStoreOAuth(ctx)
		return user, false, ctx.JSON(http.StatusUnauthorized, webapi.OAuthWebError{Code: "unauthorized", Message: "Sign in to continue."})
	default:
		return user, false, writeOAuthWebError(ctx, err)
	}
}

func writeOAuthDecision(ctx *echo.Context, redirect string, err error) error {
	if err != nil {
		return writeOAuthWebError(ctx, err)
	}
	noStoreOAuth(ctx)
	return ctx.JSON(http.StatusOK, webapi.OAuthAuthorizationDecision{RedirectTo: redirect})
}

func writeOAuthWebError(ctx *echo.Context, err error) error {
	noStoreOAuth(ctx)
	switch {
	case errors.Is(err, oauthapplication.ErrRequestNotFound):
		return ctx.JSON(http.StatusNotFound, webapi.OAuthWebError{Code: "authorization_request_not_found", Message: "This authorization request is no longer valid. Start connecting from the application again."})
	case errors.Is(err, oauthapplication.ErrGrantNotFound):
		return ctx.JSON(http.StatusNotFound, webapi.OAuthWebError{Code: "oauth_grant_not_found", Message: "This connected app was not found."})
	case errors.Is(err, oauthapplication.ErrUnavailable):
		return ctx.JSON(http.StatusServiceUnavailable, webapi.OAuthWebError{Code: "oauth_unavailable", Message: "OAuth is not available until the administrator configures the site URL."})
	default:
		ctx.Logger().Error("oauth web request failed", "error", err.Error())
		return ctx.JSON(http.StatusInternalServerError, webapi.OAuthWebError{Code: "internal_error", Message: "Internal Server Error"})
	}
}

func noStoreOAuth(ctx *echo.Context) {
	ctx.Response().Header().Set("Cache-Control", "no-store")
}

func optionalHost(host string) *string {
	if host == "" {
		return nil
	}
	return lo.ToPtr(host)
}

func webScopes(scopes []oauthdomain.Scope) []webapi.OAuthScope {
	result := make([]webapi.OAuthScope, len(scopes))
	for i, scope := range scopes {
		result[i] = webapi.OAuthScope(scope)
	}
	return result
}
