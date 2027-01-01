package bootstrap

import (
	"net/http"

	catalogpublicapi "opentoggl/backend/apps/backend/internal/catalog/transport/http/public-api"
	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	identitypublicapi "opentoggl/backend/apps/backend/internal/identity/transport/http/public-api"

	"github.com/labstack/echo/v5"
)

type meWithRelatedDataResponse struct {
	identitypublicapi.CurrentUserResponse
	catalogpublicapi.RelatedData
	TimeEntries []publictrackapi.GithubComTogglTogglApiInternalModelsTimeEntry `json:"time_entries,omitempty"`
	Workspaces  []publictrackapi.WorkspaceWithActiveProjectCount               `json:"workspaces,omitempty"`
}

func (server *publicTrackOpenAPIServer) getMeWithRelatedData(ctx *echo.Context) error {
	user, err := server.identity.PublicTrackMe(ctx)
	if err != nil {
		return err
	}
	related, err := server.catalog.PublicTrackRelatedData(ctx)
	if err != nil {
		return err
	}
	timeEntries, err := server.tracking.PublicTrackRecentTimeEntries(ctx)
	if err != nil {
		return err
	}
	workspaces, err := server.tenant.PublicTrackWorkspaces(ctx)
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, meWithRelatedDataResponse{
		CurrentUserResponse: user,
		RelatedData:         related,
		TimeEntries:         timeEntries,
		Workspaces:          workspaces,
	})
}
