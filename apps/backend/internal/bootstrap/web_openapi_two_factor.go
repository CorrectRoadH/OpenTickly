package bootstrap

import (
	"context"
	"net/http"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	identityweb "opentoggl/backend/apps/backend/internal/identity/transport/http/web"

	"github.com/labstack/echo/v5"
)

func (server *webOpenAPIServer) LoginWebUserTwoFactor(ctx *echo.Context) error {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	var request webapi.TwoFactorLoginRequest
	if err := ctx.Bind(&request); err != nil {
		return badTwoFactorRequest(ctx)
	}
	return server.handlers.writeIdentityResponse(ctx, server.handlers.identity.LoginTwoFactor(ctx.Request().Context(), request))
}

func (server *webOpenAPIServer) GetWebTwoFactorStatus(ctx *echo.Context) error {
	return writeTwoFactorManagementResponse(ctx, server.handlers.identity.GetTwoFactorStatus(ctx.Request().Context(), sessionID(ctx)))
}

func (server *webOpenAPIServer) SetupWebTwoFactor(ctx *echo.Context) error {
	return twoFactorRequest(ctx, server.handlers.identity.SetupTwoFactor)
}

func (server *webOpenAPIServer) EnableWebTwoFactor(ctx *echo.Context) error {
	return twoFactorRequest(ctx, server.handlers.identity.EnableTwoFactor)
}

func (server *webOpenAPIServer) DisableWebTwoFactor(ctx *echo.Context) error {
	return twoFactorRequest(ctx, server.handlers.identity.DisableTwoFactor)
}

func (server *webOpenAPIServer) RegenerateWebTwoFactorRecoveryCodes(ctx *echo.Context) error {
	return twoFactorRequest(ctx, server.handlers.identity.RegenerateTwoFactorRecoveryCodes)
}

func twoFactorRequest[Request any](ctx *echo.Context, handle func(context.Context, string, Request) identityweb.Response) error {
	var request Request
	if err := ctx.Bind(&request); err != nil {
		return badTwoFactorRequest(ctx)
	}
	return writeTwoFactorManagementResponse(ctx, handle(ctx.Request().Context(), sessionID(ctx), request))
}

func writeTwoFactorManagementResponse(ctx *echo.Context, response identityweb.Response) error {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	if response.StatusCode == http.StatusNoContent {
		return ctx.NoContent(http.StatusNoContent)
	}
	return ctx.JSON(response.StatusCode, response.Body)
}

func badTwoFactorRequest(ctx *echo.Context) error {
	return ctx.JSON(http.StatusBadRequest, webapi.TwoFactorError{Code: "bad_request", Message: "Bad Request"})
}
