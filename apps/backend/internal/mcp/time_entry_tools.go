package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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

type currentTimeEntry struct {
	ID          int64 `json:"id"`
	WorkspaceID int64 `json:"workspace_id"`
}

func addTimeEntryMutationTools(server *mcp.Server, client apiClient) {
	mcp.AddTool(server, &mcp.Tool{Name: "stop_timer", Description: "Stop a running time entry belonging to the authenticated user. Without entry_id, stops the current timer."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input stopTimerInput) (*mcp.CallToolResult, any, error) {
			return client.stopTimer(ctx, input)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "update_time_entry", Description: "Update a time entry's description, project, start time, or duration. Only the fields provided are changed."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input updateTimeEntryInput) (*mcp.CallToolResult, any, error) {
			update, err := input.payload()
			if err != nil {
				return nil, nil, err
			}
			return client.toolResult(ctx, http.MethodPut, timeEntryPath(input.WorkspaceID, input.EntryID), update)
		})
	destructive := true
	mcp.AddTool(server, &mcp.Tool{Name: "delete_time_entry", Description: "Permanently delete a time entry.", Annotations: &mcp.ToolAnnotations{DestructiveHint: &destructive}},
		func(ctx context.Context, _ *mcp.CallToolRequest, input deleteTimeEntryInput) (*mcp.CallToolResult, any, error) {
			if input.WorkspaceID <= 0 || input.EntryID <= 0 {
				return nil, nil, errors.New("workspace_id and entry_id must be positive")
			}
			return client.toolResult(ctx, http.MethodDelete, timeEntryPath(input.WorkspaceID, input.EntryID), nil)
		})
}

func timeEntryPath(workspaceID, entryID int64) string {
	return workspacePath(workspaceID, "time_entries") + "/" + strconv.FormatInt(entryID, 10)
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

func (client apiClient) stopTimer(ctx context.Context, input stopTimerInput) (*mcp.CallToolResult, any, error) {
	if (input.WorkspaceID != nil && *input.WorkspaceID <= 0) || (input.EntryID != nil && *input.EntryID <= 0) {
		return nil, nil, errors.New("workspace_id and entry_id must be positive")
	}
	if input.EntryID != nil {
		if input.WorkspaceID == nil {
			return nil, nil, errors.New("workspace_id is required when entry_id is given")
		}
		return client.toolResult(ctx, http.MethodPatch, timeEntryPath(*input.WorkspaceID, *input.EntryID)+"/stop", nil)
	}
	current, _, err := client.toolResult(ctx, http.MethodGet, "/api/v9/me/time_entries/current", nil)
	if err != nil {
		return nil, nil, err
	}
	var running currentTimeEntry
	if text, ok := current.Content[0].(*mcp.TextContent); ok {
		if err := json.Unmarshal([]byte(text.Text), &running); err != nil {
			return nil, nil, errors.New("unreadable current timer response")
		}
	}
	if running.ID <= 0 {
		return nil, nil, errors.New("no running timer")
	}
	if input.WorkspaceID != nil && *input.WorkspaceID != running.WorkspaceID {
		return nil, nil, errors.New("the running timer belongs to a different workspace")
	}
	return client.toolResult(ctx, http.MethodPatch, timeEntryPath(running.WorkspaceID, running.ID)+"/stop", nil)
}
