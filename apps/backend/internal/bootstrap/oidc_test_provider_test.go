package bootstrap

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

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
