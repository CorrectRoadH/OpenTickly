package publicapi

import (
	"context"
	"net/http"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	"opentoggl/backend/apps/backend/internal/http/httperror"

	"github.com/labstack/echo/v5"
)

const relatedDataPageSize = 200

type RelatedData struct {
	Clients  []publictrackapi.ModelsClient `json:"clients,omitempty"`
	Projects []trackProjectResponse        `json:"projects,omitempty"`
	Tags     []publictrackapi.ModelsTag    `json:"tags,omitempty"`
	Tasks    []publictrackapi.ModelsTask   `json:"tasks,omitempty"`
}

func (handler *Handler) PublicTrackRelatedData(ctx *echo.Context) (RelatedData, error) {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return RelatedData{}, err
	}
	workspaceIDs, err := handler.scope.ListPublicTrackUserWorkspaces(ctx)
	if err != nil {
		return RelatedData{}, err
	}

	var related RelatedData
	for _, workspaceID := range workspaceIDs {
		if err := handler.appendRelatedData(ctx.Request().Context(), workspaceID, user.ID, &related); err != nil {
			return RelatedData{}, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
	}
	return related, nil
}

func (handler *Handler) appendRelatedData(ctx context.Context, workspaceID, userID int64, related *RelatedData) error {
	var visibleToUserID *int64
	isAdmin, err := handler.catalog.IsWorkspaceAdmin(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if !isAdmin {
		visibleToUserID = &userID
	}

	clients, err := handler.catalog.ListClients(ctx, workspaceID, catalogapplication.ListClientsFilter{
		Status: catalogapplication.ClientStatusBoth,
	})
	if err != nil {
		return err
	}
	for _, view := range clients {
		related.Clients = append(related.Clients, clientViewToAPI(view))
	}

	projects, err := allPages(func(page int) ([]catalogapplication.ProjectView, error) {
		return handler.catalog.ListProjects(ctx, workspaceID, catalogapplication.ListProjectsFilter{
			Page: page, PerPage: relatedDataPageSize, VisibleToUserID: visibleToUserID,
		})
	})
	if err != nil {
		return err
	}
	for _, view := range projects {
		related.Projects = append(related.Projects, trackProjectResponse{projectViewToAPI(view)})
	}

	tasks, err := allPages(func(page int) ([]catalogapplication.TaskView, error) {
		result, err := handler.catalog.ListTasks(ctx, workspaceID, catalogapplication.ListTasksFilter{
			Page: page, PerPage: relatedDataPageSize, IncludeAll: true, VisibleToUserID: visibleToUserID,
		})
		return result.Tasks, err
	})
	if err != nil {
		return err
	}
	for _, view := range filterTrackCompatibleTasks(tasks) {
		related.Tasks = append(related.Tasks, taskViewToAPI(view))
	}

	tags, err := allPages(func(page int) ([]catalogapplication.TagView, error) {
		return handler.catalog.ListTags(ctx, workspaceID, catalogapplication.ListTagsFilter{
			Page: page, PerPage: relatedDataPageSize,
		})
	})
	if err != nil {
		return err
	}
	for _, view := range tags {
		related.Tags = append(related.Tags, tagViewToAPI(view))
	}
	return nil
}

func allPages[T any](list func(page int) ([]T, error)) ([]T, error) {
	var items []T
	for page := 1; ; page++ {
		batch, err := list(page)
		if err != nil {
			return nil, err
		}
		items = append(items, batch...)
		if len(batch) < relatedDataPageSize {
			return items, nil
		}
	}
}
