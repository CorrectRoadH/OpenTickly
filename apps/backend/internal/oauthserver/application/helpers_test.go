package application_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
	oauthpostgres "opentoggl/backend/apps/backend/internal/oauthserver/infra/postgres"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

const (
	testSite     = "https://track.example.com"
	testResource = testSite + "/mcp"
	testRedirect = "http://127.0.0.1:43123/callback"
	testVerifier = "verifier-verifier-verifier-verifier-verifier-01"
)

type siteReader struct{ url string }

func (reader siteReader) ReadSiteURL(context.Context) string { return reader.url }

type fakeFetcher struct {
	documents map[string]application.FetchedDocument
	calls     atomic.Int32
}

func (fetcher *fakeFetcher) Fetch(_ context.Context, clientID string) (application.FetchedDocument, error) {
	fetcher.calls.Add(1)
	document, ok := fetcher.documents[clientID]
	if !ok {
		return application.FetchedDocument{}, errors.New("not reachable")
	}
	return document, nil
}

type activeUsers struct{ inactive map[int64]bool }

func (users *activeUsers) IsActiveUser(_ context.Context, userID int64) (bool, error) {
	return !users.inactive[userID], nil
}

type fixture struct {
	t       *testing.T
	db      *pgtest.Database
	service *application.Service
	fetcher *fakeFetcher
	users   *activeUsers
	now     time.Time
	userID  int64
	client  domain.Client
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		t:       t,
		db:      pgtest.OpenEphemeral(t),
		fetcher: &fakeFetcher{documents: map[string]application.FetchedDocument{}},
		users:   &activeUsers{inactive: map[int64]bool{}},
		now:     time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC),
	}
	f.service = application.NewService(application.Config{
		Store:   oauthpostgres.NewStore(f.db.Pool),
		SiteURL: siteReader{url: testSite + "/"},
		Fetcher: f.fetcher,
		Users:   f.users,
		Now:     func() time.Time { return f.now },
	})
	f.userID = f.insertUser("owner@example.com")
	client, err := f.service.RegisterClient(context.Background(), domain.ClientMetadata{
		ClientName: "Test client", RedirectURIs: []string{"http://127.0.0.1/callback"},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.client = client
	return f
}

func (f *fixture) insertUser(email string) int64 {
	f.t.Helper()
	var id int64
	err := f.db.Pool.QueryRow(context.Background(), `
		insert into identity_users (email, full_name, password_hash, api_token, state, product_emails_disable_code, weekly_report_disable_code)
		values ($1, 'Owner', 'x', $1, 'active', $1, $1) returning id`, email).Scan(&id)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (f *fixture) params(scope string) application.AuthorizeParams {
	return application.AuthorizeParams{
		ResponseType: "code", ClientID: f.client.ID, RedirectURI: testRedirect,
		CodeChallenge: challenge(testVerifier), CodeChallengeMethod: "S256",
		State: "state-123", Resource: testResource, Scope: scope,
	}
}

// start runs /oauth/authorize and returns the pending request ID.
func (f *fixture) start(params application.AuthorizeParams) string {
	f.t.Helper()
	target, err := f.service.StartAuthorization(context.Background(), params)
	if err != nil {
		f.t.Fatal(err)
	}
	prefix := testSite + "/oauth/consent?request="
	if !strings.HasPrefix(target, prefix) {
		f.t.Fatalf("authorize redirected to %q", target)
	}
	return strings.TrimPrefix(target, prefix)
}

// approve returns the authorization code from the approve redirect.
func (f *fixture) approve(requestID string) string {
	f.t.Helper()
	redirect, err := f.service.ApproveAuthorizationRequest(context.Background(), requestID, f.userID)
	if err != nil {
		f.t.Fatal(err)
	}
	query := mustQuery(f.t, redirect)
	if query.Get("state") != "state-123" || query.Get("iss") != testSite || query.Get("code") == "" {
		f.t.Fatalf("approve redirect %q", redirect)
	}
	return query.Get("code")
}

func (f *fixture) exchange(code string) (application.TokenResponse, error) {
	return f.service.ExchangeCode(context.Background(), application.CodeExchange{
		Code: code, RedirectURI: testRedirect, ClientID: f.client.ID, CodeVerifier: testVerifier, Resource: testResource,
	})
}

func (f *fixture) tokens(scope string) application.TokenResponse {
	f.t.Helper()
	response, err := f.exchange(f.approve(f.start(f.params(scope))))
	if err != nil {
		f.t.Fatal(err)
	}
	return response
}

func (f *fixture) refresh(token, scope string) (application.TokenResponse, error) {
	return f.service.Refresh(context.Background(), application.RefreshRequest{RefreshToken: token, ClientID: f.client.ID, Scope: scope})
}

func (f *fixture) verify(token string) bool {
	f.t.Helper()
	_, ok, err := f.service.VerifyAccessToken(context.Background(), token)
	if err != nil {
		f.t.Fatal(err)
	}
	return ok
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Query()
}

func requireOAuthError(t *testing.T, err error, code string) {
	t.Helper()
	var oauthErr *application.Error
	if !errors.As(err, &oauthErr) || oauthErr.Code != code {
		t.Fatalf("err = %v, want OAuth error %s", err, code)
	}
}

func count(t *testing.T, f *fixture, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(fmt.Errorf("%s: %w", query, err))
	}
	return n
}
