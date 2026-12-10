package admin

import (
	"context"
	"errors"
	"net/http"
	"time"

	adminapi "opentoggl/backend/apps/backend/internal/http/generated/admin"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	"opentoggl/backend/apps/backend/internal/instance-admin/application"
	"opentoggl/backend/apps/backend/internal/instance-admin/domain"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

func (h *Handler) GetInstanceOidcConfig(ctx *echo.Context) error {
	cfg, err := h.service.GetOIDCConfig(ctx.Request().Context())
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	return h.writeOIDCConfig(ctx, cfg)
}

func (h *Handler) UpdateInstanceOidcConfig(ctx *echo.Context) error {
	var req adminapi.UpdateInstanceOidcConfigRequest
	if err := ctx.Bind(&req); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}
	cfg, err := h.service.UpdateOIDCConfig(ctx.Request().Context(), application.OIDCConfigUpdate{
		Revision:            req.Revision,
		Enabled:             req.Enabled,
		ProviderName:        req.ProviderName,
		IssuerURL:           req.IssuerUrl,
		ClientID:            req.ClientId,
		ClientSecret:        req.ClientSecret,
		AllowedEmailDomains: req.AllowedEmailDomains,
		AutoProvision:       req.AutoProvision,
		AllowAnyEmailDomain: req.AllowAnyEmailDomain,
	})
	var validation *domain.OIDCValidationError
	switch {
	case errors.As(err, &validation):
		return httperror.New(http.StatusBadRequest, validation.Error()).WithCause(err)
	case errors.Is(err, domain.ErrOIDCConfigConflict):
		return httperror.New(http.StatusConflict, "The single sign-on configuration was changed by someone else. Reload and try again.").WithCause(err)
	case err != nil:
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	return h.writeOIDCConfig(ctx, cfg)
}

// TestInstanceOidcConfig runs discovery and always answers 200 with the outcome
// in the payload, mirroring the SMTP test: reverse proxies replace 5xx bodies.
// A failure answers with a fixed message per class; the network cause names
// hosts the server can reach, so it is logged and never returned.
func (h *Handler) TestInstanceOidcConfig(ctx *echo.Context) error {
	var req adminapi.OidcDiscoveryRequest
	if err := ctx.Bind(&req); err != nil || req.IssuerUrl == "" {
		return httperror.New(http.StatusBadRequest, "Issuer URL required").WithCause(err)
	}
	reqCtx, cancel := context.WithTimeout(ctx.Request().Context(), 10*time.Second)
	defer cancel()
	discovery, err := h.service.DiscoverOIDCProvider(reqCtx, req.IssuerUrl)
	var validation *domain.OIDCValidationError
	if errors.As(err, &validation) {
		return httperror.New(http.StatusBadRequest, validation.Error()).WithCause(err)
	}
	if err != nil {
		ctx.Logger().Warn("oidc discovery test failed", "error", err)
		return ctx.JSON(http.StatusOK, adminapi.OidcDiscoveryResult{Ok: false, Message: oidcDiscoveryFailureMessage(err)})
	}
	return ctx.JSON(http.StatusOK, adminapi.OidcDiscoveryResult{
		Ok:                    true,
		Message:               "Provider metadata found.",
		Issuer:                lo.ToPtr(discovery.Issuer),
		AuthorizationEndpoint: lo.ToPtr(discovery.AuthorizationEndpoint),
		TokenEndpoint:         lo.ToPtr(discovery.TokenEndpoint),
		JwksUri:               lo.ToPtr(discovery.JWKSURI),
	})
}

func oidcDiscoveryFailureMessage(err error) string {
	switch {
	case errors.Is(err, application.ErrOIDCDiscoveryForbiddenTarget):
		return "The issuer resolves to a private or local network address, which is not allowed. A provider on a private network needs OPENTOGGL_OIDC_ALLOW_PRIVATE_TARGETS=true on the server."
	case errors.Is(err, application.ErrOIDCDiscoveryInsecureEndpoint):
		return "The provider metadata names an authorization, token or JWKS endpoint that is not an https URL."
	default:
		return "Could not load the provider metadata. Check the issuer URL exactly as the provider publishes it, including any trailing slash, and that the server can reach it."
	}
}

func (h *Handler) writeOIDCConfig(ctx *echo.Context, cfg domain.OIDCConfig) error {
	instance, err := h.service.GetInstanceConfig(ctx.Request().Context())
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	return ctx.JSON(http.StatusOK, adminapi.InstanceOidcConfig{
		Revision:               cfg.Revision,
		Enabled:                cfg.Enabled,
		ProviderName:           cfg.ProviderName,
		IssuerUrl:              cfg.IssuerURL,
		ClientId:               cfg.ClientID,
		ClientSecretConfigured: cfg.ClientSecret != "",
		AllowedEmailDomains:    lo.Ternary(cfg.AllowedEmailDomains == nil, []string{}, cfg.AllowedEmailDomains),
		AutoProvision:          cfg.AutoProvision,
		AllowAnyEmailDomain:    cfg.AllowAnyEmailDomain,
		RedirectUrl:            application.OIDCRedirectURL(instance.SiteURL),
		LoginUrl:               application.OIDCLoginPath,
		SiteUrlConfigured:      instance.SiteURL != "",
		UpdatedAt:              cfg.UpdatedAt,
	})
}
