package bootstrap

import (
	"context"
	"errors"
	"sync"
	"testing"

	instanceadminapplication "opentoggl/backend/apps/backend/internal/instance-admin/application"
	instanceadmindomain "opentoggl/backend/apps/backend/internal/instance-admin/domain"
	"opentoggl/backend/apps/backend/internal/platform/safehttp"

	"github.com/go-jose/go-jose/v4"
)

func TestOIDCLoginProvisionsThenReusesBindingAndRejectsReplay(t *testing.T) {
	f := newOIDCSecurityFixture(t, newOIDCTestProvider(t, "", jose.RS256), true)

	flow := f.start(t)
	code := f.provider.grant(flow, "sub-1", "new.user@example.com", nil)
	requireOIDCLoggedIn(t, f.callback(flow, code, flow.cookie))
	var bound int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM identity_oidc_bindings b JOIN identity_users u ON u.id=b.user_id WHERE b.issuer=$1 AND b.subject='sub-1' AND u.email='new.user@example.com'`, f.provider.issuer).Scan(&bound); err != nil || bound != 1 {
		t.Fatalf("provisioned user is not bound to the subject: %d %v", bound, err)
	}

	// The same callback again: the state is gone and the code is spent.
	requireOIDCRejected(t, f.callback(flow, code, flow.cookie), "invalid_callback")

	again := f.start(t)
	requireOIDCLoggedIn(t, f.callback(again, f.provider.grant(again, "sub-1", "renamed@elsewhere.net", nil), again.cookie))
	var users int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM identity_users`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("a second login through the binding must not create a user: %d %v", users, err)
	}
}

// A callback without the starting browser's cookie must fail without burning
// that browser's in-flight login.
func TestOIDCCallbackFromAnotherBrowserDoesNotConsumeState(t *testing.T) {
	f := newOIDCSecurityFixture(t, newOIDCTestProvider(t, "", jose.RS256), true)
	victim := f.start(t)
	attacker := f.start(t)
	code := f.provider.grant(victim, "sub-victim", "victim@example.com", nil)

	requireOIDCRejected(t, f.callback(victim, code, ""), "invalid_callback")
	requireOIDCRejected(t, f.callback(victim, code, attacker.cookie), "invalid_callback")
	requireOIDCRejected(t, f.callback(victim, code, oidcBrowserCookie+"=short"), "invalid_callback")

	requireOIDCLoggedIn(t, f.callback(victim, code, victim.cookie))
}

func TestOIDCCallbackRejectsExpiredState(t *testing.T) {
	f := newOIDCSecurityFixture(t, newOIDCTestProvider(t, "", jose.RS256), true)
	flow := f.start(t)
	code := f.provider.grant(flow, "sub-1", "user@example.com", nil)
	// Redis drops the entry when its ten-minute TTL elapses.
	if err := f.app.Platform.Cache.Del(context.Background(), oidcStateKey(flow.state)); err != nil {
		t.Fatal(err)
	}
	requireOIDCRejected(t, f.callback(flow, code, flow.cookie), "invalid_callback")
}

func TestOIDCCallbackRejectsNonceMismatch(t *testing.T) {
	f := newOIDCSecurityFixture(t, newOIDCTestProvider(t, "", jose.RS256), true)
	flow := f.start(t)
	code := f.provider.grant(flow, "sub-1", "user@example.com", func(grant *oidcTestGrant) { grant.claims.Nonce = "nonce-of-another-login" })
	requireOIDCRejected(t, f.callback(flow, code, flow.cookie), "verification_failed")
}

// A code issued for another login's PKCE challenge cannot be redeemed here:
// the provider refuses the exchange because our verifier does not match.
func TestOIDCCallbackRejectsCodeFromAnotherPKCEFlow(t *testing.T) {
	f := newOIDCSecurityFixture(t, newOIDCTestProvider(t, "", jose.RS256), true)
	flow := f.start(t)
	other := f.start(t)
	injected := f.provider.grant(flow, "sub-1", "user@example.com", func(grant *oidcTestGrant) { grant.challenge = other.challenge })
	requireOIDCRejected(t, f.callback(flow, injected, flow.cookie), "verification_failed")
}

func TestOIDCCallbackRejectsWrongAudienceAndUnverifiedOrForeignEmail(t *testing.T) {
	f := newOIDCSecurityFixture(t, newOIDCTestProvider(t, "", jose.RS256), true)
	for name, test := range map[string]struct {
		email  string
		mutate func(*oidcTestGrant)
		want   string
	}{
		"audience":   {email: "user@example.com", mutate: func(grant *oidcTestGrant) { grant.claims.Audience = "another-client" }, want: "verification_failed"},
		"expired":    {email: "user@example.com", mutate: func(grant *oidcTestGrant) { grant.claims.Expiry = 1 }, want: "verification_failed"},
		"unverified": {email: "user@example.com", mutate: func(grant *oidcTestGrant) { grant.claims.EmailVerified = false }, want: "email_unverified"},
		"domain":     {email: "user@elsewhere.net", want: "email_not_allowed"},
	} {
		flow := f.start(t)
		code := f.provider.grant(flow, "sub-"+name, test.email, test.mutate)
		requireOIDCRejected(t, f.callback(flow, code, flow.cookie), test.want)
	}
}

func TestOIDCCallbackRejectsRevisionChangeMidFlow(t *testing.T) {
	f := newOIDCSecurityFixture(t, newOIDCTestProvider(t, "", jose.RS256), true)
	flow := f.start(t)
	code := f.provider.grant(flow, "sub-1", "user@example.com", nil)
	f.saveConfig(t, func(config *instanceadmindomain.OIDCConfig) { config.AllowedEmailDomains = []string{"example.org"} })
	requireOIDCRejected(t, f.callback(flow, code, flow.cookie), "configuration_changed")
}

// Without the operator opt-in, a provider on loopback or a private network is
// never contacted: not for login and not for the admin discovery test.
func TestOIDCRefusesPrivateNetworkProviderWithoutOptIn(t *testing.T) {
	f := newOIDCSecurityFixture(t, newOIDCTestProvider(t, "", jose.RS256), false)

	response := f.get("/auth/oidc/login", "")
	if response.Header().Get("Location") != oidcLoginErrorRedirect+"unavailable" {
		t.Fatalf("login must be unavailable, got %d %q", response.Code, response.Header().Get("Location"))
	}
	cache := newOIDCProviderCache(f.app.Platform.OIDC.HTTPClient())
	_, err := cache.Discover(context.Background(), f.provider.issuer)
	if !errors.Is(err, instanceadminapplication.ErrOIDCDiscoveryForbiddenTarget) || !errors.Is(err, safehttp.ErrForbiddenTarget) {
		t.Fatalf("expected the forbidden-target class, got %v", err)
	}
	if _, total := f.provider.hits(); total != 0 {
		t.Fatalf("the private provider received %d requests", total)
	}
}

func TestOIDCRejectsProviderWithNonHTTPSEndpoint(t *testing.T) {
	for _, endpoint := range []string{"authorization", "token", "jwks"} {
		provider := newOIDCTestProvider(t, "", jose.RS256)
		provider.mutateMetadata = func(metadata *oidcTestMetadata) {
			switch endpoint {
			case "authorization":
				metadata.AuthorizationEndpoint = "http://idp.example.net/authorize"
			case "token":
				metadata.TokenEndpoint = "http://169.254.169.254/latest/meta-data"
			default:
				metadata.JWKSURI = "http://localhost:6379/jwks"
			}
		}
		f := newOIDCSecurityFixture(t, provider, true)
		cache := newOIDCProviderCache(f.app.Platform.OIDC.HTTPClient())
		if _, err := cache.Discover(context.Background(), provider.issuer); !errors.Is(err, instanceadminapplication.ErrOIDCDiscoveryInsecureEndpoint) {
			t.Fatalf("%s: expected the insecure-endpoint class, got %v", endpoint, err)
		}
		if location := f.get("/auth/oidc/login", "").Header().Get("Location"); location != oidcLoginErrorRedirect+"unavailable" {
			t.Fatalf("%s: login must be unavailable, got %q", endpoint, location)
		}
	}
}

// Authentik publishes a per-application issuer that ends with a slash and signs
// with ES256 when configured with an EC key.
func TestOIDCLoginWithTrailingSlashIssuerAndES256(t *testing.T) {
	provider := newOIDCTestProvider(t, "/application/o/opentickly/", jose.ES256)
	f := newOIDCSecurityFixture(t, provider, true)
	flow := f.start(t)
	requireOIDCLoggedIn(t, f.callback(flow, provider.grant(flow, "sub-1", "user@example.com", nil), flow.cookie))
}

// The discovered provider is reused within a configuration revision, shared by
// concurrent cold logins, and discarded by any saved change.
func TestOIDCProviderCacheFollowsConfigurationRevision(t *testing.T) {
	provider := newOIDCTestProvider(t, "", jose.RS256)
	f := newOIDCSecurityFixture(t, provider, true)
	cache := newOIDCProviderCache(f.app.Platform.OIDC.HTTPClient())
	config, err := f.store.GetOIDCConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	var group sync.WaitGroup
	failures := make(chan error, 8)
	for range 8 {
		group.Go(func() {
			if _, err := cache.forConfig(context.Background(), config); err != nil {
				failures <- err
			}
		})
	}
	group.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	if discoveries, _ := provider.hits(); discoveries != 1 {
		t.Fatalf("concurrent cold lookups must share one discovery, got %d", discoveries)
	}

	saved := f.saveConfig(t, func(config *instanceadmindomain.OIDCConfig) { config.ProviderName = "Renamed" })
	if _, err := cache.forConfig(context.Background(), saved); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.forConfig(context.Background(), saved); err != nil {
		t.Fatal(err)
	}
	if discoveries, _ := provider.hits(); discoveries != 2 {
		t.Fatalf("a saved change must discard the cached provider exactly once, got %d discoveries", discoveries)
	}
}

// A failed discovery must not be cached: the next login tries again.
func TestOIDCProviderCacheDoesNotKeepFailures(t *testing.T) {
	provider := newOIDCTestProvider(t, "", jose.RS256)
	f := newOIDCSecurityFixture(t, provider, true)
	provider.mu.Lock()
	provider.mutateMetadata = func(metadata *oidcTestMetadata) { metadata.TokenEndpoint = "http://idp.example.net/token" }
	provider.mu.Unlock()
	if location := f.get("/auth/oidc/login", "").Header().Get("Location"); location != oidcLoginErrorRedirect+"unavailable" {
		t.Fatalf("expected unavailable, got %q", location)
	}
	provider.mu.Lock()
	provider.mutateMetadata = nil
	provider.mu.Unlock()
	f.start(t)
}
