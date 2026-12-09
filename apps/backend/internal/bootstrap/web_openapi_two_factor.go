package bootstrap

import (
	"context"
	"net/http"
	"strconv"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	identityweb "opentoggl/backend/apps/backend/internal/identity/transport/http/web"

	"github.com/labstack/echo/v5"
)

func (server *webOpenAPIServer) LoginWebUserTwoFactor(ctx *echo.Context) error {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	if err := server.handlers.authLimiter.allowTwoFactorLoginIP(ctx); err != nil {
		return err
	}
	var request webapi.TwoFactorLoginRequest
	if err := ctx.Bind(&request); err != nil {
		return badTwoFactorRequest(ctx)
	}
	if err := server.handlers.authLimiter.allowTwoFactorLoginChallenge(ctx, request.ChallengeToken); err != nil {
		return err
	}
	return server.handlers.writeIdentityResponse(ctx, server.handlers.identity.LoginTwoFactor(ctx.Request().Context(), request))
}

func (server *webOpenAPIServer) GetWebTwoFactorStatus(ctx *echo.Context) error {
	return writeTwoFactorManagementResponse(ctx, server.handlers.identity.GetTwoFactorStatus(ctx.Request().Context(), sessionID(ctx)))
}

func (server *webOpenAPIServer) SetupWebTwoFactor(ctx *echo.Context) error {
	return twoFactorRequest(server, ctx, server.handlers.identity.SetupTwoFactor)
}

func (server *webOpenAPIServer) EnableWebTwoFactor(ctx *echo.Context) error {
	return twoFactorRequest(server, ctx, server.handlers.identity.EnableTwoFactor)
}

func (server *webOpenAPIServer) DisableWebTwoFactor(ctx *echo.Context) error {
	return twoFactorRequest(server, ctx, server.handlers.identity.DisableTwoFactor)
}

func (server *webOpenAPIServer) RegenerateWebTwoFactorRecoveryCodes(ctx *echo.Context) error {
	return twoFactorRequest(server, ctx, server.handlers.identity.RegenerateTwoFactorRecoveryCodes)
}

func (server *webOpenAPIServer) allowTwoFactorManage(ctx *echo.Context) error {
	sid := sessionID(ctx)
	actorKey := ""
	if sid != "" {
		if user, err := server.handlers.identityApp.ResolveCurrentUser(ctx.Request().Context(), sid); err == nil {
			actorKey = "user:" + strconv.FormatInt(user.ID, 10)
		} else {
			actorKey = "session:" + rateLimitKeyHash(sid)
		}
	}
	return server.handlers.authLimiter.allowTwoFactorManage(ctx, actorKey)
}

func twoFactorRequest[Request any](server *webOpenAPIServer, ctx *echo.Context, handle func(context.Context, string, Request) identityweb.Response) error {
	if err := server.allowTwoFactorManage(ctx); err != nil {
		return err
	}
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
