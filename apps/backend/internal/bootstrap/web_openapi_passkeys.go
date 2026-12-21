package bootstrap

import (
	"net/http"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	identityweb "opentoggl/backend/apps/backend/internal/identity/transport/http/web"

	"github.com/labstack/echo/v5"
)

func (server *webOpenAPIServer) BeginWebPasskeyLogin(ctx *echo.Context) error {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	if err := server.handlers.authLimiter.allowLoginIP(ctx); err != nil {
		return err
	}
	return writePasskeyResponse(ctx, server.handlers.identity.BeginPasskeyLogin(ctx.Request().Context()))
}

func (server *webOpenAPIServer) FinishWebPasskeyLogin(ctx *echo.Context) error {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	if err := server.handlers.authLimiter.allowTwoFactorLoginIP(ctx); err != nil {
		return err
	}
	var request webapi.PasskeyLoginFinishRequest
	if err := ctx.Bind(&request); err != nil {
		return badPasskeyRequest(ctx)
	}
	if err := server.handlers.authLimiter.allowTwoFactorLoginChallenge(ctx, request.ChallengeToken); err != nil {
		return err
	}
	return server.handlers.writeIdentityResponse(ctx, server.handlers.identity.FinishPasskeyLogin(ctx.Request().Context(), request))
}

func (server *webOpenAPIServer) ListWebPasskeys(ctx *echo.Context) error {
	return writePasskeyResponse(ctx, server.handlers.identity.ListPasskeys(ctx.Request().Context(), sessionID(ctx)))
}

func (server *webOpenAPIServer) BeginWebPasskeyRegistration(ctx *echo.Context) error {
	if err := server.allowTwoFactorManage(ctx); err != nil {
		return err
	}
	return writePasskeyResponse(ctx, server.handlers.identity.BeginPasskeyRegistration(ctx.Request().Context(), sessionID(ctx)))
}

func (server *webOpenAPIServer) FinishWebPasskeyRegistration(ctx *echo.Context) error {
	if err := server.allowTwoFactorManage(ctx); err != nil {
		return err
	}
	var request webapi.PasskeyRegisterFinishRequest
	if err := ctx.Bind(&request); err != nil {
		return badPasskeyRequest(ctx)
	}
	return writePasskeyResponse(ctx, server.handlers.identity.FinishPasskeyRegistration(ctx.Request().Context(), sessionID(ctx), request))
}

func (server *webOpenAPIServer) RenameWebPasskey(ctx *echo.Context, passkeyId int) error {
	if err := server.allowTwoFactorManage(ctx); err != nil {
		return err
	}
	var request webapi.PasskeyRenameRequest
	if err := ctx.Bind(&request); err != nil {
		return badPasskeyRequest(ctx)
	}
	return writePasskeyResponse(ctx, server.handlers.identity.RenamePasskey(ctx.Request().Context(), sessionID(ctx), int64(passkeyId), request))
}

func (server *webOpenAPIServer) DeleteWebPasskey(ctx *echo.Context, passkeyId int) error {
	if err := server.allowTwoFactorManage(ctx); err != nil {
		return err
	}
	return writePasskeyResponse(ctx, server.handlers.identity.DeletePasskey(ctx.Request().Context(), sessionID(ctx), int64(passkeyId)))
}

func writePasskeyResponse(ctx *echo.Context, response identityweb.Response) error {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	if response.StatusCode == http.StatusNoContent {
		return ctx.NoContent(http.StatusNoContent)
	}
	return ctx.JSON(response.StatusCode, response.Body)
}

func badPasskeyRequest(ctx *echo.Context) error {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	return ctx.JSON(http.StatusBadRequest, webapi.PasskeyError{Code: "bad_request", Message: "Bad Request"})
}
