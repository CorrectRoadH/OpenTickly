package bootstrap

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	instanceadmindomain "opentoggl/backend/apps/backend/internal/instance-admin/domain"
	instanceadminpostgres "opentoggl/backend/apps/backend/internal/instance-admin/infra/postgres"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"

	"github.com/go-jose/go-jose/v4"
)

const oidcTestClientID = "opentickly-client"

// oidcTestMetadata is the discovery document the fake provider publishes.
type oidcTestMetadata struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	SigningAlgorithms     []string `json:"id_token_signing_alg_values_supported"`
}

type oidcTestClaims struct {
	Issuer        string `json:"iss"`
	Subject       string `json:"sub"`
	Audience      string `json:"aud"`
	Expiry        int64  `json:"exp"`
	IssuedAt      int64  `json:"iat"`
	Nonce         string `json:"nonce"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
}

type oidcTestGrant struct {
	challenge string
	claims    oidcTestClaims
}

// oidcTestProvider is an HTTPS OpenID Connect provider on loopback that
// enforces PKCE the way a real provider does.
type oidcTestProvider struct {
	server *httptest.Server
	issuer string
	signer jose.Signer
	jwks   []byte

	mu             sync.Mutex
	discoveryHits  int
	requests       int
	grants         map[string]oidcTestGrant
	mutateMetadata func(*oidcTestMetadata)
}

// newOIDCTestProvider serves the provider under issuerPath, which may end with
// a slash like Authentik's per-application issuers.
func newOIDCTestProvider(t *testing.T, issuerPath string, algorithm jose.SignatureAlgorithm) *oidcTestProvider {
	t.Helper()
	provider := &oidcTestProvider{grants: map[string]oidcTestGrant{}}
	var private, public any
	if algorithm == jose.ES256 {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		private, public = key, &key.PublicKey
	} else {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		private, public = key, &key.PublicKey
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: jose.JSONWebKey{Key: private, KeyID: "test-key"}}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		t.Fatal(err)
	}
	provider.signer = signer
	provider.jwks, err = json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: public, KeyID: "test-key", Algorithm: string(algorithm), Use: "sig"}}})
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(issuerPath, "/")
	mux := http.NewServeMux()
	mux.HandleFunc(base+"/.well-known/openid-configuration", provider.serveMetadata(algorithm))
	mux.HandleFunc(base+"/jwks", provider.counted(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(provider.jwks)
	}))
	mux.HandleFunc(base+"/token", provider.counted(provider.serveToken))
	provider.server = httptest.NewTLSServer(mux)
	t.Cleanup(provider.server.Close)
	provider.issuer = provider.server.URL + issuerPath
	return provider
}

func (provider *oidcTestProvider) counted(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		provider.mu.Lock()
		provider.requests++
		provider.mu.Unlock()
		next(w, r)
	}
}

func (provider *oidcTestProvider) serveMetadata(algorithm jose.SignatureAlgorithm) http.HandlerFunc {
	return provider.counted(func(w http.ResponseWriter, _ *http.Request) {
		base := strings.TrimSuffix(provider.issuer, "/")
		metadata := oidcTestMetadata{
			Issuer: provider.issuer, AuthorizationEndpoint: base + "/authorize", TokenEndpoint: base + "/token",
			JWKSURI: base + "/jwks", SigningAlgorithms: []string{string(algorithm)},
		}
		provider.mu.Lock()
		provider.discoveryHits++
		if provider.mutateMetadata != nil {
			provider.mutateMetadata(&metadata)
		}
		provider.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(metadata)
	})
}

func (provider *oidcTestProvider) serveToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	provider.mu.Lock()
	grant, found := provider.grants[r.PostForm.Get("code")]
	delete(provider.grants, r.PostForm.Get("code"))
	provider.mu.Unlock()
	verifier := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !found || base64.RawURLEncoding.EncodeToString(verifier[:]) != grant.challenge {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	payload, err := json.Marshal(grant.claims)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	signed, err := provider.signer.Sign(payload)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	token, err := signed.CompactSerialize()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int    `json:"expires_in"`
		IDToken     string `json:"id_token"`
	}{AccessToken: "access", TokenType: "Bearer", ExpiresIn: 60, IDToken: token})
}

func (provider *oidcTestProvider) hits() (discovery, total int) {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	return provider.discoveryHits, provider.requests
}

// oidcTestFlow is what the browser holds between the login redirect and the
// callback.
type oidcTestFlow struct {
	state, nonce, challenge, cookie string
}

// grant makes the provider issue an authorization code for this flow.
func (provider *oidcTestProvider) grant(flow oidcTestFlow, subject, email string, mutate func(*oidcTestGrant)) string {
	now := time.Now()
	grant := oidcTestGrant{challenge: flow.challenge, claims: oidcTestClaims{
		Issuer: provider.issuer, Subject: subject, Audience: oidcTestClientID, Expiry: now.Add(time.Minute).Unix(),
		IssuedAt: now.Unix(), Nonce: flow.nonce, Email: email, EmailVerified: true, Name: "OIDC User",
	}}
	if mutate != nil {
		mutate(&grant)
	}
	code := "code-" + subject + "-" + flow.state[:8]
	provider.mu.Lock()
	provider.grants[code] = grant
	provider.mu.Unlock()
	return code
}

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
