package publicapi

import (
	"net/http"
	"time"

	trackingapplication "opentoggl/backend/apps/backend/internal/tracking/application"

	"github.com/labstack/echo/v5"
)

// icalFeedWindow matches Toggl: the feed holds time entries of the last 14 days.
const icalFeedWindow = 14 * 24 * time.Hour

// GetIcal serves the iCalendar feed of the workspace user who owns the token.
// The endpoint has no other authentication: the token is the credential.
func (handler *Handler) GetIcal(ctx *echo.Context, token string) error {
	workspaceID, userID, err := handler.scope.ResolvePublicTrackICalFeed(ctx, token)
	if err != nil {
		return err
	}
	since := time.Now().UTC().Add(-icalFeedWindow)
	entries, err := handler.tracking.ListTimeEntries(ctx.Request().Context(), workspaceID, trackingapplication.ListTimeEntriesFilter{
		UserID:      userID,
		WorkspaceID: workspaceID,
		StartDate:   &since,
	})
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	ctx.Response().Header().Set("Cache-Control", "private, no-cache")
	return ctx.Blob(http.StatusOK, "text/calendar; charset=utf-8", []byte(renderICalendar(entries)))
}
