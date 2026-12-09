package bootstrap

import (
	"errors"
	"net/http"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	identityapplication "opentoggl/backend/apps/backend/internal/identity/application"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	identityweb "opentoggl/backend/apps/backend/internal/identity/transport/http/web"
	tenantapplication "opentoggl/backend/apps/backend/internal/tenant/application"

	"github.com/labstack/echo/v5"
)

func (handlers *routeHandlers) register(ctx *echo.Context) error {
	var request identityweb.RegisterRequest
	if err := ctx.Bind(&request); err != nil {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	response := handlers.identity.Register(ctx.Request().Context(), request)
	if response.StatusCode == http.StatusCreated {
		if err := maybeBootstrapFirstUser(ctx.Request().Context(), handlers.pool, request.Email); err != nil {
			return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
	}
	return handlers.writeIdentityResponse(ctx, response)
}

func (handlers *routeHandlers) verifyEmail(ctx *echo.Context) error {
	var request struct {
		Token string `json:"token"`
	}
	if err := ctx.Bind(&request); err != nil || request.Token == "" {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	response := handlers.identity.VerifyEmail(ctx.Request().Context(), request.Token)
	return handlers.writeIdentityResponse(ctx, response)
}

func (handlers *routeHandlers) login(ctx *echo.Context) error {
	if err := handlers.authLimiter.allowLoginIP(ctx); err != nil {
		return err
	}
	var request identityweb.LoginRequest
	if err := ctx.Bind(&request); err != nil {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	if err := handlers.authLimiter.allowLoginAccount(ctx, request.Email); err != nil {
		return err
	}
	response := handlers.identity.Login(ctx.Request().Context(), request)
	if response.StatusCode == http.StatusAccepted {
		ctx.Response().Header().Set("Cache-Control", "no-store")
	}
	return handlers.writeIdentityResponse(ctx, response)
}

func (handlers *routeHandlers) logout(ctx *echo.Context) error {
	response := handlers.identity.Logout(ctx.Request().Context(), sessionID(ctx))
	return handlers.writeIdentityResponse(ctx, response)
}

func (handlers *routeHandlers) session(ctx *echo.Context) error {
	response := handlers.identity.GetSession(ctx.Request().Context(), sessionID(ctx))
	return handlers.writeIdentityResponse(ctx, response)
}

func (handlers *routeHandlers) updateSession(ctx *echo.Context) error {
	var request webapi.UpdateWebSessionRequest
	if err := ctx.Bind(&request); err != nil {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	if request.WorkspaceId <= 0 {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}

	user, err := handlers.identityApp.ResolveCurrentUser(ctx.Request().Context(), sessionID(ctx))
	if err != nil {
		switch {
		case errors.Is(err, identityapplication.ErrSessionNotFound),
			errors.Is(err, identitydomain.ErrUserDeactivated),
			errors.Is(err, identitydomain.ErrUserDeleted):
			return httperror.New(http.StatusForbidden, "Forbidden").WithCause(err)
		default:
			return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
	}

	workspaces, err := handlers.tenantApp.ListWorkspacesByUserID(ctx.Request().Context(), user.ID)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	var selectedWorkspace *tenantapplication.WorkspaceView
	for index := range workspaces {
		if int64(workspaces[index].ID) == int64(request.WorkspaceId) {
			selectedWorkspace = &workspaces[index]
			break
		}
	}
	if selectedWorkspace == nil {
		return httperror.New(http.StatusForbidden, "Forbidden").
			WithCause(errors.New("requested workspace is not accessible to the current user"))
	}

	if err := handlers.userHomes.Save(
		ctx.Request().Context(),
		user.ID,
		int64(selectedWorkspace.OrganizationID),
		int64(selectedWorkspace.ID),
	); err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	response := handlers.identity.GetSession(ctx.Request().Context(), sessionID(ctx))
	return handlers.writeIdentityResponse(ctx, response)
}
