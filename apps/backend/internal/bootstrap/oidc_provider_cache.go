package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	identitysaml "opentoggl/backend/apps/backend/internal/identity/saml"
	instanceadminapplication "opentoggl/backend/apps/backend/internal/instance-admin/application"
	instanceadmindomain "opentoggl/backend/apps/backend/internal/instance-admin/domain"
	"opentoggl/backend/apps/backend/internal/platform/safehttp"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/sync/singleflight"
)

// oidcSigningAlgorithms are the ID token signatures accepted from the provider.
// go-oidc defaults to RS256 alone; symmetric and unsigned tokens stay excluded.
var oidcSigningAlgorithms = []string{
	oidc.RS256, oidc.RS384, oidc.RS512,
	oidc.ES256, oidc.ES384, oidc.ES512,
	oidc.PS256, oidc.PS384, oidc.PS512,
	oidc.EdDSA,
}

// oidcProviderCache keeps the discovered provider of the current configuration
// revision so metadata and JWKS are not fetched on every login. Every request
// to the provider goes through the SSRF-hardened client it was built with.
type oidcProviderCache struct {
	client  *http.Client
	flights singleflight.Group

	mu       sync.Mutex
	issuer   string
	revision int64
	provider *oidc.Provider
}

func newOIDCProviderCache(client *http.Client) *oidcProviderCache {
	return &oidcProviderCache{client: client}
}

// clientContext routes go-oidc and oauth2 requests through the hardened client.
func (cache *oidcProviderCache) clientContext(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, cache.client)
}

// forConfig returns the provider discovered for this exact configuration
// revision. A saved change bumps the revision, which discards the cached
// provider. The mutex only guards the cached fields, never a network request;
// concurrent logins on a cold cache share one discovery.
func (cache *oidcProviderCache) forConfig(ctx context.Context, config instanceadmindomain.OIDCConfig) (*oidc.Provider, error) {
	if provider := cache.cached(config); provider != nil {
		return provider, nil
	}
	key := strconv.FormatInt(config.Revision, 10) + " " + config.IssuerURL
	_, err, _ := cache.flights.Do(key, func() (any, error) {
		if cache.cached(config) != nil {
			return nil, nil
		}
		// The shared discovery must not die with the first caller's request;
		// the client's own timeout bounds it.
		provider, _, err := cache.discover(context.WithoutCancel(ctx), config.IssuerURL)
		if err != nil {
			return nil, err
		}
		cache.store(config, provider)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	if provider := cache.cached(config); provider != nil {
		return provider, nil
	}
	return nil, errors.New("oidc configuration changed during provider discovery")
}

func (cache *oidcProviderCache) cached(config instanceadmindomain.OIDCConfig) *oidc.Provider {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.provider != nil && cache.revision == config.Revision && cache.issuer == config.IssuerURL {
		return cache.provider
	}
	return nil
}

func (cache *oidcProviderCache) store(config instanceadmindomain.OIDCConfig, provider *oidc.Provider) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.provider != nil && cache.revision > config.Revision {
		return
	}
	cache.issuer, cache.revision, cache.provider = config.IssuerURL, config.Revision, provider
}

// Discover implements instanceadminapplication.OIDCDiscoverer without caching
// so a corrected issuer is re-fetched on every admin test.
func (cache *oidcProviderCache) Discover(ctx context.Context, issuer string) (instanceadminapplication.OIDCDiscovery, error) {
	_, discovery, err := cache.discover(ctx, issuer)
	return discovery, err
}

// discover fetches the provider metadata and classifies every failure into one
// of the instance-admin discovery errors, keeping the network cause wrapped
// for the log only.
func (cache *oidcProviderCache) discover(ctx context.Context, issuer string) (*oidc.Provider, instanceadminapplication.OIDCDiscovery, error) {
	var discovery instanceadminapplication.OIDCDiscovery
	provider, err := oidc.NewProvider(cache.clientContext(ctx), issuer)
	if errors.Is(err, safehttp.ErrForbiddenTarget) {
		return nil, discovery, fmt.Errorf("%w: %w", instanceadminapplication.ErrOIDCDiscoveryForbiddenTarget, err)
	}
	if err != nil {
		return nil, discovery, fmt.Errorf("%w: %w", instanceadminapplication.ErrOIDCDiscoveryFailed, err)
	}
	var claims struct {
		Issuer  string `json:"issuer"`
		AuthURL string `json:"authorization_endpoint"`
		Token   string `json:"token_endpoint"`
		JWKS    string `json:"jwks_uri"`
	}
	if err := provider.Claims(&claims); err != nil {
		return nil, discovery, fmt.Errorf("%w: %w", instanceadminapplication.ErrOIDCDiscoveryFailed, err)
	}
	for _, endpoint := range []string{claims.AuthURL, claims.Token, claims.JWKS} {
		if err := identitysaml.ValidateHTTPSURL(endpoint); err != nil {
			return nil, discovery, fmt.Errorf("%w: %q", instanceadminapplication.ErrOIDCDiscoveryInsecureEndpoint, endpoint)
		}
	}
	discovery = instanceadminapplication.OIDCDiscovery{Issuer: claims.Issuer, AuthorizationEndpoint: claims.AuthURL, TokenEndpoint: claims.Token, JWKSURI: claims.JWKS}
	return provider, discovery, nil
}
