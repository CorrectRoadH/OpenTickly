package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestPKCE(t *testing.T) {
	verifier := strings.Repeat("a1-._~", 8)
	challenge := s256(verifier)
	if !ValidCodeChallenge(challenge) || !VerifyS256(challenge, verifier) {
		t.Fatal("valid verifier rejected")
	}
	// RFC 7636 Appendix B test vector.
	if !VerifyS256("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk") {
		t.Fatal("RFC 7636 vector rejected")
	}
	for name, candidate := range map[string]string{
		"wrong verifier": strings.Repeat("b", 43),
		"too short":      "short",
		"too long":       strings.Repeat("a", 129),
		"bad characters": strings.Repeat("a", 42) + "+",
		"plain":          challenge,
	} {
		if VerifyS256(challenge, candidate) {
			t.Errorf("%s accepted", name)
		}
	}
	if ValidCodeChallenge("not-a-digest") || ValidCodeChallenge(verifier) {
		t.Error("malformed challenge accepted")
	}
}

func TestValidateRedirectURI(t *testing.T) {
	valid := []string{
		"https://claude.ai/api/mcp/auth_callback",
		"http://127.0.0.1:33418/callback",
		"http://localhost/callback",
		"http://[::1]:8080/cb",
		"cursor://anysphere.cursor-retrieval/oauth/callback",
		"com.example.app:/oauth2redirect",
	}
	invalid := []string{
		"", "http://example.com/callback", "https://example.com/cb#fragment", "https://user:pass@example.com/cb",
		"javascript:alert(1)", "data:text/html,hi", "file:///etc/passwd",
		"https:///nohost", "http://127.0.0.1.example.com/cb", "/relative",
	}
	for _, uri := range valid {
		if err := ValidateRedirectURI(uri); err != nil {
			t.Errorf("%q rejected: %v", uri, err)
		}
	}
	for _, uri := range invalid {
		if ValidateRedirectURI(uri) == nil {
			t.Errorf("%q accepted", uri)
		}
	}
}

func TestMatchRedirectURIIsExactExceptLoopbackPort(t *testing.T) {
	registered := []string{
		"https://app.example.com/cb",
		"http://127.0.0.1/callback",
		"http://localhost:8000/cb?x=1",
		"cursor://anysphere/cb",
	}
	matches := []string{
		"https://app.example.com/cb",
		"http://127.0.0.1/callback",
		"http://127.0.0.1:51234/callback",
		"http://localhost:9999/cb?x=1",
		"cursor://anysphere/cb",
	}
	mismatches := []string{
		"https://app.example.com/cb/",
		"https://app.example.com/CB",
		"https://app.example.com/cb?extra=1",
		"https://app.example.com:8443/cb",
		"http://app.example.com/cb",
		"http://localhost:51234/callback",
		"http://[::1]:51234/callback",
		"http://127.0.0.1:51234/other",
		"http://localhost:9999/cb?x=2",
		"https://app.example.com/cb#x",
		"cursor://anysphere/cb2",
	}
	for _, uri := range matches {
		if !MatchRedirectURI(registered, uri) {
			t.Errorf("%q did not match", uri)
		}
	}
	for _, uri := range mismatches {
		if MatchRedirectURI(registered, uri) {
			t.Errorf("%q matched", uri)
		}
	}
	if MatchRedirectURI([]string{"https://app.example.com:443/cb"}, "https://app.example.com/cb") {
		t.Error("https URIs must match exactly, including an explicit port")
	}
}

func TestValidateMetadataURL(t *testing.T) {
	for _, valid := range []string{"https://claude.ai/oauth/mcp-client.json", "https://example.com:443/client", "https://example.com/c?v=1"} {
		if err := ValidateMetadataURL(valid); err != nil {
			t.Errorf("%q rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{
		"http://example.com/client", "https://example.com", "https://example.com/", "https://example.com:8443/client",
		"https://user@example.com/client", "https://example.com/client#x", "https://example.com/a/../client", "https://example.com/./c",
	} {
		if ValidateMetadataURL(invalid) == nil {
			t.Errorf("%q accepted", invalid)
		}
	}
}

func TestParseClientMetadataDocument(t *testing.T) {
	const id = "https://client.example.com/oauth/metadata.json"
	client, err := ParseClientMetadataDocument(id, []byte(`{"client_id":"`+id+`","client_name":"Example","redirect_uris":["http://127.0.0.1/cb"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`))
	if err != nil || client.ID != id || client.Name != "Example" || client.Host() != "client.example.com" || len(client.RedirectURIs) != 1 {
		t.Fatalf("client = %+v, err = %v", client, err)
	}
	for name, document := range map[string]string{
		"client_id mismatch":  `{"client_id":"https://evil.example.com/oauth/metadata.json","client_name":"E","redirect_uris":["https://e.example.com/cb"]}`,
		"trailing slash":      `{"client_id":"` + id + `/","client_name":"E","redirect_uris":["https://e.example.com/cb"]}`,
		"missing name":        `{"client_id":"` + id + `","redirect_uris":["https://e.example.com/cb"]}`,
		"missing redirects":   `{"client_id":"` + id + `","client_name":"E"}`,
		"bad redirect":        `{"client_id":"` + id + `","client_name":"E","redirect_uris":["http://evil.example.com/cb"]}`,
		"secret auth method":  `{"client_id":"` + id + `","client_name":"E","redirect_uris":["https://e.example.com/cb"],"token_endpoint_auth_method":"client_secret_basic"}`,
		"client secret":       `{"client_id":"` + id + `","client_name":"E","redirect_uris":["https://e.example.com/cb"],"client_secret":"s"}`,
		"implicit grant":      `{"client_id":"` + id + `","client_name":"E","redirect_uris":["https://e.example.com/cb"],"grant_types":["implicit"]}`,
		"no code grant":       `{"client_id":"` + id + `","client_name":"E","redirect_uris":["https://e.example.com/cb"],"grant_types":["refresh_token","urn:ietf:params:oauth:grant-type:jwt-bearer"]}`,
		"token response type": `{"client_id":"` + id + `","client_name":"E","redirect_uris":["https://e.example.com/cb"],"response_types":["token"]}`,
		"not json":            `<html>`,
	} {
		if _, err := ParseClientMetadataDocument(id, []byte(document)); !errors.Is(err, ErrInvalidClientMetadata) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// claude.ai's metadata document also declares the jwt-bearer grant. Grant
// types the server does not support are ignored; the token endpoint never
// issues them.
func TestParseClientMetadataDocumentIgnoresUnsupportedGrantTypes(t *testing.T) {
	const id = "https://claude.ai/oauth/mcp-oauth-client-metadata"
	client, err := ParseClientMetadataDocument(id, []byte(`{"client_id":"`+id+`","client_name":"Claude","client_uri":"https://claude.ai","redirect_uris":["https://claude.ai/api/mcp/auth_callback"],"grant_types":["authorization_code","refresh_token","urn:ietf:params:oauth:grant-type:jwt-bearer"],"response_types":["code"],"token_endpoint_auth_method":"none"}`))
	if err != nil || client.Name != "Claude" || client.Host() != "claude.ai" || len(client.RedirectURIs) != 1 {
		t.Fatalf("client = %+v, err = %v", client, err)
	}
}

func TestNewRegisteredClient(t *testing.T) {
	client, err := NewRegisteredClient("otk_client_x", ClientMetadata{RedirectURIs: []string{"http://localhost:6274/oauth/callback"}})
	if err != nil || client.Name != "localhost" || client.Host() != "" {
		t.Fatalf("client = %+v, err = %v", client, err)
	}
	if _, err := NewRegisteredClient("otk_client_x", ClientMetadata{ClientName: "X"}); err == nil {
		t.Fatal("registration without redirect_uris accepted")
	}
}

func TestScopes(t *testing.T) {
	cases := map[string][]Scope{
		"":                                {ScopeTimeRead},
		"time:write":                      {ScopeTimeWrite},
		"time:write time:read time:write": {ScopeTimeRead, ScopeTimeWrite},
		"offline_access":                  {ScopeTimeRead},
		"time:write offline_access":       {ScopeTimeWrite},
	}
	for raw, want := range cases {
		got, err := ParseScopes(raw)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("ParseScopes(%q) = %v, %v", raw, got, err)
		}
	}
	if _, err := ParseScopes("time:read admin"); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("unknown scope: err = %v", err)
	}
	if _, err := ParseScopes("offline_access foo"); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("unknown scope next to offline_access: err = %v", err)
	}
	granted := []Scope{ScopeTimeRead, ScopeTimeWrite}
	if got, err := NarrowScopes(granted, "offline_access"); err != nil || !slices.Equal(got, granted) {
		t.Errorf("offline_access-only narrowing = %v, %v", got, err)
	}
	if got, err := NarrowScopes(granted, "time:read"); err != nil || !slices.Equal(got, []Scope{ScopeTimeRead}) {
		t.Errorf("narrowing = %v, %v", got, err)
	}
	if got, err := NarrowScopes(granted, ""); err != nil || !slices.Equal(got, granted) {
		t.Errorf("empty narrowing = %v, %v", got, err)
	}
	if _, err := NarrowScopes([]Scope{ScopeTimeRead}, "time:read time:write"); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("widening accepted: %v", err)
	}
}

func TestParseSite(t *testing.T) {
	for raw, issuer := range map[string]string{
		"https://track.example.com/":   "https://track.example.com",
		" https://example.com/tickly ": "https://example.com/tickly",
		"http://localhost:8080":        "http://localhost:8080",
		"http://127.0.0.1:3000/":       "http://127.0.0.1:3000",
	} {
		site, err := ParseSite(raw)
		if err != nil || site.Issuer != issuer || site.Resource() != issuer+"/mcp" {
			t.Errorf("ParseSite(%q) = %+v, %v", raw, site, err)
		}
	}
	for _, raw := range []string{"", "http://track.example.com", "ftp://example.com", "https://example.com/?x=1", "https://u@example.com"} {
		if _, err := ParseSite(raw); err == nil {
			t.Errorf("ParseSite(%q) accepted", raw)
		}
	}
}

func TestTokens(t *testing.T) {
	access, err := NewToken(TokenKindAccess)
	if err != nil || !IsAccessToken(access) || len(access) != len(AccessTokenPrefix)+43 {
		t.Fatalf("access token %q, err %v", access, err)
	}
	refresh, _ := NewToken(TokenKindRefresh)
	if IsAccessToken(refresh) || !strings.HasPrefix(refresh, RefreshTokenPrefix) {
		t.Fatalf("refresh token %q", refresh)
	}
	if HashSecret(access) == HashSecret(refresh) || len(HashSecret(access)) != 64 {
		t.Fatal("hash is not a SHA-256 hex digest")
	}
	grant := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := RefreshTokenExpiry(grant, grant); !got.Equal(grant.Add(30 * 24 * time.Hour)) {
		t.Errorf("idle expiry = %v", got)
	}
	late := grant.Add(170 * 24 * time.Hour)
	if got := RefreshTokenExpiry(late, grant); !got.Equal(grant.Add(GrantMaxLifetime)) {
		t.Errorf("capped expiry = %v", got)
	}
}
