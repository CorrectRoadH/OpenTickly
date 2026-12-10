package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"

	"github.com/samber/lo"
)

const (
	oauthTestSite     = "https://app.example.com"
	oauthTestRedirect = "http://127.0.0.1:47011/callback"
	oauthTestVerifier = "oauth-flow-verifier-oauth-flow-verifier-0001"
	oauthTestPassword = "correct horse battery"
)

type oauthFixture struct {
	t        *testing.T
	app      *App
	db       *pgtest.Database
	cookie   string
	apiToken string
	userID   int64
	clientID string
}

type oauthTokenBody struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
}

func newOAuthFixture(t *testing.T) *oauthFixture {
	t.Helper()
	app, db := newTwoFactorTestApp(t)
	f := &oauthFixture{t: t, app: app, db: db}
	f.setSiteURL(oauthTestSite)
	response := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register",
		webapi.RegisterRequest{Email: "oauth-owner@example.com", Fullname: lo.ToPtr("OAuth Owner"), Password: oauthTestPassword}, "")
	session := twoFactorBody[webapi.SessionBootstrap](t, response, http.StatusCreated)
	f.cookie = twoFactorCookie(t, response, http.StatusCreated)
	f.apiToken = session.User.ApiToken
	f.userID = int64(session.User.Id)

	var registered struct {
		ClientID string `json:"client_id"`
	}
	registration := f.do(http.MethodPost, "/oauth/register", "application/json",
		`{"client_name":"Flow client","redirect_uris":["http://127.0.0.1/callback"]}`, nil)
	if registration.Code != http.StatusCreated {
		t.Fatalf("register returned %d: %s", registration.Code, registration.Body)
	}
	mustDecodeJSON(t, registration.Body.Bytes(), &registered)
	f.clientID = registered.ClientID
	return f
}

func (f *oauthFixture) setSiteURL(site string) {
	f.t.Helper()
	if _, err := f.db.Pool.Exec(context.Background(), `
		INSERT INTO instance_admin_config(id, site_url, email_verification_required) VALUES (1, $1, false)
		ON CONFLICT (id) DO UPDATE SET site_url = excluded.site_url, email_verification_required = false`, site); err != nil {
		f.t.Fatal(err)
	}
}

func (f *oauthFixture) do(method, path, contentType, body string, headers http.Header) *httptest.ResponseRecorder {
	f.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	for key, values := range headers {
		request.Header[key] = values
	}
	recorder := httptest.NewRecorder()
	f.app.HTTP.ServeHTTP(recorder, request)
	return recorder
}

func (f *oauthFixture) web(method, path string, headers http.Header) *httptest.ResponseRecorder {
	f.t.Helper()
	all := http.Header{"Cookie": {f.cookie}, "Sec-Fetch-Site": {"same-origin"}}
	for key, values := range headers {
		all[key] = values
	}
	return f.do(method, path, "application/json", "", all)
}

// authorize runs /oauth/authorize and returns the pending request ID.
func (f *oauthFixture) authorize(scope string) string {
	f.t.Helper()
	sum := sha256.Sum256([]byte(oauthTestVerifier))
	query := url.Values{
		"response_type": {"code"}, "client_id": {f.clientID}, "redirect_uri": {oauthTestRedirect},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"state": {"xyz"}, "resource": {oauthTestSite + "/mcp"}, "scope": {scope},
	}
	response := f.do(http.MethodGet, "/oauth/authorize?"+query.Encode(), "", "", nil)
	location := response.Header().Get("Location")
	prefix := oauthTestSite + "/oauth/consent?request="
	if response.Code != http.StatusFound || !strings.HasPrefix(location, prefix) {
		f.t.Fatalf("authorize returned %d to %q: %s", response.Code, location, response.Body)
	}
	return strings.TrimPrefix(location, prefix)
}

func (f *oauthFixture) approve(requestID string) string {
	f.t.Helper()
	response := f.web(http.MethodPost, "/web/v1/oauth/authorization-requests/"+requestID+"/approve", nil)
	decision := twoFactorBody[webapi.OAuthAuthorizationDecision](f.t, response, http.StatusOK)
	redirect, err := url.Parse(decision.RedirectTo)
	if err != nil || redirect.Query().Get("state") != "xyz" || redirect.Query().Get("iss") != oauthTestSite {
		f.t.Fatalf("approve redirect %q", decision.RedirectTo)
	}
	return redirect.Query().Get("code")
}

func (f *oauthFixture) token(form url.Values) (*httptest.ResponseRecorder, oauthTokenBody) {
	f.t.Helper()
	response := f.do(http.MethodPost, "/oauth/token", "application/x-www-form-urlencoded", form.Encode(), nil)
	var body oauthTokenBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		f.t.Fatalf("token response %d: %s", response.Code, response.Body)
	}
	return response, body
}

func (f *oauthFixture) exchange(code string) oauthTokenBody {
	f.t.Helper()
	response, body := f.token(url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {oauthTestRedirect},
		"client_id": {f.clientID}, "code_verifier": {oauthTestVerifier}, "resource": {oauthTestSite + "/mcp"},
	})
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		f.t.Fatalf("exchange returned %d (%s): %s", response.Code, response.Header().Get("Cache-Control"), response.Body)
	}
	return body
}

func (f *oauthFixture) refresh(refreshToken string) (*httptest.ResponseRecorder, oauthTokenBody) {
	return f.token(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "client_id": {f.clientID}})
}

func (f *oauthFixture) connect(scope string) oauthTokenBody {
	f.t.Helper()
	return f.exchange(f.approve(f.authorize(scope)))
}

func (f *oauthFixture) verifies(accessToken string) bool {
	f.t.Helper()
	_, ok, err := f.app.oauthApp.VerifyAccessToken(context.Background(), accessToken)
	if err != nil {
		f.t.Fatal(err)
	}
	return ok
}

func (f *oauthFixture) grants() webapi.OAuthGrantList {
	f.t.Helper()
	return twoFactorBody[webapi.OAuthGrantList](f.t, f.web(http.MethodGet, "/web/v1/me/oauth-grants", nil), http.StatusOK)
}
