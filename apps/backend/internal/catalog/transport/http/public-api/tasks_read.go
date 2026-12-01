package publicapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	"opentoggl/backend/apps/backend/internal/http/httperror"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

func (handler *Handler) GetPublicTrackTasksBasic(ctx *echo.Context) error {
	pageView, err := handler.listPublicTrackTasks(ctx, publicTrackTaskListQuery{
		projectQueryKey: "project_id",
		requireActive:   true,
		defaultPerPage:  50,
	})
	if err != nil {
		return err
	}

	trackTasks := filterTrackCompatibleTasks(pageView.Tasks)
	tasks := make([]publictrackapi.ModelsTask, 0, len(trackTasks))
	for _, view := range trackTasks {
		tasks = append(tasks, taskViewToAPI(view))
	}

	return ctx.JSON(http.StatusOK, publictrackapi.TaskResponse{
		Data:       &tasks,
		Page:       lo.ToPtr(pageView.Page),
		PerPage:    lo.ToPtr(pageView.PerPage),
		SortField:  lo.ToPtr(defaultTaskSortField(string(pageView.SortField))),
		SortOrder:  lo.ToPtr(string(pageView.SortOrder)),
		TotalCount: lo.ToPtr(pageView.TotalCount),
	})
}

func (handler *Handler) GetPublicTrackTasks(ctx *echo.Context) error {
	pageView, err := handler.listPublicTrackTasks(ctx, publicTrackTaskListQuery{
		projectQueryKey: "pid",
		defaultPerPage:  50,
	})
	if err != nil {
		return err
	}

	trackTasks := filterTrackCompatibleTasks(pageView.Tasks)
	tasks := make([]publictrackapi.ModelsTask, 0, len(trackTasks))
	for _, view := range trackTasks {
		tasks = append(tasks, taskViewToAPI(view))
	}

	// `/me/tasks` is consumed by Track-compatible clients such as `toggl-cli`,
	// which expect the classic Track response shape: a bare JSON array.
	// Returning the newer paginated envelope here breaks those clients with
	// `invalid type: map, expected a sequence`.
	return ctx.JSON(http.StatusOK, tasks)
}

func (handler *Handler) GetPublicTrackWorkspaceTasksData(ctx *echo.Context) error {
	workspaceID, ok := parsePathID(ctx, "workspace_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	if err := handler.scope.RequirePublicTrackWorkspace(ctx, workspaceID); err != nil {
		return err
	}
	filter := catalogapplication.ListTasksFilter{
		Page:    max(queryInt(ctx, "page", 1), 1),
		PerPage: max(min(queryInt(ctx, "per_page", 50), 200), 1),
		Search:  ctx.QueryParam("search"),
	}
	isAdmin, err := handler.catalog.IsWorkspaceAdmin(ctx.Request().Context(), workspaceID, user.ID)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	if !isAdmin {
		filter.VisibleToUserID = &user.ID
	}
	pageView, err := handler.catalog.ListTasks(ctx.Request().Context(), workspaceID, filter)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	tasks := make([]publictrackapi.ModelsTask, 0, len(pageView.Tasks))
	for _, view := range pageView.Tasks {
		tasks = append(tasks, taskViewToAPI(view))
	}

	return ctx.JSON(http.StatusOK, publictrackapi.TaskResponse{
		Data:       &tasks,
		Page:       lo.ToPtr(pageView.Page),
		PerPage:    lo.ToPtr(pageView.PerPage),
		SortField:  lo.ToPtr(defaultTaskSortField(string(pageView.SortField))),
		SortOrder:  lo.ToPtr(string(pageView.SortOrder)),
		TotalCount: lo.ToPtr(pageView.TotalCount),
	})
}

func (handler *Handler) GetPublicTrackProjectTasks(ctx *echo.Context) error {
	workspaceID, ok := parsePathID(ctx, "workspace_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	projectID, ok := parsePathID(ctx, "project_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	if _, err := handler.scope.RequirePublicTrackUser(ctx); err != nil {
		return err
	}
	if err := handler.scope.RequirePublicTrackWorkspace(ctx, workspaceID); err != nil {
		return err
	}

	if _, err := handler.catalog.GetProject(ctx.Request().Context(), workspaceID, projectID); err != nil {
		if errors.Is(err, catalogapplication.ErrProjectNotFound) {
			return ctx.JSON(http.StatusBadRequest, "Bad Request")
		}
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	filter := catalogapplication.ListTasksFilter{
		Page:       1,
		PerPage:    200,
		IncludeAll: true,
		ProjectID:  &projectID,
	}
	if activeValue := strings.TrimSpace(ctx.QueryParam("active")); activeValue != "" {
		active, err := strconv.ParseBool(activeValue)
		if err != nil {
			return ctx.JSON(http.StatusBadRequest, "Bad Request")
		}
		if active {
			filter.Active = lo.ToPtr(true)
			filter.IncludeAll = false
		}
	}

	pageView, err := handler.catalog.ListTasks(ctx.Request().Context(), workspaceID, filter)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	tasks := make([]publictrackapi.ModelsTask, 0, len(pageView.Tasks))
	for _, view := range pageView.Tasks {
		tasks = append(tasks, taskViewToAPI(view))
	}

	return ctx.JSON(http.StatusOK, tasks)
}

func (handler *Handler) GetPublicTrackProjectTask(ctx *echo.Context) error {
	workspaceID, ok := parsePathID(ctx, "workspace_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	projectID, ok := parsePathID(ctx, "project_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	taskID, ok := parsePathID(ctx, "task_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	if _, err := handler.scope.RequirePublicTrackUser(ctx); err != nil {
		return err
	}
	if err := handler.scope.RequirePublicTrackWorkspace(ctx, workspaceID); err != nil {
		return err
	}

	view, err := handler.catalog.GetTask(ctx.Request().Context(), workspaceID, projectID, taskID)
	if err != nil {
		if errors.Is(err, catalogapplication.ErrProjectNotFound) || errors.Is(err, catalogapplication.ErrTaskNotFound) {
			return ctx.JSON(http.StatusBadRequest, "Bad Request")
		}
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	return ctx.JSON(http.StatusOK, taskViewToAPI(view))
}

type publicTrackTaskListQuery struct {
	projectQueryKey string
	requireActive   bool
	defaultPerPage  int
}

func (handler *Handler) listPublicTrackTasks(
	ctx *echo.Context,
	query publicTrackTaskListQuery,
) (catalogapplication.TaskPage, error) {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return catalogapplication.TaskPage{}, err
	}
	workspaceIDs, err := handler.publicTrackWorkspaceIDs(ctx)
	if err != nil {
		return catalogapplication.TaskPage{}, err
	}

	filter := catalogapplication.ListTasksFilter{
		Page:    max(queryInt(ctx, "page", 1), 1),
		PerPage: max(min(queryInt(ctx, "per_page", query.defaultPerPage), 200), 1),
	}
	if activeValue := strings.TrimSpace(ctx.QueryParam("active")); activeValue == "" {
		if query.requireActive {
			filter.Active = lo.ToPtr(true)
		} else {
			// Track-compatible task listings should include both active and inactive
			// tasks unless the caller explicitly narrows the filter. The catalog
			// service defaults to active-only when neither Active nor IncludeAll is
			// set, so opt into IncludeAll here for `/me/tasks`.
			filter.IncludeAll = true
		}
	} else if strings.EqualFold(activeValue, "both") {
		filter.IncludeAll = true
	} else {
		active, err := strconv.ParseBool(activeValue)
		if err != nil {
			return catalogapplication.TaskPage{}, httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
		}
		filter.Active = &active
	}
	if query.projectQueryKey != "" {
		if projectID := strings.TrimSpace(ctx.QueryParam(query.projectQueryKey)); projectID != "" {
			parsed, err := strconv.ParseInt(projectID, 10, 64)
			if err != nil {
				return catalogapplication.TaskPage{}, httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
			}
			filter.ProjectID = &parsed
		}
	}
	if strings.EqualFold(ctx.QueryParam("sort_field"), "created_at") {
		filter.SortField = catalogapplication.TaskSortFieldCreatedAt
	}
	if strings.EqualFold(ctx.QueryParam("sort_order"), "desc") {
		filter.SortOrder = catalogapplication.SortOrderDescending
	}
	filter.Search = ctx.QueryParam("search")

	aggregated := catalogapplication.TaskPage{
		Tasks:     make([]catalogapplication.TaskView, 0),
		Page:      filter.Page,
		PerPage:   filter.PerPage,
		SortField: filter.SortField,
		SortOrder: filter.SortOrder,
	}
	for _, workspaceID := range workspaceIDs {
		isAdmin, err := handler.catalog.IsWorkspaceAdmin(ctx.Request().Context(), workspaceID, user.ID)
		if err != nil {
			return catalogapplication.TaskPage{}, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
		if !isAdmin {
			filter.VisibleToUserID = &user.ID
		} else {
			filter.VisibleToUserID = nil
		}
		pageView, err := handler.catalog.ListTasks(ctx.Request().Context(), workspaceID, filter)
		if err != nil {
			return catalogapplication.TaskPage{}, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
		aggregated.Tasks = append(aggregated.Tasks, pageView.Tasks...)
		aggregated.TotalCount += pageView.TotalCount
	}
	return aggregated, nil
}

func taskViewToAPI(view catalogapplication.TaskView) publictrackapi.ModelsTask {
	return publictrackapi.ModelsTask{
		Active:       lo.ToPtr(view.Active),
		Id:           lo.ToPtr(int(view.ID)),
		Name:         lo.ToPtr(view.Name),
		ProjectColor: view.ProjectColor,
		ProjectId:    intPointerFromInt64Pointer(view.ProjectID),
		ProjectName:  view.ProjectName,
		WorkspaceId:  lo.ToPtr(int(view.WorkspaceID)),
	}
}

func defaultTaskSortField(value string) string {
	if strings.EqualFold(value, "created_at") {
		return "created_at"
	}
	return "name"
}

func filterTrackCompatibleTasks(tasks []catalogapplication.TaskView) []catalogapplication.TaskView {
	filtered := make([]catalogapplication.TaskView, 0, len(tasks))
	for _, task := range tasks {
		// Track's `/me/tasks` contract only lists tasks that belong to a project and
		// includes `project_id` as a required field. OpenTickly also supports
		// workspace-level tasks with no project, but exposing them on the Track
		// compatibility route breaks Track clients that deserialize `project_id` as
		// required. Keep those tasks available through native routes, but hide them
		// from Track-compatible task listings.
		if task.ProjectID == nil {
			continue
		}
		filtered = append(filtered, task)
	}
	return filtered
}
