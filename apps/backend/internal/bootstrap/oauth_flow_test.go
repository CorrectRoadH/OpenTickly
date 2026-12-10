package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/http/inprocess"

	"github.com/samber/lo"
)

func TestOAuthAuthorizationCodeFlow(t *testing.T) {
	f := newOAuthFixture(t)

	var metadata struct {
		Issuer        string `json:"issuer"`
		TokenEndpoint string `json:"token_endpoint"`
		CIMD          bool   `json:"client_id_metadata_document_supported"`
	}
	discovery := f.do(http.MethodGet, "/.well-known/oauth-authorization-server", "", "", nil)
	mustDecodeJSON(t, discovery.Body.Bytes(), &metadata)
	if discovery.Code != http.StatusOK || metadata.Issuer != oauthTestSite || metadata.TokenEndpoint != oauthTestSite+"/oauth/token" || !metadata.CIMD {
		t.Fatalf("discovery %d: %s", discovery.Code, discovery.Body)
	}

	requestID := f.authorize("time:read time:write")
	pending := twoFactorBody[webapi.OAuthAuthorizationRequest](t,
		f.web(http.MethodGet, "/web/v1/oauth/authorization-requests/"+requestID, nil), http.StatusOK)
	if pending.ClientName != "Flow client" || pending.ClientHost != nil || pending.RedirectHost != "127.0.0.1" || len(pending.Scopes) != 2 {
		t.Fatalf("pending request %+v", pending)
	}
	anonymous := f.do(http.MethodGet, "/web/v1/oauth/authorization-requests/"+requestID, "", "", nil)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("consent details without a session returned %d", anonymous.Code)
	}

	tokens := f.exchange(f.approve(requestID))
	if tokens.TokenType != "Bearer" || tokens.ExpiresIn != 3600 || tokens.Scope != "time:read time:write" || !f.verifies(tokens.AccessToken) {
		t.Fatalf("tokens %+v", tokens)
	}
	grants := f.grants()
	if len(grants) != 1 || grants[0].Id == "" || grants[0].ClientName != "Flow client" {
		t.Fatalf("grants %+v", grants)
	}

	rotated, refreshed := f.refresh(tokens.RefreshToken)
	if rotated.Code != http.StatusOK || refreshed.RefreshToken == tokens.RefreshToken {
		t.Fatalf("refresh returned %d: %s", rotated.Code, rotated.Body)
	}
	if reuse, body := f.refresh(tokens.RefreshToken); reuse.Code != http.StatusBadRequest || body.Error != "invalid_grant" {
		t.Fatalf("refresh token reuse returned %d %s", reuse.Code, reuse.Body)
	}
	if f.verifies(refreshed.AccessToken) {
		t.Fatal("refresh token reuse left the family usable")
	}

	again := f.connect("time:read")
	revoke := f.do(http.MethodPost, "/oauth/revoke", "application/x-www-form-urlencoded",
		url.Values{"token": {again.RefreshToken}, "client_id": {f.clientID}}.Encode(), nil)
	if revoke.Code != http.StatusOK || f.verifies(again.AccessToken) {
		t.Fatalf("revoke returned %d and left the token usable", revoke.Code)
	}
	if unknown := f.do(http.MethodPost, "/oauth/revoke", "application/x-www-form-urlencoded", "token=otk_rt_unknown", nil); unknown.Code != http.StatusOK {
		t.Fatalf("revoking an unknown token returned %d", unknown.Code)
	}

	third := f.connect("")
	grants = f.grants()
	if len(grants) != 1 {
		t.Fatalf("grants after revocations %+v", grants)
	}
	if deleted := f.web(http.MethodDelete, "/web/v1/me/oauth-grants/"+grants[0].Id, nil); deleted.Code != http.StatusNoContent {
		t.Fatalf("DELETE grant returned %d: %s", deleted.Code, deleted.Body)
	}
	if f.verifies(third.AccessToken) || len(f.grants()) != 0 {
		t.Fatal("revoked grant is still usable or listed")
	}
	if missing := f.web(http.MethodDelete, "/web/v1/me/oauth-grants/"+grants[0].Id, nil); missing.Code != http.StatusNotFound {
		t.Fatalf("revoking twice returned %d", missing.Code)
	}
}

func TestOAuthDenyAndCrossOriginDecisions(t *testing.T) {
	f := newOAuthFixture(t)
	requestID := f.authorize("")
	for name, headers := range map[string]http.Header{
		"cross-site fetch":    {"Sec-Fetch-Site": {"cross-site"}},
		"same-site subdomain": {"Sec-Fetch-Site": {"same-site"}},
		"foreign origin":      {"Sec-Fetch-Site": nil, "Origin": {"https://evil.example.com"}},
	} {
		for _, action := range []string{"approve", "deny"} {
			response := f.web(http.MethodPost, "/web/v1/oauth/authorization-requests/"+requestID+"/"+action, headers)
			if response.Code != http.StatusForbidden {
				t.Errorf("%s %s returned %d", name, action, response.Code)
			}
		}
	}
	response := f.web(http.MethodPost, "/web/v1/oauth/authorization-requests/"+requestID+"/deny", nil)
	decision := twoFactorBody[webapi.OAuthAuthorizationDecision](t, response, http.StatusOK)
	redirect, _ := url.Parse(decision.RedirectTo)
	if redirect.Query().Get("error") != "access_denied" || redirect.Query().Get("state") != "xyz" || redirect.Query().Get("iss") != oauthTestSite {
		t.Fatalf("deny redirect %q", decision.RedirectTo)
	}
	again := f.web(http.MethodPost, "/web/v1/oauth/authorization-requests/"+requestID+"/approve", nil)
	if again.Code != http.StatusNotFound {
		t.Fatalf("approving a denied request returned %d", again.Code)
	}

	grantResponse := f.connect("")
	grants := f.grants()
	crossSite := f.web(http.MethodDelete, "/web/v1/me/oauth-grants/"+grants[0].Id, http.Header{"Sec-Fetch-Site": {"cross-site"}})
	if crossSite.Code != http.StatusForbidden || !f.verifies(grantResponse.AccessToken) {
		t.Fatalf("cross-site DELETE returned %d", crossSite.Code)
	}
}

func TestOAuthAuthorizeErrorPageAndUnavailableSite(t *testing.T) {
	f := newOAuthFixture(t)
	page := f.do(http.MethodGet, "/oauth/authorize?client_id=otk_client_nope&redirect_uri=https%3A%2F%2Fevil.example.com%2F", "", "", nil)
	if page.Code != http.StatusBadRequest || page.Header().Get("Location") != "" {
		t.Fatalf("invalid client returned %d to %q", page.Code, page.Header().Get("Location"))
	}
	f.setSiteURL("")
	for _, path := range []string{"/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource/mcp", "/oauth/authorize"} {
		if response := f.do(http.MethodGet, path, "", "", nil); response.Code != http.StatusServiceUnavailable {
			t.Errorf("%s without a site URL returned %d", path, response.Code)
		}
	}
	if response := f.do(http.MethodPost, "/oauth/token", "application/x-www-form-urlencoded", "grant_type=refresh_token&refresh_token=x&client_id=y", nil); response.Code != http.StatusServiceUnavailable {
		t.Errorf("token without a site URL returned %d", response.Code)
	}
}

func TestOAuthAccessTokenIsRejectedByTrackAPI(t *testing.T) {
	f := newOAuthFixture(t)
	tokens := f.connect("time:read time:write")
	for name, authorization := range map[string]string{
		"bearer": "Bearer " + tokens.AccessToken,
		"basic":  basicAuthorization(tokens.AccessToken, "api_token"),
	} {
		response := performAuthorizedJSONRequest(t, f.app, http.MethodGet, "/api/v9/me", nil, authorization)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s OAuth token on /api/v9/me returned %d", name, response.Code)
		}
	}
	if response := performAuthorizedJSONRequest(t, f.app, http.MethodGet, "/api/v9/me", nil, basicAuthorization(f.apiToken, "api_token")); response.Code != http.StatusOK {
		t.Fatalf("API token on /api/v9/me returned %d", response.Code)
	}
}

func TestInProcessIdentityOnlyWorksInProcess(t *testing.T) {
	f := newOAuthFixture(t)
	for _, path := range []string{"/api/v9/me", "/api/v9/me/time_entries"} {
		inProcess := httptest.NewRequest(http.MethodGet, path, nil)
		inProcess = inProcess.WithContext(inprocess.WithUser(inProcess.Context(), f.userID))
		recorder := httptest.NewRecorder()
		f.app.HTTP.ServeHTTP(recorder, inProcess)
		if recorder.Code != http.StatusOK {
			t.Fatalf("in-process %s returned %d: %s", path, recorder.Code, recorder.Body)
		}
		network := httptest.NewRequest(http.MethodGet, path, nil)
		network.Header.Set("X-Inprocess-User", "1")
		recorder = httptest.NewRecorder()
		f.app.HTTP.ServeHTTP(recorder, network)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("network %s without credentials returned %d", path, recorder.Code)
		}
	}
	var me struct {
		Email string `json:"email"`
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v9/me", nil)
	request = request.WithContext(inprocess.WithUser(context.Background(), f.userID))
	recorder := httptest.NewRecorder()
	f.app.HTTP.ServeHTTP(recorder, request)
	if err := json.Unmarshal(recorder.Body.Bytes(), &me); err != nil || me.Email != "oauth-owner@example.com" {
		t.Fatalf("in-process /me = %s", recorder.Body)
	}

	closeAccount := performAuthorizedJSONRequest(t, f.app, http.MethodPost, "/api/v9/me/close_account", nil, basicAuthorization(f.apiToken, "api_token"))
	if closeAccount.Code >= http.StatusBadRequest {
		t.Fatalf("close account returned %d: %s", closeAccount.Code, closeAccount.Body)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/v9/me", nil)
	request = request.WithContext(inprocess.WithUser(context.Background(), f.userID))
	recorder = httptest.NewRecorder()
	f.app.HTTP.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("in-process call for a deactivated user returned %d", recorder.Code)
	}
}

func TestOAuthGrantsRevokedOnPasswordChangeAndDeactivation(t *testing.T) {
	f := newOAuthFixture(t)
	tokens := f.connect("")
	change := performAuthorizedJSONRequest(t, f.app, http.MethodPut, "/api/v9/me", publictrackapi.MePayload{
		CurrentPassword: lo.ToPtr(oauthTestPassword), Password: lo.ToPtr("another horse battery"),
	}, basicAuthorization(f.apiToken, "api_token"))
	if change.Code != http.StatusOK {
		t.Fatalf("password change returned %d: %s", change.Code, change.Body)
	}
	if f.verifies(tokens.AccessToken) {
		t.Fatal("password change left an OAuth grant usable")
	}

	tokens = f.connect("")
	closeAccount := performAuthorizedJSONRequest(t, f.app, http.MethodPost, "/api/v9/me/close_account", nil, basicAuthorization(f.apiToken, "api_token"))
	if closeAccount.Code >= http.StatusBadRequest {
		t.Fatalf("close account returned %d: %s", closeAccount.Code, closeAccount.Body)
	}
	if f.verifies(tokens.AccessToken) {
		t.Fatal("deactivation left an OAuth grant usable")
	}
	if response, body := f.refresh(tokens.RefreshToken); response.Code != http.StatusBadRequest || body.Error != "invalid_grant" {
		t.Fatalf("refresh after deactivation returned %d", response.Code)
	}
}
