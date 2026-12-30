package publicapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	trackingapplication "opentoggl/backend/apps/backend/internal/tracking/application"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

// maxBulkPatchTimeEntryIDs mirrors Toggl's documented cap for
// PATCH /workspaces/{workspace_id}/time_entries/{time_entry_ids}.
const maxBulkPatchTimeEntryIDs = 100

const relatedTimeEntryDays = 9

func (handler *Handler) GetPublicTrackTimeEntries(ctx *echo.Context) error {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	// Account-wide by Toggl's definition: read across every workspace the user
	// belongs to rather than the single "home" workspace, which drifts away
	// from users.default_workspace_id and then hides entries created against
	// the default.
	workspaceIDs, err := handler.scope.ListPublicTrackUserWorkspaces(ctx)
	if err != nil {
		return err
	}

	filter := trackingapplication.ListTimeEntriesFilter{UserID: user.ID, WorkspaceIDs: workspaceIDs}
	if since, ok := queryInt64(ctx, "since"); ok {
		timeValue := time.Unix(since, 0).UTC()
		filter.Since = &timeValue
		filter.IncludeAll = true
	}
	if before := strings.TrimSpace(ctx.QueryParam("before")); before != "" {
		value, parseErr := parseTrackDateTime(before, true)
		if parseErr != nil {
			return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(parseErr)
		}
		filter.Before = &value
	}
	startDate := strings.TrimSpace(ctx.QueryParam("start_date"))
	endDate := strings.TrimSpace(ctx.QueryParam("end_date"))
	if (startDate != "" && endDate == "") || (startDate == "" && endDate != "") {
		return httperror.New(http.StatusBadRequest, "start_date and end_date are both required").WithCause(err)
	}
	if startDate != "" {
		value, parseErr := parseTrackDateTime(startDate, false)
		if parseErr != nil {
			return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(parseErr)
		}
		filter.StartDate = &value
	}
	if endDate != "" {
		value, parseErr := parseTrackDateTime(endDate, true)
		if parseErr != nil {
			return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(parseErr)
		}
		filter.EndDate = &value
	}

	entries, err := handler.tracking.ListUserTimeEntries(ctx.Request().Context(), filter)
	if err != nil {
		return writePublicTrackTrackingError(err)
	}

	response := make([]publictrackapi.GithubComTogglTogglApiInternalModelsTimeEntry, 0, len(entries))
	for _, entry := range entries {
		response = append(response, timeEntryViewToAPI(entry))
	}
	return ctx.JSON(http.StatusOK, response)
}

func (handler *Handler) PublicTrackRecentTimeEntries(ctx *echo.Context) ([]publictrackapi.GithubComTogglTogglApiInternalModelsTimeEntry, error) {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return nil, err
	}
	workspaceIDs, err := handler.scope.ListPublicTrackUserWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	since := time.Now().UTC().AddDate(0, 0, -relatedTimeEntryDays)
	entries, err := handler.tracking.ListUserTimeEntries(ctx.Request().Context(), trackingapplication.ListTimeEntriesFilter{
		UserID:       user.ID,
		WorkspaceIDs: workspaceIDs,
		StartDate:    &since,
	})
	if err != nil {
		return nil, writePublicTrackTrackingError(err)
	}
	var response []publictrackapi.GithubComTogglTogglApiInternalModelsTimeEntry
	for _, entry := range entries {
		response = append(response, timeEntryViewToAPI(entry))
	}
	return response, nil
}

func (handler *Handler) GetPublicTrackTimeEntriesChecklist(ctx *echo.Context) error {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	workspaceIDs, err := handler.scope.ListPublicTrackUserWorkspaces(ctx)
	if err != nil {
		return err
	}
	entries, err := handler.tracking.ListUserTimeEntries(ctx.Request().Context(), trackingapplication.ListTimeEntriesFilter{
		UserID:       user.ID,
		WorkspaceIDs: workspaceIDs,
	})
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	created := len(entries) > 0
	return ctx.JSON(http.StatusOK, publictrackapi.ModelsTimeEntryChecklist{
		TimeEntriesCountCheck:   lo.ToPtr(created),
		TimeEntriesCreatedCheck: lo.ToPtr(created),
	})
}

func (handler *Handler) GetPublicTrackCurrentTimeEntry(ctx *echo.Context) error {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	entry, err := handler.tracking.GetCurrentTimeEntry(ctx.Request().Context(), user.ID)
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	if entry.ID == 0 {
		return ctx.JSON(http.StatusOK, nil)
	}
	return ctx.JSON(http.StatusOK, timeEntryViewToAPI(entry))
}

func (handler *Handler) GetPublicTrackWebTimer(ctx *echo.Context) error {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	entry, err := handler.tracking.GetCurrentTimeEntry(ctx.Request().Context(), user.ID)
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	if entry.ID == 0 {
		return ctx.JSON(http.StatusOK, nil)
	}
	return ctx.JSON(http.StatusOK, strconv.FormatInt(entry.ID, 10))
}

func (handler *Handler) GetPublicTrackTimeEntryByID(ctx *echo.Context) error {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	timeEntryID, ok := parsePathID(ctx, "time_entry_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	entry, err := handler.tracking.GetUserTimeEntry(ctx.Request().Context(), user.ID, timeEntryID)
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	return ctx.JSON(http.StatusOK, timeEntryViewToAPI(entry))
}

func (handler *Handler) PostPublicTrackTimeEntry(ctx *echo.Context) error {
	workspaceID, user, err := handler.scope.RequirePublicTrackTrackingScope(ctx)
	if err != nil {
		return err
	}
	var payload publictrackapi.TimeentryPayload
	if err := ctx.Bind(&payload); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	start, err := parseRequiredTrackRFC3339(payload.Start)
	if err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}
	stop, err := parseOptionalTrackRFC3339(payload.Stop)
	if err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	// Set authenticated user ID in context for service-level authorization validation.
	ctxWithAuth := trackingapplication.WithAuthenticatedUserID(ctx.Request().Context(), user.ID)

	tagIDs, err := handler.resolveTagIDs(ctxWithAuth, workspaceID, user.ID, payload.TagIds, payload.Tags)
	if err != nil {
		return writePublicTrackTrackingError(err)
	}

	entry, err := handler.tracking.CreateTimeEntry(ctxWithAuth, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      user.ID,
		Billable:    lo.FromPtr(payload.Billable),
		Description: lo.FromPtr(payload.Description),
		Start:       start,
		Stop:        stop,
		Duration:    int64PointerToIntPointer(payload.Duration),
		CreatedWith: lo.FromPtr(payload.CreatedWith),
		ProjectID:   firstTrackIntPointerAsInt64(payload.ProjectId, payload.Pid),
		TaskID:      firstTrackIntPointerAsInt64(payload.TaskId, payload.Tid),
		TagIDs:      tagIDs,
	})
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	return ctx.JSON(http.StatusOK, timeEntryViewToAPI(entry))
}

func (handler *Handler) PutPublicTrackTimeEntry(ctx *echo.Context) error {
	workspaceID, user, err := handler.scope.RequirePublicTrackTrackingScope(ctx)
	if err != nil {
		return err
	}
	timeEntryID, ok := parsePathID(ctx, "time_entry_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	var payload publictrackapi.TimeentryPayload
	rawBodyFields, err := bindTrackRequestBody(ctx, &payload)
	if err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	start, err := parseOptionalTrackRFC3339(payload.Start)
	if err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}
	stop, err := parseOptionalTrackRFC3339(payload.Stop)
	if err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	tagIDs, err := handler.resolveTagIDs(ctx.Request().Context(), workspaceID, user.ID, payload.TagIds, payload.Tags)
	if err != nil {
		return writePublicTrackTrackingError(err)
	}

	entry, err := handler.tracking.UpdateTimeEntry(ctx.Request().Context(), trackingapplication.UpdateTimeEntryCommand{
		WorkspaceID: workspaceID,
		TimeEntryID: timeEntryID,
		UserID:      user.ID,
		Billable:    payload.Billable,
		Description: payload.Description,
		Start:       start,
		Stop:        stop,
		Duration:    int64PointerToIntPointer(payload.Duration),
		ProjectID:   resolveTrackNullableProjectID(rawBodyFields, payload.ProjectId, payload.Pid),
		TaskID:      resolveTrackNullableTaskID(rawBodyFields, payload.TaskId, payload.Tid),
		TagIDs:      tagIDs,
		ReplaceTags: payload.TagIds != nil || payload.Tags != nil,
	})
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	return ctx.JSON(http.StatusOK, timeEntryViewToAPI(entry))
}

func (handler *Handler) PatchPublicTrackTimeEntries(ctx *echo.Context) error {
	workspaceID, user, err := handler.scope.RequirePublicTrackTrackingScope(ctx)
	if err != nil {
		return err
	}
	rawIDsParam := strings.TrimSpace(ctx.Param("time_entry_ids"))
	rawIDs, _ := url.PathUnescape(rawIDsParam)
	timeEntryIDs, parseErr := parseCSVInt64s(rawIDs)
	if parseErr != nil || len(timeEntryIDs) == 0 {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	// Toggl caps this endpoint at 100 ids per request; reject beyond that
	// rather than silently accepting an unbounded fan-out.
	if len(timeEntryIDs) > maxBulkPatchTimeEntryIDs {
		return httperror.New(
			http.StatusBadRequest,
			fmt.Sprintf("at most %d time entry ids per request", maxBulkPatchTimeEntryIDs),
		)
	}
	var payload []publictrackapi.TimeentryPatchInput
	if err := ctx.Bind(&payload); err != nil {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}

	command := trackingapplication.PatchTimeEntriesCommand{
		WorkspaceID:  workspaceID,
		UserID:       user.ID,
		TimeEntryIDs: timeEntryIDs,
	}
	for _, patch := range payload {
		if err := handler.applyTimeEntryPatch(ctx.Request().Context(), &command, patch); err != nil {
			return err
		}
	}

	success, failures, err := handler.tracking.PatchTimeEntries(ctx.Request().Context(), command)
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	successIDs := make([]int, 0, len(success))
	for _, id := range success {
		successIDs = append(successIDs, int(id))
	}
	// Entries that could not be patched are reported here rather than folded
	// into `success`. Reporting a dropped entry as successful is what made the
	// original bulk-edit bug invisible to callers.
	failureViews := make([]publictrackapi.TimeentryPatchFailure, 0, len(failures))
	for _, failure := range failures {
		failureViews = append(failureViews, publictrackapi.TimeentryPatchFailure{
			Id:      lo.ToPtr(int(failure.ID)),
			Message: lo.ToPtr(failure.Message),
		})
	}
	return ctx.JSON(http.StatusOK, publictrackapi.TimeentryPatchOutput{
		Success: &successIDs,
		Failure: &failureViews,
	})
}

// applyTimeEntryPatch maps a single JSON-Patch operation onto the bulk command.
// Unknown op, unknown path, or value-type mismatches produce a 400 instead of
// being silently dropped — silent drops were the root cause of the bulk-edit
// "200 OK but nothing saved" bug.
//
// Toggl accepts `add` and `remove` only on the tag paths, where they mean
// "keep the entry's other tags" rather than "overwrite the tag list"; every
// other path is `replace` only.
func (handler *Handler) applyTimeEntryPatch(
	ctx context.Context,
	command *trackingapplication.PatchTimeEntriesCommand,
	patch publictrackapi.TimeentryPatchInput,
) error {
	op := strings.TrimSpace(lo.FromPtr(patch.Op))
	path := strings.TrimSpace(lo.FromPtr(patch.Path))
	value := patch.Value

	switch {
	case strings.EqualFold(op, "replace"):
	case strings.EqualFold(op, "add"), strings.EqualFold(op, "remove"):
		return handler.applyTimeEntryTagPatch(ctx, command, op, path, value)
	default:
		return httperror.New(http.StatusBadRequest, "unsupported op: "+op)
	}

	switch path {
	case "/description":
		text, ok := value.(string)
		if !ok {
			return httperror.New(http.StatusBadRequest, "value for /description must be a string")
		}
		command.Description = &text
	case "/billable":
		flag, ok := value.(bool)
		if !ok {
			return httperror.New(http.StatusBadRequest, "value for /billable must be a boolean")
		}
		command.Billable = &flag
	case "/project_id", "/pid":
		if value == nil {
			command.ProjectID = lo.ToPtr(int64(0))
			return nil
		}
		id, err := jsonPatchValueAsInt64(value)
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for "+path+" must be an integer or null")
		}
		command.ProjectID = &id
	case "/task_id", "/tid":
		if value == nil {
			command.TaskID = lo.ToPtr(int64(0))
			return nil
		}
		id, err := jsonPatchValueAsInt64(value)
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for "+path+" must be an integer or null")
		}
		command.TaskID = &id
	case "/tag_ids":
		ids, err := jsonPatchValueAsInt64Slice(value)
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for /tag_ids must be an array of integers")
		}
		command.TagIDs = ids
		command.ReplaceTags = true
	case "/tags":
		names, err := jsonPatchValueAsStringSlice(value)
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for /tags must be an array of strings")
		}
		ids, err := handler.catalog.EnsureTagsByName(ctx, command.WorkspaceID, command.UserID, names)
		if err != nil {
			return writePublicTrackTrackingError(err)
		}
		command.TagIDs = ids
		command.ReplaceTags = true
	case "/start":
		text, ok := value.(string)
		if !ok {
			return httperror.New(http.StatusBadRequest, "value for /start must be an RFC3339 string")
		}
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(text))
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for /start must be an RFC3339 string").WithCause(err)
		}
		utc := parsed.UTC()
		command.Start = &utc
	case "/stop":
		if value == nil {
			return httperror.New(http.StatusBadRequest, "clearing /stop via null is not supported; set /duration to a negative value to resume")
		}
		text, ok := value.(string)
		if !ok {
			return httperror.New(http.StatusBadRequest, "value for /stop must be an RFC3339 string")
		}
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(text))
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for /stop must be an RFC3339 string").WithCause(err)
		}
		utc := parsed.UTC()
		command.Stop = &utc
	case "/duration":
		seconds, err := jsonPatchValueAsInt64(value)
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for /duration must be an integer")
		}
		command.Duration = lo.ToPtr(int(seconds))
	default:
		return httperror.New(http.StatusBadRequest, "unsupported path: "+path)
	}
	return nil
}

// applyTimeEntryTagPatch handles the `add` and `remove` ops, which Toggl only
// defines for the tag paths. Unlike `replace`, these leave the entry's other
// tags alone, so they are collected separately and resolved per entry.
func (handler *Handler) applyTimeEntryTagPatch(
	ctx context.Context,
	command *trackingapplication.PatchTimeEntriesCommand,
	op string,
	path string,
	value any,
) error {
	var ids []int64
	switch path {
	case "/tag_ids":
		parsed, err := jsonPatchValueAsInt64Slice(value)
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for /tag_ids must be an array of integers")
		}
		ids = parsed
	case "/tags":
		names, err := jsonPatchValueAsStringSlice(value)
		if err != nil {
			return httperror.New(http.StatusBadRequest, "value for /tags must be an array of strings")
		}
		// `remove` must not create tags that do not exist yet, so only `add`
		// goes through EnsureTagsByName.
		if strings.EqualFold(op, "remove") {
			resolved, err := handler.catalog.ResolveTagIDsByName(ctx, command.WorkspaceID, names)
			if err != nil {
				return writePublicTrackTrackingError(err)
			}
			ids = resolved
		} else {
			created, err := handler.catalog.EnsureTagsByName(ctx, command.WorkspaceID, command.UserID, names)
			if err != nil {
				return writePublicTrackTrackingError(err)
			}
			ids = created
		}
	default:
		return httperror.New(
			http.StatusBadRequest,
			"op "+op+" is only supported for /tags and /tag_ids, not "+path,
		)
	}

	if strings.EqualFold(op, "remove") {
		command.RemoveTagIDs = append(command.RemoveTagIDs, ids...)
		return nil
	}
	command.AddTagIDs = append(command.AddTagIDs, ids...)
	return nil
}

func (handler *Handler) StopPublicTrackTimeEntry(ctx *echo.Context) error {
	workspaceID, user, err := handler.scope.RequirePublicTrackTrackingScope(ctx)
	if err != nil {
		return err
	}
	timeEntryID, ok := parsePathID(ctx, "time_entry_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	entry, err := handler.tracking.StopTimeEntry(ctx.Request().Context(), workspaceID, user.ID, timeEntryID)
	if err != nil {
		return writePublicTrackTrackingError(err)
	}
	return ctx.JSON(http.StatusOK, timeEntryViewToAPI(entry))
}

func (handler *Handler) DeletePublicTrackTimeEntry(ctx *echo.Context) error {
	workspaceID, user, err := handler.scope.RequirePublicTrackTrackingScope(ctx)
	if err != nil {
		return err
	}
	timeEntryID, ok := parsePathID(ctx, "time_entry_id")
	if !ok {
		return ctx.JSON(http.StatusBadRequest, "Bad Request")
	}
	if err := handler.tracking.DeleteTimeEntry(ctx.Request().Context(), workspaceID, user.ID, timeEntryID); err != nil {
		return writePublicTrackTrackingError(err)
	}
	return ctx.JSON(http.StatusOK, "OK")
}

func (handler *Handler) resolveTagIDs(ctx context.Context, workspaceID int64, userID int64, tagIDs *[]int, tagNames *[]string) ([]int64, error) {
	if tagIDs != nil {
		return int64sFromTrackInts(tagIDs), nil
	}
	if tagNames != nil && len(*tagNames) > 0 {
		return handler.catalog.EnsureTagsByName(ctx, workspaceID, userID, *tagNames)
	}
	return nil, nil
}
