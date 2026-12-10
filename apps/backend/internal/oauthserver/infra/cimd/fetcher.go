// Package cimd fetches OAuth Client ID Metadata Documents
// (draft-ietf-oauth-client-id-metadata-document) without becoming an SSRF
// pivot.
package cimd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
	"opentoggl/backend/apps/backend/internal/platform/safehttp"
)

const (
	fetchTimeout  = 5 * time.Second
	documentLimit = 64 << 10
)

var ErrDocumentRejected = errors.New("client metadata document rejected")

// Fetcher implements application.ClientMetadataFetcher.
type Fetcher struct {
	client *http.Client
	now    func() time.Time
}

var _ application.ClientMetadataFetcher = (*Fetcher)(nil)

// NewFetcher returns the production fetcher: HTTPS on port 443 only, the
// dialed address checked against private, loopback, link-local and metadata
// ranges, no proxy, no redirects, 5 s timeout and a 64 KiB body limit.
func NewFetcher() *Fetcher {
	return NewFetcherWithClient(safehttp.NewClient(safehttp.Options{RequestTimeout: fetchTimeout, DialTimeout: fetchTimeout}))
}

// NewFetcherWithClient lets tests supply a client that trusts a test server.
func NewFetcherWithClient(client *http.Client) *Fetcher {
	return &Fetcher{client: client, now: time.Now}
}

func (fetcher *Fetcher) Fetch(ctx context.Context, clientID string) (application.FetchedDocument, error) {
	if err := domain.ValidateMetadataURL(clientID); err != nil {
		return application.FetchedDocument{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, clientID, nil)
	if err != nil {
		return application.FetchedDocument{}, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := fetcher.client.Do(request)
	if err != nil {
		return application.FetchedDocument{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return application.FetchedDocument{}, fmt.Errorf("%w: HTTP %d", ErrDocumentRejected, response.StatusCode)
	}
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return application.FetchedDocument{}, fmt.Errorf("%w: content type is not application/json", ErrDocumentRejected)
	}
	if response.ContentLength > documentLimit {
		return application.FetchedDocument{}, fmt.Errorf("%w: larger than 64 KiB", ErrDocumentRejected)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, documentLimit+1))
	if err != nil {
		return application.FetchedDocument{}, err
	}
	if len(body) > documentLimit {
		return application.FetchedDocument{}, fmt.Errorf("%w: larger than 64 KiB", ErrDocumentRejected)
	}
	return application.FetchedDocument{Body: body, CacheFor: cacheLifetime(response.Header, fetcher.now())}, nil
}

// cacheLifetime reads Cache-Control max-age, then Expires. no-store and
// no-cache yield zero, which the caller raises to the 5 minute minimum.
func cacheLifetime(header http.Header, now time.Time) time.Duration {
	for _, directive := range strings.Split(header.Get("Cache-Control"), ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(strings.ToLower(directive)), "=")
		switch name {
		case "no-store", "no-cache":
			return 0
		case "max-age":
			seconds, err := strconv.ParseInt(strings.Trim(value, `"`), 10, 64)
			if err != nil || seconds < 0 {
				return 0
			}
			return time.Duration(min(seconds, int64(365*24*time.Hour/time.Second))) * time.Second
		}
	}
	if expires, err := http.ParseTime(header.Get("Expires")); err == nil && expires.After(now) {
		return expires.Sub(now)
	}
	return 0
}
