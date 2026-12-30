package bootstrap

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	"opentoggl/backend/apps/backend/internal/http/httperror"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

const (
	trackTimeEntriesPath          = "/time_entries"
	trackWorkspaceTimeEntriesPath = "/workspaces/{workspace_id}/time_entries"
)

func allowTrackTimeEntryCreationWithoutWorkspacePath(swagger *openapi3.T) {
	source := *swagger.Paths.Value(trackWorkspaceTimeEntriesPath).Post
	source.OperationID = "post-time-entries"
	source.Parameters = lo.Filter(source.Parameters, func(parameter *openapi3.ParameterRef, _ int) bool {
		return parameter.Value.In != openapi3.ParameterInPath
	})
	swagger.Paths.Set(trackTimeEntriesPath, &openapi3.PathItem{Post: &source})
}

func (server *publicTrackOpenAPIServer) PostTimeEntries(ctx *echo.Context) error {
	workspaceID, err := timeEntryBodyWorkspaceID(ctx.Request())
	if err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}
	if workspaceID == nil {
		return httperror.New(http.StatusBadRequest, "workspace_id is required")
	}
	ctx.SetPathValues(echo.PathValues{{Name: "workspace_id", Value: strconv.Itoa(*workspaceID)}})
	return server.tracking.PostPublicTrackTimeEntry(ctx)
}

func timeEntryBodyWorkspaceID(request *http.Request) (*int, error) {
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	var payload publictrackapi.TimeentryPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	workspaceID, _ := lo.Coalesce(payload.WorkspaceId, payload.Wid)
	return workspaceID, nil
}
