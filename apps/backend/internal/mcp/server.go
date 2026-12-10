// Package mcpserver exposes selected OpenTickly API operations over MCP.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"opentoggl/backend/apps/backend/internal/buildinfo"
)

const maxToolResponseBytes = 1 << 20

type TokenAuthenticator func(context.Context, string) (bool, error)

type apiClient struct {
	handler http.Handler
	token   string
	origin  clientOrigin
}

// clientOrigin carries the network identity of the original MCP caller so
// in-process API requests are attributed to the real client, not the server.
// The API's Echo instance has no IPExtractor, so RealIP() resolves to RemoteAddr;
// the proxy headers are forwarded as well for audit logging.
type clientOrigin struct {
	remoteAddr   string
	forwardedFor string
	realIP       string
}

func originOf(request *http.Request) clientOrigin {
	return clientOrigin{
		remoteAddr:   request.RemoteAddr,
		forwardedFor: request.Header.Get("X-Forwarded-For"),
		realIP:       request.Header.Get("X-Real-IP"),
	}
}

func (origin clientOrigin) apply(request *http.Request) {
	if origin.remoteAddr != "" {
		request.RemoteAddr = origin.remoteAddr
	}
	if origin.forwardedFor != "" {
		request.Header.Set("X-Forwarded-For", origin.forwardedFor)
	}
	if origin.realIP != "" {
		request.Header.Set("X-Real-IP", origin.realIP)
	}
}

type workspaceInput struct {
	WorkspaceID int64 `json:"workspace_id" jsonschema:"the OpenTickly workspace ID"`
}

type timeEntriesInput struct {
	StartDate string `json:"start_date" jsonschema:"first date to include, YYYY-MM-DD"`
	EndDate   string `json:"end_date" jsonschema:"last date to include, YYYY-MM-DD"`
}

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

func NewHandler(api http.Handler, authenticate TokenAuthenticator) http.Handler {
	transport := mcp.NewStreamableHTTPHandler(func(request *http.Request) *mcp.Server {
		token := apiToken(request)
		return newServer(apiClient{handler: api, token: token, origin: originOf(request)})
	}, &mcp.StreamableHTTPOptions{
		Stateless:                    true,
		JSONResponse:                 true,
		MaxRequestBodyBytes:          1 << 20,
		PropagateRequestCancellation: true,
	})
	protected := http.NewCrossOriginProtection().Handler(transport)
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		token := apiToken(request)
		if token == "" {
			unauthorized(w)
			return
		}
		valid, err := authenticate(request.Context(), token)
		if err != nil {
			http.Error(w, "Authentication unavailable", http.StatusServiceUnavailable)
			return
		}
		if !valid {
			unauthorized(w)
			return
		}
		protected.ServeHTTP(w, request)
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="OpenTickly MCP"`)
	http.Error(w, "Unauthorized", http.StatusUnauthorized)
}

func apiToken(request *http.Request) string {
	if token, password, ok := request.BasicAuth(); ok {
		if password == "api_token" {
			return token
		}
		return ""
	}
	authorization := request.Header.Get("Authorization")
	if !strings.HasPrefix(authorization, "Bearer ") {
		return ""
	}
	token := strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
	if strings.ContainsAny(token, " \t\r\n") {
		return ""
	}
	return token
}

func newServer(client apiClient) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "opentickly", Version: buildinfo.Version}, nil)
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(server, &mcp.Tool{Name: "list_workspaces", Description: "List workspaces available to the authenticated user.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			return client.toolResult(ctx, http.MethodGet, "/api/v9/me/workspaces", nil)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "list_projects", Description: "List projects in a workspace using the user's existing project permissions.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, input workspaceInput) (*mcp.CallToolResult, any, error) {
			return client.workspaceList(ctx, input, "projects")
		})
	mcp.AddTool(server, &mcp.Tool{Name: "list_clients", Description: "List clients in a workspace when the user has permission.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, input workspaceInput) (*mcp.CallToolResult, any, error) {
			return client.workspaceList(ctx, input, "clients")
		})
	mcp.AddTool(server, &mcp.Tool{Name: "list_tags", Description: "List tags in a workspace when the user has permission.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, input workspaceInput) (*mcp.CallToolResult, any, error) {
			return client.workspaceList(ctx, input, "tags")
		})
	mcp.AddTool(server, &mcp.Tool{Name: "list_time_entries", Description: "List the authenticated user's time entries between two dates.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, input timeEntriesInput) (*mcp.CallToolResult, any, error) {
			start, err := time.Parse(time.DateOnly, input.StartDate)
			if err != nil {
				return nil, nil, errors.New("start_date must be YYYY-MM-DD")
			}
			end, err := time.Parse(time.DateOnly, input.EndDate)
			if err != nil || end.Before(start) {
				return nil, nil, errors.New("end_date must be YYYY-MM-DD and on or after start_date")
			}
			query := url.Values{"start_date": {input.StartDate}, "end_date": {input.EndDate}}
			return client.toolResult(ctx, http.MethodGet, "/api/v9/me/time_entries?"+query.Encode(), nil)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "get_current_timer", Description: "Get the authenticated user's running time entry, or null if none.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			return client.toolResult(ctx, http.MethodGet, "/api/v9/me/time_entries/current", nil)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "create_time_entry", Description: "Record completed work for the authenticated user at a specified start time and duration in seconds."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input createTimeEntryInput) (*mcp.CallToolResult, any, error) {
			if input.WorkspaceID <= 0 || (input.ProjectID != nil && *input.ProjectID <= 0) {
				return nil, nil, errors.New("workspace_id and project_id must be positive")
			}
			if input.DurationSeconds <= 0 {
				return nil, nil, errors.New("duration_seconds must be positive")
			}
			start, err := time.Parse(time.RFC3339, input.Start)
			if err != nil {
				return nil, nil, errors.New("start must be an RFC3339 timestamp with timezone")
			}
			entry := timeEntryPayload{
				CreatedWith: "opentickly-mcp", Description: input.Description,
				Duration: int64(input.DurationSeconds), Start: start.UTC().Format(time.RFC3339),
				WorkspaceID: input.WorkspaceID, ProjectID: input.ProjectID,
			}
			return client.toolResult(ctx, http.MethodPost, workspacePath(input.WorkspaceID, "time_entries"), entry)
		})
	mcp.AddTool(server, &mcp.Tool{Name: "start_timer", Description: "Start a time entry for the authenticated user in a workspace."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input startTimerInput) (*mcp.CallToolResult, any, error) {
			if input.WorkspaceID <= 0 || (input.ProjectID != nil && *input.ProjectID <= 0) {
				return nil, nil, errors.New("workspace_id and project_id must be positive")
			}
			entry := timeEntryPayload{
				CreatedWith: "opentickly-mcp", Description: input.Description,
				Duration: -1, Start: time.Now().UTC().Format(time.RFC3339),
				WorkspaceID: input.WorkspaceID, ProjectID: input.ProjectID,
			}
			return client.toolResult(ctx, http.MethodPost, workspacePath(input.WorkspaceID, "time_entries"), entry)
		})
	addTimeEntryMutationTools(server, client)
	return server
}

func (client apiClient) workspaceList(ctx context.Context, input workspaceInput, resource string) (*mcp.CallToolResult, any, error) {
	if input.WorkspaceID <= 0 {
		return nil, nil, errors.New("workspace_id must be positive")
	}
	return client.toolResult(ctx, http.MethodGet, workspacePath(input.WorkspaceID, resource), nil)
}

func workspacePath(workspaceID int64, resource string) string {
	return "/api/v9/workspaces/" + strconv.FormatInt(workspaceID, 10) + "/" + resource
}

func (client apiClient) toolResult(ctx context.Context, method, path string, body any) (*mcp.CallToolResult, any, error) {
	var payload io.Reader = http.NoBody
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://localhost"+path, payload)
	if err != nil {
		return nil, nil, err
	}
	request.SetBasicAuth(client.token, "api_token")
	client.origin.apply(request)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	// Dispatch in process through the public API so its authorization and audit
	// middleware apply to MCP calls exactly as they do to ordinary API requests.
	client.handler.ServeHTTP(response, request)
	data := response.Body.Bytes()
	if len(data) > maxToolResponseBytes {
		return nil, nil, errors.New("API response exceeds MCP output limit")
	}
	if response.Code < http.StatusOK || response.Code >= http.StatusMultipleChoices {
		return nil, nil, fmt.Errorf("OpenTickly API returned HTTP %d: %s", response.Code, strings.TrimSpace(string(data)))
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
}
