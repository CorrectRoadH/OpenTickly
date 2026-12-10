package bootstrap

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	instanceadmindomain "opentoggl/backend/apps/backend/internal/instance-admin/domain"
	instanceadminpostgres "opentoggl/backend/apps/backend/internal/instance-admin/infra/postgres"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

type oidcSecurityFixture struct {
	app      *App
	db       *pgtest.Database
	provider *oidcTestProvider
	store    *instanceadminpostgres.Store
}

// newOIDCSecurityFixture boots the real app against an ephemeral database, an
// isolated Redis and the fake provider. allowPrivateTargets mirrors
// OPENTOGGL_OIDC_ALLOW_PRIVATE_TARGETS; the fake provider lives on loopback.
func newOIDCSecurityFixture(t *testing.T, provider *oidcTestProvider, allowPrivateTargets bool) *oidcSecurityFixture {
	t.Helper()
	redisURL := os.Getenv("SAML_TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("SAML_TEST_REDIS_URL must name an isolated Redis")
	}
	db := pgtest.OpenEphemeral(t)
	app, err := NewApp(Config{
		ServiceName: "oidc-security-test", Server: ServerConfig{ListenAddress: ":0"},
		Database: DatabaseConfig{PrimaryDSN: db.ConnString()}, Redis: RedisConfig{Address: redisURL},
		OIDC: OIDCConfig{AllowPrivateTargets: allowPrivateTargets, EncryptionKey: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Platform.Database.Close)
	t.Cleanup(func() { _ = app.Platform.Cache.Close() })
	// Trust the fake provider's certificate on the same hardened client the
	// app uses, so the SSRF guard under test stays in the request path.
	roots := x509.NewCertPool()
	roots.AddCert(provider.server.Certificate())
	app.Platform.OIDC.HTTPClient().Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	if _, err := db.Pool.Exec(context.Background(), `INSERT INTO instance_admin_config(id,site_url,email_verification_required) VALUES(1,'https://app.example.com',false) ON CONFLICT(id) DO UPDATE SET site_url=excluded.site_url`); err != nil {
		t.Fatal(err)
	}
	fixture := &oidcSecurityFixture{app: app, db: db, provider: provider, store: instanceadminpostgres.NewStore(db.Pool).WithOIDCSecretBox(app.Platform.OIDC.SecretBox)}
	fixture.saveConfig(t, func(config *instanceadmindomain.OIDCConfig) {
		*config = instanceadmindomain.OIDCConfig{
			Enabled: true, ProviderName: "Test IdP", IssuerURL: provider.issuer, ClientID: oidcTestClientID,
			ClientSecret: "client-secret", AllowedEmailDomains: []string{"example.com"}, AutoProvision: true,
		}
	})
	return fixture
}

// saveConfig applies a change and saves it, which bumps the revision.
func (f *oidcSecurityFixture) saveConfig(t *testing.T, change func(*instanceadmindomain.OIDCConfig)) instanceadmindomain.OIDCConfig {
	t.Helper()
	ctx := context.Background()
	config, err := f.store.GetOIDCConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	revision := config.Revision
	change(&config)
	config.Revision, config.UpdatedAt = revision, time.Now()
	saved, err := f.store.SaveOIDCConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func (f *oidcSecurityFixture) get(path, cookie string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != "" {
		request.Header.Set("Cookie", cookie)
	}
	recorder := httptest.NewRecorder()
	f.app.HTTP.ServeHTTP(recorder, request)
	return recorder
}

// start runs the login redirect and returns what the browser now holds.
func (f *oidcSecurityFixture) start(t *testing.T) oidcTestFlow {
	t.Helper()
	response := f.get("/auth/oidc/login", "")
	target, err := url.Parse(response.Header().Get("Location"))
	if response.Code != http.StatusFound || err != nil || !strings.HasPrefix(target.String(), strings.TrimSuffix(f.provider.issuer, "/")+"/authorize") {
		t.Fatalf("login did not redirect to the provider: %d %q", response.Code, response.Header().Get("Location"))
	}
	query := target.Query()
	if query.Get("code_challenge_method") != "S256" || query.Get("code_challenge") == "" || query.Get("nonce") == "" || len(query.Get("state")) != 64 {
		t.Fatalf("authorization request lacks PKCE, nonce or state: %s", target.RawQuery)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != oidcBrowserCookie || !cookies[0].HttpOnly || !cookies[0].Secure {
		t.Fatalf("unexpected browser cookie: %+v", cookies)
	}
	return oidcTestFlow{state: query.Get("state"), nonce: query.Get("nonce"), challenge: query.Get("code_challenge"), cookie: oidcBrowserCookie + "=" + cookies[0].Value}
}

func (f *oidcSecurityFixture) callback(flow oidcTestFlow, code, cookie string) *httptest.ResponseRecorder {
	return f.get("/auth/oidc/callback?state="+url.QueryEscape(flow.state)+"&code="+url.QueryEscape(code), cookie)
}

// requireRejected asserts the callback failed with this sso_error and issued
// no session.
func requireOIDCRejected(t *testing.T, response *httptest.ResponseRecorder, code string) {
	t.Helper()
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != oidcLoginErrorRedirect+code {
		t.Fatalf("expected sso_error=%s, got %d %q", code, response.Code, response.Header().Get("Location"))
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name != oidcBrowserCookie && cookie.Value != "" {
			t.Fatalf("a rejected callback issued cookie %s", cookie.Name)
		}
	}
}

func requireOIDCLoggedIn(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != oidcLoginRedirectAfterAuth {
		t.Fatalf("expected a login, got %d %q", response.Code, response.Header().Get("Location"))
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name != oidcBrowserCookie && cookie.Value != "" {
			return
		}
	}
	t.Fatal("login issued no session cookie")
}
