// Package application implements the OAuth 2.1 authorization server used by
// the MCP endpoint (docs/mcp/oauth.md).
package application

import (
	"context"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

const (
	minMetadataCache = 5 * time.Minute
	maxMetadataCache = 24 * time.Hour
)

type Config struct {
	Store   Store
	SiteURL SiteURLReader
	Fetcher ClientMetadataFetcher
	Users   UserStatus
	Now     func() time.Time
}

type Service struct {
	store   Store
	siteURL SiteURLReader
	fetcher ClientMetadataFetcher
	users   UserStatus
	now     func() time.Time
}

func NewService(cfg Config) *Service {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Service{store: cfg.Store, siteURL: cfg.SiteURL, fetcher: cfg.Fetcher, users: cfg.Users, now: now}
}

// Site returns the issuer derived from the site URL, or ErrUnavailable.
func (service *Service) Site(ctx context.Context) (domain.Site, error) {
	site, err := domain.ParseSite(service.siteURL.ReadSiteURL(ctx))
	if err != nil {
		return domain.Site{}, ErrUnavailable
	}
	return site, nil
}

// ResolveClient loads a DCR client or a (cached) CIMD document. Any failure is
// domain.ErrInvalidClient unless the store itself failed.
func (service *Service) ResolveClient(ctx context.Context, clientID string) (domain.Client, error) {
	if clientID == "" {
		return domain.Client{}, domain.ErrInvalidClient
	}
	if !domain.IsMetadataURLClientID(clientID) {
		client, err := service.store.RegisteredClient(ctx, clientID)
		if err == domain.ErrNotFound {
			return domain.Client{}, domain.ErrInvalidClient
		}
		return client, err
	}
	if err := domain.ValidateMetadataURL(clientID); err != nil {
		return domain.Client{}, err
	}
	now := service.now()
	cached, err := service.store.CachedClientMetadata(ctx, clientID, now)
	switch {
	case err == nil:
		return domain.ParseClientMetadataDocument(clientID, cached)
	case err != domain.ErrNotFound:
		return domain.Client{}, err
	}
	fetched, err := service.fetcher.Fetch(ctx, clientID)
	if err != nil {
		return domain.Client{}, domain.ErrInvalidClient
	}
	client, err := domain.ParseClientMetadataDocument(clientID, fetched.Body)
	if err != nil {
		return domain.Client{}, domain.ErrInvalidClient
	}
	expiresAt := now.Add(clampMetadataCache(fetched.CacheFor))
	if err := service.store.PutClientMetadata(ctx, clientID, fetched.Body, now, expiresAt); err != nil {
		return domain.Client{}, err
	}
	return client, nil
}

func clampMetadataCache(requested time.Duration) time.Duration {
	switch {
	case requested < minMetadataCache:
		return minMetadataCache
	case requested > maxMetadataCache:
		return maxMetadataCache
	default:
		return requested
	}
}
