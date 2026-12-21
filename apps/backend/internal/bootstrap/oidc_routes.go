package bootstrap

import (
	"errors"
	"net/http"

	httpapp "opentoggl/backend/apps/backend/internal/http"
	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	identityapplication "opentoggl/backend/apps/backend/internal/identity/application"
	instanceadminapplication "opentoggl/backend/apps/backend/internal/instance-admin/application"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/labstack/echo/v5"
	"golang.org/x/oauth2"
)

// newOIDCRoutes registers the instance-level OpenID Connect browser endpoints.
func newOIDCRoutes(handlers *routeHandlers) httpapp.RouteRegistrar {
	return func(server *echo.Echo) {
		server.GET(instanceadminapplication.OIDCLoginPath, handlers.oidcLogin)
		server.GET(instanceadminapplication.OIDCCallbackPath, handlers.oidcCallback)
	}
}

// ssoProviders is the public view the login page uses to render the button.
func (handlers *routeHandlers) ssoProviders(ctx *echo.Context) error {
	samlResponseHeaders(ctx)
	config, err := handlers.oidcConfig.GetOIDCConfig(ctx.Request().Context())
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	provider := webapi.InstanceOidcProvider{Enabled: config.LoginReady(), LoginPath: instanceadminapplication.OIDCLoginPath}
	if provider.Enabled {
		provider.ProviderName = config.DisplayName()
	}
	return ctx.JSON(http.StatusOK, webapi.SsoProviders{
		Oidc:     provider,
		Passkeys: &webapi.PasskeysProvider{Enabled: handlers.identityApp.PasskeysAvailable(ctx.Request().Context())},
	})
}

func (handlers *routeHandlers) oidcLogin(ctx *echo.Context) error {
	config, err := handlers.oidcConfig.GetOIDCConfig(ctx.Request().Context())
	if err != nil || !config.LoginReady() {
		return ctx.Redirect(http.StatusFound, oidcLoginErrorRedirect+"configuration_changed")
	}
	target, err := handlers.startOIDCFlow(ctx, config)
	if err != nil {
		ctx.Logger().Error("oidc login start failed", "error", err)
		return ctx.Redirect(http.StatusFound, oidcLoginErrorRedirect+"unavailable")
	}
	return ctx.Redirect(http.StatusFound, target)
}

type oidcIDTokenClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Zoneinfo      string `json:"zoneinfo"`
}

func (handlers *routeHandlers) oidcCallback(ctx *echo.Context) error {
	samlResponseHeaders(ctx)
	fail := func(code string) error { return ctx.Redirect(http.StatusSeeOther, oidcLoginErrorRedirect+code) }
	requestCtx := ctx.Request().Context()

	pending, err := handlers.consumeOIDCFlow(ctx)
	if err != nil {
		return fail("invalid_callback")
	}
	if ctx.QueryParam("error") != "" || ctx.QueryParam("code") == "" {
		return fail("verification_failed")
	}
	config, err := handlers.oidcConfig.GetOIDCConfig(requestCtx)
	if err != nil || !config.LoginReady() || config.Revision != pending.Revision {
		return fail("configuration_changed")
	}
	provider, err := handlers.oidcProviders.forConfig(requestCtx, config)
	if err != nil {
		ctx.Logger().Warn("oidc provider discovery failed", "error", err)
		return fail("unavailable")
	}
	// Token exchange and JWKS refreshes must use the hardened client too.
	providerCtx := handlers.oidcProviders.clientContext(requestCtx)
	oauth := handlers.oidcOAuthConfig(provider, config, instanceadminapplication.OIDCRedirectURL(handlers.samlBaseURL(ctx)))
	token, err := oauth.Exchange(providerCtx, ctx.QueryParam("code"), oauth2.VerifierOption(pending.PKCEVerifier))
	if err != nil {
		ctx.Logger().Warn("oidc code exchange failed", "error", err)
		return fail("verification_failed")
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return fail("verification_failed")
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: config.ClientID, SupportedSigningAlgs: oidcSigningAlgorithms})
	idToken, err := verifier.Verify(providerCtx, rawIDToken)
	if err != nil || idToken.Nonce != pending.Nonce {
		return fail("verification_failed")
	}
	var claims oidcIDTokenClaims
	if err := idToken.Claims(&claims); err != nil {
		return fail("verification_failed")
	}
	identity := identityapplication.OIDCIdentity{
		Issuer:         idToken.Issuer,
		ConfigRevision: pending.Revision,
		Subject:        idToken.Subject,
		Email:          claims.Email,
		EmailVerified:  claims.EmailVerified,
		FullName:       claims.Name,
		Timezone:       claims.Zoneinfo,
	}
	policy := identityapplication.OIDCPolicy{AutoProvision: config.AutoProvision, AllowedEmailDomains: config.AllowedEmailDomains}
	result, err := handlers.identityApp.LoginOrProvisionOIDC(requestCtx, identity, policy)
	if err != nil {
		ctx.Logger().Info("oidc login rejected", "subject", oidcSubjectFingerprint(idToken.Subject), "error", err)
		return fail(oidcErrorCode(err))
	}
	setSessionCookie(ctx, result.Session.SessionID)
	return ctx.Redirect(http.StatusSeeOther, oidcLoginRedirectAfterAuth)
}

func oidcErrorCode(err error) string {
	switch {
	case errors.Is(err, identityapplication.ErrOIDCAccountNotFound):
		return "account_not_found"
	case errors.Is(err, identityapplication.ErrOIDCEmailNotAllowed):
		return "email_not_allowed"
	case errors.Is(err, identityapplication.ErrOIDCEmailUnverified):
		return "email_unverified"
	case errors.Is(err, identityapplication.ErrOIDCLinkNotAllowed):
		return "link_not_allowed"
	case errors.Is(err, identityapplication.ErrSSOBindingTaken):
		return "identity_taken"
	case errors.Is(err, identityapplication.ErrSSOConfigurationChanged):
		return "configuration_changed"
	default:
		return "verification_failed"
	}
}
