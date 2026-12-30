package mcpserver

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type workspaceInput struct {
	WorkspaceID int64 `json:"workspace_id" jsonschema:"the OpenTickly workspace ID"`
}

type timeEntriesInput struct {
	StartDate string `json:"start_date" jsonschema:"first date to include, YYYY-MM-DD"`
	EndDate   string `json:"end_date" jsonschema:"last date to include, YYYY-MM-DD"`
}

func readOnly(name, description string) *mcp.Tool {
	return &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}
}

// listInWorkspace fetches a workspace-scoped collection and wraps it with wrap.
func listInWorkspace[Item, Out any](resource string, wrap func([]Item) Out) func(context.Context, apiClient, workspaceInput) (Out, error) {
	return func(ctx context.Context, client apiClient, input workspaceInput) (Out, error) {
		if input.WorkspaceID <= 0 {
			var zero Out
			return zero, errors.New("workspace_id must be positive")
		}
		items, err := call[[]Item](ctx, client, http.MethodGet, workspacePath(input.WorkspaceID, resource), nil)
		return wrap(nonNil(items)), err
	}
}

func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func addReadTools(registry *tools) {
	addAPITool(registry, scopeTimeRead, readOnly("list_workspaces", "List workspaces available to the authenticated user."),
		func(ctx context.Context, client apiClient, _ struct{}) (workspacesOutput, error) {
			items, err := call[[]workspace](ctx, client, http.MethodGet, "/api/v9/me/workspaces", nil)
			return workspacesOutput{Workspaces: nonNil(items)}, err
		})
	addAPITool(registry, scopeTimeRead, readOnly("list_projects", "List projects in a workspace using the user's existing project permissions."),
		listInWorkspace("projects", func(items []project) projectsOutput { return projectsOutput{Projects: items} }))
	addAPITool(registry, scopeTimeRead, readOnly("list_clients", "List clients in a workspace when the user has permission."),
		listInWorkspace("clients", func(items []client) clientsOutput { return clientsOutput{Clients: items} }))
	addAPITool(registry, scopeTimeRead, readOnly("list_tags", "List tags in a workspace when the user has permission."),
		listInWorkspace("tags", func(items []tag) tagsOutput { return tagsOutput{Tags: items} }))
	addAPITool(registry, scopeTimeRead, readOnly("list_time_entries", "List the authenticated user's time entries between two dates."),
		func(ctx context.Context, client apiClient, input timeEntriesInput) (timeEntriesOutput, error) {
			start, err := time.Parse(time.DateOnly, input.StartDate)
			if err != nil {
				return timeEntriesOutput{}, errors.New("start_date must be YYYY-MM-DD")
			}
			end, err := time.Parse(time.DateOnly, input.EndDate)
			if err != nil || end.Before(start) {
				return timeEntriesOutput{}, errors.New("end_date must be YYYY-MM-DD and on or after start_date")
			}
			query := url.Values{"start_date": {input.StartDate}, "end_date": {end.AddDate(0, 0, 1).Format(time.DateOnly)}}
			items, err := call[[]timeEntry](ctx, client, http.MethodGet, "/api/v9/me/time_entries?"+query.Encode(), nil)
			for i := range items {
				items[i] = items[i].normalized()
			}
			return timeEntriesOutput{TimeEntries: nonNil(items)}, err
		})
	addAPITool(registry, scopeTimeRead, readOnly("get_current_timer", "Get the authenticated user's running time entry; time_entry is null if none."),
		func(ctx context.Context, client apiClient, _ struct{}) (currentTimerOutput, error) {
			entry, err := call[*timeEntry](ctx, client, http.MethodGet, "/api/v9/me/time_entries/current", nil)
			if entry != nil {
				normalized := entry.normalized()
				entry = &normalized
			}
			return currentTimerOutput{TimeEntry: entry}, err
		})
}
