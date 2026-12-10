package bootstrap

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
)

type oauthScopesMetadata struct {
	ScopesSupported []string `json:"scopes_supported"`
}

func TestOAuthOfflineAccessIsAcceptedButNeverGranted(t *testing.T) {
	f := newOAuthFixture(t)

	var server, resource oauthScopesMetadata
	mustDecodeJSON(t, f.do(http.MethodGet, "/.well-known/oauth-authorization-server", "", "", nil).Body.Bytes(), &server)
	mustDecodeJSON(t, f.do(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", "", "", nil).Body.Bytes(), &resource)
	if !slices.Contains(server.ScopesSupported, "offline_access") {
		t.Fatalf("authorization server scopes %v", server.ScopesSupported)
	}
	if slices.Contains(resource.ScopesSupported, "offline_access") {
		t.Fatalf("protected resource scopes %v", resource.ScopesSupported)
	}

	requestID := f.authorize("time:write offline_access")
	pending := twoFactorBody[webapi.OAuthAuthorizationRequest](t,
		f.web(http.MethodGet, "/web/v1/oauth/authorization-requests/"+requestID, nil), http.StatusOK)
	if len(pending.Scopes) != 1 || string(pending.Scopes[0]) != "time:write" {
		t.Fatalf("consent scopes %v", pending.Scopes)
	}
	tokens := f.exchange(f.approve(requestID))
	if tokens.Scope != "time:write" || tokens.RefreshToken == "" {
		t.Fatalf("tokens %+v", tokens)
	}
	rotated, refreshed := f.token(url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken},
		"client_id": {f.clientID}, "scope": {"time:write offline_access"},
	})
	if rotated.Code != http.StatusOK || refreshed.RefreshToken == "" || refreshed.Scope != "time:write" {
		t.Fatalf("refresh returned %d: %s", rotated.Code, rotated.Body)
	}
	for _, grant := range f.grants() {
		for _, scope := range grant.Scopes {
			if strings.Contains(string(scope), "offline_access") {
				t.Fatalf("grant stored %v", grant.Scopes)
			}
		}
	}

	only := f.connect("offline_access")
	if only.Scope != "time:read" || only.RefreshToken == "" {
		t.Fatalf("offline_access only: %+v", only)
	}
}
