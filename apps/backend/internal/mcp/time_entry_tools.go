package mcpserver

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type startTimerInput struct {
	WorkspaceID int64  `json:"workspace_id" jsonschema:"the OpenTickly workspace ID"`
	Description string `json:"description" jsonschema:"description of the work"`
	ProjectID   *int64 `json:"project_id,omitempty" jsonschema:"optional project ID"`
}

type createTimeEntryInput struct {
	WorkspaceID     int64  `json:"workspace_id" jsonschema:"the OpenTickly workspace ID"`
	Description     string `json:"description" jsonschema:"description of the work"`
	Start           string `json:"start" jsonschema:"entry start time in RFC3339 format, including timezone"`
	DurationSeconds int    `json:"duration_seconds" jsonschema:"positive duration in seconds"`
	ProjectID       *int64 `json:"project_id,omitempty" jsonschema:"optional project ID"`
}

type timeEntryPayload struct {
	CreatedWith string `json:"created_with"`
	Description string `json:"description"`
	Duration    int64  `json:"duration"`
	Start       string `json:"start"`
	WorkspaceID int64  `json:"workspace_id"`
	ProjectID   *int64 `json:"project_id,omitempty"`
}

type stopTimerInput struct {
	WorkspaceID *int64 `json:"workspace_id,omitempty" jsonschema:"optional workspace ID; defaults to the workspace of the running timer"`
	EntryID     *int64 `json:"entry_id,omitempty" jsonschema:"optional ID of the running time entry; defaults to the caller's current timer"`
}

type updateTimeEntryInput struct {
	WorkspaceID     int64   `json:"workspace_id" jsonschema:"the OpenTickly workspace ID"`
	EntryID         int64   `json:"entry_id" jsonschema:"ID of the time entry to update"`
	Description     *string `json:"description,omitempty" jsonschema:"new description"`
	ProjectID       *int64  `json:"project_id,omitempty" jsonschema:"new project ID"`
	Start           *string `json:"start,omitempty" jsonschema:"new start time in RFC3339 format, including timezone"`
	DurationSeconds *int64  `json:"duration_seconds,omitempty" jsonschema:"new positive duration in seconds"`
}

type deleteTimeEntryInput struct {
	WorkspaceID int64 `json:"workspace_id" jsonschema:"the OpenTickly workspace ID"`
	EntryID     int64 `json:"entry_id" jsonschema:"ID of the time entry to delete"`
}

// timeEntryUpdate sends only the fields the caller supplied.
type timeEntryUpdate struct {
	Description *string `json:"description,omitempty"`
	ProjectID   *int64  `json:"project_id,omitempty"`
	Start       *string `json:"start,omitempty"`
	Duration    *int64  `json:"duration,omitempty"`
}

func writeTool(name, description string) *mcp.Tool {
	return &mcp.Tool{Name: name, Description: description}
}

func saved(ctx context.Context, client apiClient, method, path string, body any) (timeEntry, error) {
	entry, err := call[timeEntry](ctx, client, method, path, body)
	return entry.normalized(), err
}

func addTimeEntryTools(registry *tools) {
	addAPITool(registry, scopeTimeWrite, writeTool("create_time_entry", "Record completed work for the authenticated user at a specified start time and duration in seconds."),
		func(ctx context.Context, client apiClient, input createTimeEntryInput) (timeEntry, error) {
			if input.WorkspaceID <= 0 || (input.ProjectID != nil && *input.ProjectID <= 0) {
				return timeEntry{}, errors.New("workspace_id and project_id must be positive")
			}
			if input.DurationSeconds <= 0 {
				return timeEntry{}, errors.New("duration_seconds must be positive")
			}
			start, err := time.Parse(time.RFC3339, input.Start)
			if err != nil {
				return timeEntry{}, errors.New("start must be an RFC3339 timestamp with timezone")
			}
			entry := timeEntryPayload{
				CreatedWith: "opentickly-mcp", Description: input.Description,
				Duration: int64(input.DurationSeconds), Start: start.UTC().Format(time.RFC3339),
				WorkspaceID: input.WorkspaceID, ProjectID: input.ProjectID,
			}
			return saved(ctx, client, http.MethodPost, workspacePath(input.WorkspaceID, "time_entries"), entry)
		})
	addAPITool(registry, scopeTimeWrite, writeTool("start_timer", "Start a time entry for the authenticated user in a workspace."),
		func(ctx context.Context, client apiClient, input startTimerInput) (timeEntry, error) {
			if input.WorkspaceID <= 0 || (input.ProjectID != nil && *input.ProjectID <= 0) {
				return timeEntry{}, errors.New("workspace_id and project_id must be positive")
			}
			entry := timeEntryPayload{
				CreatedWith: "opentickly-mcp", Description: input.Description,
				Duration: -1, Start: time.Now().UTC().Format(time.RFC3339),
				WorkspaceID: input.WorkspaceID, ProjectID: input.ProjectID,
			}
			return saved(ctx, client, http.MethodPost, workspacePath(input.WorkspaceID, "time_entries"), entry)
		})
	addAPITool(registry, scopeTimeWrite, &mcp.Tool{Name: "stop_timer", Description: "Stop a running time entry belonging to the authenticated user. Without entry_id, stops the current timer.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true}}, stopTimer)
	addAPITool(registry, scopeTimeWrite, &mcp.Tool{Name: "update_time_entry", Description: "Update a time entry's description, project, start time, or duration. Only the fields provided are changed.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true}},
		func(ctx context.Context, client apiClient, input updateTimeEntryInput) (timeEntry, error) {
			update, err := input.payload()
			if err != nil {
				return timeEntry{}, err
			}
			return saved(ctx, client, http.MethodPut, timeEntryPath(input.WorkspaceID, input.EntryID), update)
		})
	destructive := true
	addAPITool(registry, scopeTimeWrite, &mcp.Tool{Name: "delete_time_entry", Description: "Permanently delete a time entry.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &destructive}},
		func(ctx context.Context, client apiClient, input deleteTimeEntryInput) (deleteOutput, error) {
			if input.WorkspaceID <= 0 || input.EntryID <= 0 {
				return deleteOutput{}, errors.New("workspace_id and entry_id must be positive")
			}
			if _, err := client.do(ctx, http.MethodDelete, timeEntryPath(input.WorkspaceID, input.EntryID), nil); err != nil {
				return deleteOutput{}, err
			}
			return deleteOutput{Deleted: true, WorkspaceID: input.WorkspaceID, EntryID: input.EntryID}, nil
		})
}

func stopTimer(ctx context.Context, client apiClient, input stopTimerInput) (timeEntry, error) {
	if (input.WorkspaceID != nil && *input.WorkspaceID <= 0) || (input.EntryID != nil && *input.EntryID <= 0) {
		return timeEntry{}, errors.New("workspace_id and entry_id must be positive")
	}
	if input.EntryID != nil {
		if input.WorkspaceID == nil {
			return timeEntry{}, errors.New("workspace_id is required when entry_id is given")
		}
		return saved(ctx, client, http.MethodPatch, timeEntryPath(*input.WorkspaceID, *input.EntryID)+"/stop", nil)
	}
	running, err := call[timeEntry](ctx, client, http.MethodGet, "/api/v9/me/time_entries/current", nil)
	if err != nil {
		return timeEntry{}, err
	}
	if running.ID <= 0 {
		return timeEntry{}, errors.New("no running timer")
	}
	if input.WorkspaceID != nil && *input.WorkspaceID != running.WorkspaceID {
		return timeEntry{}, errors.New("the running timer belongs to a different workspace")
	}
	return saved(ctx, client, http.MethodPatch, timeEntryPath(running.WorkspaceID, running.ID)+"/stop", nil)
}

func (input updateTimeEntryInput) payload() (timeEntryUpdate, error) {
	if input.WorkspaceID <= 0 || input.EntryID <= 0 || (input.ProjectID != nil && *input.ProjectID <= 0) {
		return timeEntryUpdate{}, errors.New("workspace_id, entry_id and project_id must be positive")
	}
	if input.Description == nil && input.ProjectID == nil && input.Start == nil && input.DurationSeconds == nil {
		return timeEntryUpdate{}, errors.New("provide at least one of description, project_id, start, duration_seconds")
	}
	update := timeEntryUpdate{Description: input.Description, ProjectID: input.ProjectID, Duration: input.DurationSeconds}
	if input.DurationSeconds != nil && *input.DurationSeconds <= 0 {
		return timeEntryUpdate{}, errors.New("duration_seconds must be positive")
	}
	if input.Start != nil {
		start, err := time.Parse(time.RFC3339, *input.Start)
		if err != nil {
			return timeEntryUpdate{}, errors.New("start must be an RFC3339 timestamp with timezone")
		}
		formatted := start.UTC().Format(time.RFC3339)
		update.Start = &formatted
	}
	return update, nil
}
