package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const (
	mcpListWorkspaces = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_workspaces","arguments":{}}}`
	mcpCurrentTimer   = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_current_timer","arguments":{}}}`
	mcpStopTimer      = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"stop_timer","arguments":{}}}`
)

func (f *oauthFixture) mcp(authorization, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	headers := http.Header{"Accept": {"application/json, text/event-stream"}}
	if authorization != "" {
		headers.Set("Authorization", authorization)
	}
	return f.do(http.MethodPost, "/mcp", "application/json", body, headers)
}

func requireToolSuccess(t *testing.T, response *httptest.ResponseRecorder, want string) {
	t.Helper()
	body := response.Body.String()
	if response.Code != http.StatusOK || strings.Contains(body, `"isError":true`) || !strings.Contains(body, want) {
		t.Fatalf("tool call returned %d: %s", response.Code, body)
	}
}

func TestOAuthTokenCallsMCPTools(t *testing.T) {
	f := newOAuthFixture(t)
	challenge := f.mcp("", mcpListWorkspaces)
	wantChallenge := `Bearer resource_metadata="` + oauthTestSite + `/.well-known/oauth-protected-resource/mcp", scope="time:read time:write"`
	if challenge.Code != http.StatusUnauthorized || challenge.Header().Get("WWW-Authenticate") != wantChallenge {
		t.Fatalf("anonymous /mcp returned %d %q", challenge.Code, challenge.Header().Get("WWW-Authenticate"))
	}
	var resource struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
	}
	metadata := f.do(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", "", "", nil)
	mustDecodeJSON(t, metadata.Body.Bytes(), &resource)
	if resource.Resource != oauthTestSite+"/mcp" || len(resource.AuthorizationServers) != 1 || resource.AuthorizationServers[0] != oauthTestSite {
		t.Fatalf("protected resource metadata %s", metadata.Body)
	}

	tokens := f.connect("time:read time:write")
	requireToolSuccess(t, f.mcp("Bearer "+tokens.AccessToken, mcpListWorkspaces), `"workspaces":[{`)
	requireToolSuccess(t, f.mcp("Bearer "+tokens.AccessToken, mcpCurrentTimer), `"time_entry":null`)

	_, refreshed := f.refresh(tokens.RefreshToken)
	if refreshed.AccessToken == "" {
		t.Fatal("refresh failed")
	}
	requireToolSuccess(t, f.mcp("Bearer "+refreshed.AccessToken, mcpListWorkspaces), `"workspaces":[{`)

	revoke := f.do(http.MethodPost, "/oauth/revoke", "application/x-www-form-urlencoded",
		url.Values{"token": {refreshed.AccessToken}}.Encode(), nil)
	if revoke.Code != http.StatusOK {
		t.Fatalf("revoke returned %d", revoke.Code)
	}
	for _, token := range []string{tokens.AccessToken, refreshed.AccessToken} {
		if response := f.mcp("Bearer "+token, mcpListWorkspaces); response.Code != http.StatusUnauthorized ||
			!strings.Contains(response.Header().Get("WWW-Authenticate"), `error="invalid_token"`) {
			t.Fatalf("revoked token on /mcp returned %d %q", response.Code, response.Header().Get("WWW-Authenticate"))
		}
	}

	// The API token keeps working, with both scopes.
	requireToolSuccess(t, f.mcp("Bearer "+f.apiToken, mcpListWorkspaces), `"workspaces":[{`)
}

func TestOAuthReadOnlyTokenCannotCallWriteTools(t *testing.T) {
	f := newOAuthFixture(t)
	tokens := f.connect("time:read")
	requireToolSuccess(t, f.mcp("Bearer "+tokens.AccessToken, mcpListWorkspaces), `"workspaces":[{`)
	response := f.mcp("Bearer "+tokens.AccessToken, mcpStopTimer)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Header().Get("WWW-Authenticate"), `error="insufficient_scope", scope="time:write"`) {
		t.Fatalf("write tool with time:read returned %d %q", response.Code, response.Header().Get("WWW-Authenticate"))
	}
}

func TestOAuthTokenOfDeactivatedUserIsRejectedAtMCP(t *testing.T) {
	f := newOAuthFixture(t)
	tokens := f.connect("time:read")
	requireToolSuccess(t, f.mcp("Bearer "+tokens.AccessToken, mcpListWorkspaces), `"workspaces":[{`)
	closeAccount := performAuthorizedJSONRequest(t, f.app, http.MethodPost, "/api/v9/me/close_account", nil, basicAuthorization(f.apiToken, "api_token"))
	if closeAccount.Code >= http.StatusBadRequest {
		t.Fatalf("close account returned %d", closeAccount.Code)
	}
	if response := f.mcp("Bearer "+tokens.AccessToken, mcpListWorkspaces); response.Code != http.StatusUnauthorized {
		t.Fatalf("deactivated user's token on /mcp returned %d", response.Code)
	}
}

func TestMCPAcceptsAPITokensOnlyWithoutSiteURL(t *testing.T) {
	f := newOAuthFixture(t)
	tokens := f.connect("time:read")
	f.setSiteURL("")
	response := f.mcp("Bearer "+tokens.AccessToken, mcpListWorkspaces)
	if response.Code != http.StatusUnauthorized || strings.Contains(response.Header().Get("WWW-Authenticate"), "resource_metadata") {
		t.Fatalf("OAuth token without a site URL returned %d %q", response.Code, response.Header().Get("WWW-Authenticate"))
	}
	requireToolSuccess(t, f.mcp("Bearer "+f.apiToken, mcpListWorkspaces), `"workspaces":[{`)
}
