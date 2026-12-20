package publicapi

import (
	"context"
	"net/http"

	membershipapplication "opentoggl/backend/apps/backend/internal/membership/application"

	"github.com/labstack/echo/v5"
)

// PostWorkspaceIcalToggle switches the caller's iCal feed in the workspace on
// or off and returns the resulting feed URL ("" when off).
func (handler *Handler) PostWorkspaceIcalToggle(ctx *echo.Context) error {
	return handler.changeICalFeed(ctx, (*membershipapplication.Service).ToggleWorkspaceICalFeed)
}

// PostWorkspaceIcalReset rotates the caller's iCal feed token and returns the
// resulting feed URL ("" when the feed is off).
func (handler *Handler) PostWorkspaceIcalReset(ctx *echo.Context) error {
	return handler.changeICalFeed(ctx, (*membershipapplication.Service).ResetWorkspaceICalFeed)
}

func (handler *Handler) changeICalFeed(
	ctx *echo.Context,
	change func(*membershipapplication.Service, context.Context, int64, int64) (membershipapplication.WorkspaceICalFeed, error),
) error {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	workspaceID, ok := parsePathID(ctx, "workspace_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Workspace not found")
	}
	if err := handler.scope.RequirePublicTrackWorkspace(ctx, workspaceID); err != nil {
		return err
	}
	feed, err := change(handler.membership, ctx.Request().Context(), workspaceID, user.ID)
	if err != nil {
		return writeMembershipError(err)
	}
	return ctx.JSON(http.StatusOK, feed.URL)
}
