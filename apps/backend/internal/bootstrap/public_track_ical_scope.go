package bootstrap

import (
	"errors"
	"net/http"

	"opentoggl/backend/apps/backend/internal/http/httperror"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	membershipapplication "opentoggl/backend/apps/backend/internal/membership/application"

	"github.com/labstack/echo/v5"
)

/*
ResolvePublicTrackICalFeed authenticates an iCal feed request by its token.
The token is the only credential, so a feed resolves only while it is enabled,
its owner is an active workspace member, and the owner's account is active.
Every rejected token gets the same 404, so the response does not tell which
check failed.
*/
func (handlers *routeHandlers) ResolvePublicTrackICalFeed(ctx *echo.Context, token string) (int64, int64, error) {
	notFound := func(cause error) error {
		return httperror.New(http.StatusNotFound, "Not found").WithCause(cause)
	}
	feed, err := handlers.membershipApp.ResolveWorkspaceICalFeedToken(ctx.Request().Context(), token)
	switch {
	case errors.Is(err, membershipapplication.ErrWorkspaceICalFeedNotFound):
		return 0, 0, notFound(err)
	case err != nil:
		return 0, 0, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	_, err = handlers.identityApp.ResolveUserByID(ctx.Request().Context(), feed.UserID)
	switch {
	case errors.Is(err, identitydomain.ErrUserNotFound),
		errors.Is(err, identitydomain.ErrInvalidCredentials),
		errors.Is(err, identitydomain.ErrUserDeactivated),
		errors.Is(err, identitydomain.ErrUserDeleted):
		return 0, 0, notFound(err)
	case err != nil:
		return 0, 0, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	return feed.WorkspaceID, feed.UserID, nil
}
