package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type tokenTransport struct{ token string }

func (transport tokenTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	copy := request.Clone(request.Context())
	copy.Header.Set("Authorization", "Bearer "+transport.token)
	return http.DefaultTransport.RoundTrip(copy)
}

func TestToolsUseExistingAPIWithCallerToken(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	var apiCalls int
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiCalls++
		user, pass, ok := r.BasicAuth()
		if !ok || user != "valid-token" || pass != "api_token" {
			t.Error("API request lost caller credentials")
		}
		gotMethod, gotPath = r.Method, r.URL.RequestURI()
		if r.Body != nil {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			gotBody = string(body)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `[]`)
			return
		}
		_, _ = io.WriteString(w, `{"id":42}`)
	})
	handler := NewHandler(api, validToken, nil)
	server := httptest.NewServer(handler)
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:             server.URL,
		HTTPClient:           &http.Client{Transport: tokenTransport{token: "valid-token"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) < 7 {
		t.Fatalf("tools=%v err=%v", tools, err)
	}
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "list_projects", Arguments: struct {
			WorkspaceID int64 `json:"workspace_id"`
		}{7},
	})
	if err != nil || result.IsError || gotMethod != http.MethodGet || gotPath != "/api/v9/workspaces/7/projects" {
		t.Fatalf("result=%v err=%v forwarded=%s %s", result, err, gotMethod, gotPath)
	}
	if _, err = session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "list_time_entries", Arguments: struct {
			StartDate string `json:"start_date"`
			EndDate   string `json:"end_date"`
		}{"2026-12-31", "2026-12-31"},
	}); err != nil || gotPath != "/api/v9/me/time_entries?end_date=2026-12-31T23%3A59%3A59.999999Z&start_date=2026-12-31" {
		t.Fatalf("list entries err=%v forwarded=%s", err, gotPath)
	}
	result, err = session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "start_timer", Arguments: struct {
			WorkspaceID int64  `json:"workspace_id"`
			Description string `json:"description"`
		}{7, "Work"},
	})
	if err != nil || result.IsError || gotMethod != http.MethodPost || gotPath != "/api/v9/workspaces/7/time_entries" ||
		!strings.Contains(gotBody, `"duration":-1`) || !strings.Contains(gotBody, `"created_with":"opentickly-mcp"`) {
		t.Fatalf("start result=%v err=%v forwarded=%s %s body=%s", result, err, gotMethod, gotPath, gotBody)
	}
	result, err = session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "create_time_entry", Arguments: struct {
			WorkspaceID     int64  `json:"workspace_id"`
			Description     string `json:"description"`
			Start           string `json:"start"`
			DurationSeconds int    `json:"duration_seconds"`
			ProjectID       int64  `json:"project_id"`
		}{7, "Completed work", "2026-12-08T09:30:00+01:00", 5400, 12},
	})
	var created struct {
		CreatedWith string `json:"created_with"`
		Description string `json:"description"`
		Start       string `json:"start"`
		Duration    int    `json:"duration"`
		ProjectID   int64  `json:"project_id"`
		Stop        string `json:"stop"`
	}
	if err != nil || result.IsError || gotMethod != http.MethodPost || gotPath != "/api/v9/workspaces/7/time_entries" ||
		json.Unmarshal([]byte(gotBody), &created) != nil || created.CreatedWith != "opentickly-mcp" ||
		created.Description != "Completed work" || created.Start != "2026-12-08T08:30:00Z" ||
		created.Duration != 5400 || created.ProjectID != 12 || created.Stop != "" {
		t.Fatalf("create result=%v err=%v forwarded=%s %s body=%s", result, err, gotMethod, gotPath, gotBody)
	}
	for _, test := range []struct {
		name     string
		start    string
		duration int
	}{
		{"zero duration", "2026-12-08T09:30:00+01:00", 0},
		{"negative duration", "2026-12-08T09:30:00+01:00", -1},
		{"missing timezone", "2026-12-08T09:30:00", 5400},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := apiCalls
			invalid, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name: "create_time_entry", Arguments: struct {
					WorkspaceID     int64  `json:"workspace_id"`
					Start           string `json:"start"`
					DurationSeconds int    `json:"duration_seconds"`
				}{7, test.start, test.duration},
			})
			if err != nil || !invalid.IsError || apiCalls != before {
				t.Fatalf("expected validation error without API call, result=%v err=%v calls=%d", invalid, err, apiCalls-before)
			}
		})
	}
	result, err = session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "stop_timer", Arguments: struct {
			WorkspaceID int64 `json:"workspace_id"`
			EntryID     int64 `json:"entry_id"`
		}{7, 42},
	})
	if err != nil || result.IsError || gotMethod != http.MethodPatch || gotPath != "/api/v9/workspaces/7/time_entries/42/stop" {
		t.Fatalf("stop result=%v err=%v forwarded=%s %s", result, err, gotMethod, gotPath)
	}
}

func TestMCPRejectsMissingAndInvalidAPIToken(t *testing.T) {
	handler := NewHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("unauthenticated request reached API")
	}), validToken, nil)
	for _, test := range []struct{ user, password string }{
		{"", ""}, {"valid-token", "wrong"}, {"wrong", "api_token"},
	} {
		request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if test.user != "" {
			request.SetBasicAuth(test.user, test.password)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d, want 401", response.Code)
		}
	}
}

func TestMCPReturnsExistingAPIPermissionError(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Forbidden", http.StatusForbidden)
	})
	handler := NewHandler(api, validToken, nil)
	server := httptest.NewServer(handler)
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:             server.URL,
		HTTPClient:           &http.Client{Transport: tokenTransport{token: "valid-token"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "list_clients", Arguments: struct {
			WorkspaceID int64 `json:"workspace_id"`
		}{7},
	})
	if err != nil || !result.IsError {
		t.Fatalf("expected the API's 403 as an MCP tool error, result=%v err=%v", result, err)
	}
}

func TestReadToolUsesReadableEmptyRequestBody(t *testing.T) {
	api := echo.New()
	api.Use(middleware.BodyLimit(16 << 20))
	api.GET("/api/v9/me/workspaces", func(c *echo.Context) error {
		if c.Request().Body == nil {
			t.Error("the existing API middleware requires a non-nil request body")
			return c.NoContent(http.StatusInternalServerError)
		}
		if _, err := io.ReadAll(c.Request().Body); err != nil {
			t.Errorf("read empty request body: %v", err)
		}
		return c.JSON(http.StatusOK, []int{})
	})
	client := apiClient{handler: api, caller: caller{credential: credentialAPIToken, token: "valid-token"}}
	if _, err := client.do(t.Context(), http.MethodGet, "/api/v9/me/workspaces", nil); err != nil {
		t.Fatal(err)
	}
}

func validToken(_ context.Context, token string) (int64, bool, error) {
	return 1, token == "valid-token", nil
}
