package mcpserver

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"opentoggl/backend/apps/backend/internal/buildinfo"
)

type forwarded struct{ method, path, body, remoteAddr, forwardedFor, realIP string }

func connect(t *testing.T, api http.Handler) *mcp.ClientSession {
	t.Helper()
	handler := NewHandler(api, func(_ context.Context, token string) (bool, error) { return token == "valid-token", nil })
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:             server.URL,
		HTTPClient:           &http.Client{Transport: tokenTransport{token: "valid-token"}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// recordingAPI answers GET .../current with current and everything else with 200.
func recordingAPI(current string, calls *[]forwarded) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, forwarded{r.Method, r.URL.Path, string(body), r.RemoteAddr,
			r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Real-IP")})
		if r.URL.Path == "/api/v9/me/time_entries/current" {
			_, _ = io.WriteString(w, current)
			return
		}
		_, _ = io.WriteString(w, `{"id":42}`)
	})
}

func TestStopTimerWithoutEntryID(t *testing.T) {
	var calls []forwarded
	session := connect(t, recordingAPI(`{"id":42,"workspace_id":7}`, &calls))
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "stop_timer", Arguments: struct{}{}})
	if err != nil || result.IsError || len(calls) != 2 {
		t.Fatalf("result=%v err=%v calls=%v", result, err, calls)
	}
	if last := calls[1]; last.method != http.MethodPatch || last.path != "/api/v9/workspaces/7/time_entries/42/stop" {
		t.Fatalf("stopped wrong entry: %+v", last)
	}

	calls = nil
	session = connect(t, recordingAPI(`null`, &calls))
	result, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "stop_timer", Arguments: struct{}{}})
	if err != nil || !result.IsError || len(calls) != 1 {
		t.Fatalf("expected tool error without stop call, result=%v err=%v calls=%v", result, err, calls)
	}
	if text := result.Content[0].(*mcp.TextContent).Text; text != "no running timer" {
		t.Fatalf("message=%q", text)
	}
}

func TestUpdateAndDeleteTimeEntry(t *testing.T) {
	var calls []forwarded
	session := connect(t, recordingAPI(`null`, &calls))
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "update_time_entry", Arguments: struct {
			WorkspaceID int64  `json:"workspace_id"`
			EntryID     int64  `json:"entry_id"`
			Description string `json:"description"`
			Start       string `json:"start"`
		}{7, 42, "Renamed", "2026-12-08T09:30:00+01:00"},
	})
	if err != nil || result.IsError || len(calls) != 1 {
		t.Fatalf("update result=%v err=%v", result, err)
	}
	if got := calls[0]; got.method != http.MethodPut || got.path != "/api/v9/workspaces/7/time_entries/42" ||
		got.body != `{"description":"Renamed","start":"2026-12-08T08:30:00Z"}` {
		t.Fatalf("update forwarded %+v", got)
	}
	result, err = session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "delete_time_entry", Arguments: struct {
			WorkspaceID int64 `json:"workspace_id"`
			EntryID     int64 `json:"entry_id"`
		}{7, 42},
	})
	if err != nil || result.IsError || len(calls) != 2 ||
		calls[1].method != http.MethodDelete || calls[1].path != "/api/v9/workspaces/7/time_entries/42" {
		t.Fatalf("delete result=%v err=%v calls=%v", result, err, calls)
	}
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "delete_time_entry" && (tool.Annotations == nil || tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint) {
			t.Fatal("delete_time_entry must be marked destructive")
		}
	}
}

func TestUpdateAndDeleteReturnAPIPermissionError(t *testing.T) {
	session := connect(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Forbidden", http.StatusForbidden)
	}))
	type entryArgs struct {
		WorkspaceID int64  `json:"workspace_id"`
		EntryID     int64  `json:"entry_id"`
		Description string `json:"description,omitempty"`
	}
	for name, args := range map[string]entryArgs{
		"update_time_entry": {7, 42, "x"},
		"delete_time_entry": {7, 42, ""},
	} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || !result.IsError {
			t.Fatalf("%s: expected 403 as tool error, result=%v err=%v", name, result, err)
		}
	}
}

func TestForwardedRequestKeepsClientIP(t *testing.T) {
	var got forwarded
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = forwarded{remoteAddr: r.RemoteAddr, forwardedFor: r.Header.Get("X-Forwarded-For"), realIP: r.Header.Get("X-Real-IP")}
		_, _ = io.WriteString(w, `[]`)
	})
	incoming := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	incoming.RemoteAddr = "203.0.113.9:4444"
	incoming.Header.Set("X-Forwarded-For", "198.51.100.7")
	incoming.Header.Set("X-Real-IP", "198.51.100.7")
	client := apiClient{handler: api, token: "valid-token", origin: originOf(incoming)}
	if _, _, err := client.toolResult(t.Context(), http.MethodGet, "/api/v9/me/workspaces", nil); err != nil {
		t.Fatal(err)
	}
	if got.remoteAddr != "203.0.113.9:4444" || got.forwardedFor != "198.51.100.7" || got.realIP != "198.51.100.7" {
		t.Fatalf("client origin lost: %+v", got)
	}
}

func TestServerVersionComesFromBuildInfo(t *testing.T) {
	previous := buildinfo.Version
	buildinfo.Version = "9.8.7"
	t.Cleanup(func() { buildinfo.Version = previous })
	session := connect(t, http.NotFoundHandler())
	if info := session.InitializeResult().ServerInfo; info.Version != "9.8.7" {
		t.Fatalf("version=%q", info.Version)
	}
}
