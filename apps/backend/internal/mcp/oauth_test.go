package mcpserver

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"opentoggl/backend/apps/backend/internal/http/inprocess"
)

const testResourceMetadata = "https://track.example.com/.well-known/oauth-protected-resource/mcp"

// testOAuth accepts otk_at_read (time:read) and otk_at_write (both scopes).
func testOAuth(available bool) *OAuth {
	return &OAuth{
		Verify: func(_ context.Context, token string) (int64, []string, time.Time, bool, error) {
			switch token {
			case "otk_at_read":
				return 7, []string{scopeTimeRead}, time.Now().Add(time.Hour), true, nil
			case "otk_at_write":
				return 7, []string{scopeTimeRead, scopeTimeWrite}, time.Now().Add(time.Hour), true, nil
			case "otk_at_down":
				return 0, nil, time.Time{}, false, errors.New("database down")
			default:
				return 0, nil, time.Time{}, false, nil
			}
		},
		ResourceMetadataURL: func(context.Context) (string, bool) { return testResourceMetadata, available },
	}
}

func callTool(handler http.Handler, authorization, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

const (
	listWorkspacesCall = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_workspaces","arguments":{}}}`
	startTimerCall     = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"start_timer","arguments":{"workspace_id":7,"description":"x"}}}`
)

func TestUnauthorizedChallengeAdvertisesResourceMetadata(t *testing.T) {
	handler := NewHandler(http.NotFoundHandler(), validToken, testOAuth(true))
	want := `Bearer resource_metadata="` + testResourceMetadata + `", scope="time:read time:write"`
	if got := callTool(handler, "", listWorkspacesCall); got.Code != http.StatusUnauthorized || got.Header().Get("WWW-Authenticate") != want {
		t.Fatalf("no token: %d %q", got.Code, got.Header().Get("WWW-Authenticate"))
	}
	for _, token := range []string{"otk_at_unknown", "not-an-api-token"} {
		got := callTool(handler, "Bearer "+token, listWorkspacesCall)
		if got.Code != http.StatusUnauthorized || got.Header().Get("WWW-Authenticate") != `Bearer error="invalid_token", resource_metadata="`+testResourceMetadata+`", scope="time:read time:write"` {
			t.Fatalf("%s: %d %q", token, got.Code, got.Header().Get("WWW-Authenticate"))
		}
	}
}

func TestOAuthUnavailableAcceptsAPITokensOnly(t *testing.T) {
	for name, oauth := range map[string]*OAuth{"no site URL": testOAuth(false), "not configured": nil} {
		handler := NewHandler(http.NotFoundHandler(), validToken, oauth)
		got := callTool(handler, "", listWorkspacesCall)
		if got.Code != http.StatusUnauthorized || strings.Contains(got.Header().Get("WWW-Authenticate"), "resource_metadata") {
			t.Fatalf("%s: %d %q", name, got.Code, got.Header().Get("WWW-Authenticate"))
		}
	}
	handler := NewHandler(http.NotFoundHandler(), validToken, nil)
	if got := callTool(handler, "Bearer otk_at_write", listWorkspacesCall); got.Code != http.StatusUnauthorized {
		t.Fatalf("OAuth token without OAuth support: %d", got.Code)
	}
}

func TestOAuthBackendFailureGets503(t *testing.T) {
	handler := NewHandler(http.NotFoundHandler(), validToken, testOAuth(true))
	if got := callTool(handler, "Bearer otk_at_down", listWorkspacesCall); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", got.Code)
	}
}

func TestOAuthTokenIsAcceptedInTheHeaderOnly(t *testing.T) {
	handler := NewHandler(http.NotFoundHandler(), validToken, testOAuth(true))
	request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(listWorkspacesCall))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.SetBasicAuth("otk_at_write", "api_token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("Basic OAuth token: %d", response.Code)
	}
}

// inProcessAPI records how each forwarded API request identified its caller.
type inProcessAPI struct {
	mu            sync.Mutex
	users         []int64
	authorization []string
}

func (api *inProcessAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, _ := inprocess.UserID(r.Context())
	api.mu.Lock()
	api.users = append(api.users, userID)
	api.authorization = append(api.authorization, r.Header.Get("Authorization"))
	api.mu.Unlock()
	if r.URL.Path == "/api/v9/me/workspaces" {
		_, _ = io.WriteString(w, `[]`)
		return
	}
	_, _ = io.WriteString(w, `{"id":42,"workspace_id":7,"start":"2026-12-08T08:30:00Z","duration":-1}`)
}

func TestOAuthCallerDispatchesWithInProcessPrincipal(t *testing.T) {
	api := &inProcessAPI{}
	handler := NewHandler(api, validToken, testOAuth(true))
	got := callTool(handler, "Bearer otk_at_write", listWorkspacesCall)
	if got.Code != http.StatusOK || strings.Contains(got.Body.String(), `"isError":true`) {
		t.Fatalf("list_workspaces: %d %s", got.Code, got.Body)
	}
	if len(api.users) != 1 || api.users[0] != 7 || api.authorization[0] != "" {
		t.Fatalf("forwarded users=%v authorization=%q", api.users, api.authorization)
	}

	got = callTool(handler, "Bearer valid-token", listWorkspacesCall)
	if got.Code != http.StatusOK || api.users[1] != 0 || !strings.HasPrefix(api.authorization[1], "Basic ") {
		t.Fatalf("API-token caller forwarded users=%v authorization=%q", api.users, api.authorization)
	}
}

func TestToolScopesAreEnforced(t *testing.T) {
	api := &inProcessAPI{}
	handler := NewHandler(api, validToken, testOAuth(true))
	if got := callTool(handler, "Bearer otk_at_read", listWorkspacesCall); got.Code != http.StatusOK {
		t.Fatalf("read tool with time:read: %d %s", got.Code, got.Body)
	}
	if got := callTool(handler, "Bearer otk_at_read", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); got.Code != http.StatusOK {
		t.Fatalf("tools/list with time:read: %d", got.Code)
	}
	forwarded := len(api.users)
	got := callTool(handler, "Bearer otk_at_read", startTimerCall)
	want := `Bearer error="insufficient_scope", scope="time:write", resource_metadata="` + testResourceMetadata + `"`
	if got.Code != http.StatusForbidden || got.Header().Get("WWW-Authenticate") != want {
		t.Fatalf("write tool with time:read: %d %q", got.Code, got.Header().Get("WWW-Authenticate"))
	}
	batch := `[` + listWorkspacesCall + `,` + strings.Replace(startTimerCall, `"id":1`, `"id":2`, 1) + `]`
	if got := callTool(handler, "Bearer otk_at_read", batch); got.Code != http.StatusForbidden {
		t.Fatalf("batched write tool with time:read: %d", got.Code)
	}
	if len(api.users) != forwarded {
		t.Fatal("a call without the required scope reached the API")
	}
	if got := callTool(handler, "Bearer otk_at_write", startTimerCall); got.Code != http.StatusOK || strings.Contains(got.Body.String(), `"isError":true`) {
		t.Fatalf("write tool with time:write: %d %s", got.Code, got.Body)
	}
	if got := callTool(handler, "Bearer valid-token", startTimerCall); got.Code != http.StatusOK || strings.Contains(got.Body.String(), `"isError":true`) {
		t.Fatalf("write tool with an API token: %d %s", got.Code, got.Body)
	}
}

func TestEveryToolDeclaresAScope(t *testing.T) {
	_, scopes := newServer(http.NotFoundHandler())
	want := map[string]string{
		"list_workspaces": scopeTimeRead, "list_projects": scopeTimeRead, "list_clients": scopeTimeRead,
		"list_tags": scopeTimeRead, "list_time_entries": scopeTimeRead, "get_current_timer": scopeTimeRead,
		"create_time_entry": scopeTimeWrite, "start_timer": scopeTimeWrite, "stop_timer": scopeTimeWrite,
		"update_time_entry": scopeTimeWrite, "delete_time_entry": scopeTimeWrite,
	}
	if len(scopes) != len(want) {
		t.Fatalf("scopes = %v", scopes)
	}
	for name, scope := range want {
		if scopes[name] != scope {
			t.Errorf("%s declares %q, want %q", name, scopes[name], scope)
		}
	}
}
