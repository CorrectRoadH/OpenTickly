package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func postMCP(handler http.Handler, setup func(*http.Request)) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if setup != nil {
		setup(request)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestUnauthorizedRequestsGet401(t *testing.T) {
	handler := NewHandler(http.NotFoundHandler(), validToken, nil)
	for name, setup := range map[string]func(*http.Request){
		"no token":             nil,
		"invalid bearer":       func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") },
		"basic wrong password": func(r *http.Request) { r.SetBasicAuth("valid-token", "hunter2") },
		"basic email login":    func(r *http.Request) { r.SetBasicAuth("user@example.com", "password") },
	} {
		t.Run(name, func(t *testing.T) {
			response := postMCP(handler, setup)
			if response.Code != http.StatusUnauthorized || response.Header().Get("WWW-Authenticate") == "" {
				t.Fatalf("status=%d challenge=%q", response.Code, response.Header().Get("WWW-Authenticate"))
			}
		})
	}
}

func TestBackendFailureGets503(t *testing.T) {
	handler := NewHandler(http.NotFoundHandler(), func(context.Context, string) (int64, bool, error) {
		return 0, false, errors.New("database down")
	}, nil)
	response := postMCP(handler, func(r *http.Request) { r.Header.Set("Authorization", "Bearer valid-token") })
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", response.Code)
	}
}

func TestBasicAPITokenIsAccepted(t *testing.T) {
	handler := NewHandler(http.NotFoundHandler(), validToken, nil)
	response := postMCP(handler, func(r *http.Request) { r.SetBasicAuth("valid-token", "api_token") })
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "list_workspaces") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestToolsReturnStructuredOutputMatchingSchema(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v9/me/workspaces":
			_, _ = io.WriteString(w, `[{"id":7,"name":"Acme","organization_id":3,"admin":true,"extra":"dropped"}]`)
		case "/api/v9/me/time_entries/current":
			_, _ = io.WriteString(w, `null`)
		default:
			_, _ = io.WriteString(w, `{"id":42,"workspace_id":7,"description":null,"start":"2026-12-08T08:30:00Z","duration":-1,"tags":null}`)
		}
	})
	session := connect(t, api)
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]map[string]any{}
	for _, tool := range tools.Tools {
		schema, ok := tool.OutputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s has no outputSchema", tool.Name)
		}
		schemas[tool.Name] = schema
		if tool.Annotations == nil || tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Fatalf("%s must set openWorldHint=false", tool.Name)
		}
		wantIdempotent := tool.Name == "update_time_entry" || tool.Name == "stop_timer"
		if tool.Annotations.IdempotentHint != wantIdempotent {
			t.Errorf("%s idempotentHint=%v", tool.Name, tool.Annotations.IdempotentHint)
		}
	}
	for _, test := range []struct {
		tool string
		args any
		want string
	}{
		{"list_workspaces", struct{}{}, `{"workspaces":[{"id":7,"name":"Acme","organization_id":3,"admin":true}]}`},
		{"get_current_timer", struct{}{}, `{"time_entry":null}`},
		{"start_timer", struct {
			WorkspaceID int64  `json:"workspace_id"`
			Description string `json:"description"`
		}{7, "x"}, `{"id":42,"workspace_id":7,"project_id":null,"description":null,"start":"2026-12-08T08:30:00Z","stop":null,"duration":-1,"billable":false,"tags":[]}`},
	} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: test.tool, Arguments: test.args})
		if err != nil || result.IsError {
			t.Fatalf("%s result=%v err=%v", test.tool, result, err)
		}
		got, _ := json.Marshal(result.StructuredContent)
		var gotValue, wantValue any
		_ = json.Unmarshal(got, &gotValue)
		_ = json.Unmarshal([]byte(test.want), &wantValue)
		if !reflect.DeepEqual(gotValue, wantValue) {
			t.Errorf("%s structuredContent=%s, want %s", test.tool, got, test.want)
		}
		var content map[string]json.RawMessage
		_ = json.Unmarshal(got, &content)
		properties, _ := schemas[test.tool]["properties"].(map[string]any)
		required, _ := schemas[test.tool]["required"].([]any)
		for key := range content {
			if _, ok := properties[key]; !ok {
				t.Errorf("%s: %q missing from outputSchema properties", test.tool, key)
			}
		}
		for _, key := range required {
			if _, ok := content[key.(string)]; !ok {
				t.Errorf("%s: required %q absent from structuredContent", test.tool, key)
			}
		}
	}
}
