package application_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

func TestRefreshRotatesAndReuseRevokesFamily(t *testing.T) {
	f := newFixture(t)
	first := f.tokens("time:read time:write")
	f.now = f.now.Add(time.Minute)
	second, err := f.refresh(first.RefreshToken, "")
	if err != nil || second.RefreshToken == first.RefreshToken || len(second.Scopes) != 2 {
		t.Fatalf("refresh = %+v, err = %v", second, err)
	}
	if !f.verify(first.AccessToken) || !f.verify(second.AccessToken) {
		t.Fatal("rotation must not revoke unexpired access tokens")
	}
	_, err = f.refresh(first.RefreshToken, "")
	requireOAuthError(t, err, "invalid_grant")
	if f.verify(second.AccessToken) || f.verify(first.AccessToken) {
		t.Fatal("refresh token reuse did not revoke the family")
	}
	_, err = f.refresh(second.RefreshToken, "")
	requireOAuthError(t, err, "invalid_grant")
	if grants, _ := f.service.ListGrants(context.Background(), f.userID); len(grants) != 0 {
		t.Fatalf("revoked grant still listed: %+v", grants)
	}
}

func TestRefreshScopeMayOnlyNarrow(t *testing.T) {
	f := newFixture(t)
	read := f.tokens("time:read")
	_, err := f.refresh(read.RefreshToken, "time:read time:write")
	requireOAuthError(t, err, "invalid_scope")

	both := f.tokens("time:read time:write")
	narrowed, err := f.refresh(both.RefreshToken, "time:read")
	if err != nil || !slices.Equal(narrowed.Scopes, []domain.Scope{domain.ScopeTimeRead}) {
		t.Fatalf("narrowed = %+v, err = %v", narrowed, err)
	}
	info, _, _ := f.service.VerifyAccessToken(context.Background(), narrowed.AccessToken)
	if !slices.Equal(info.Scopes, []domain.Scope{domain.ScopeTimeRead}) {
		t.Fatalf("narrowed access token scopes = %v", info.Scopes)
	}
	// The next refresh can return to the full grant.
	full, err := f.refresh(narrowed.RefreshToken, "")
	if err != nil || len(full.Scopes) != 2 {
		t.Fatalf("full = %+v, err = %v", full, err)
	}
}

func TestRefreshRejectsOtherClientAndInactiveUser(t *testing.T) {
	f := newFixture(t)
	tokens := f.tokens("")
	_, err := f.service.Refresh(context.Background(), application.RefreshRequest{RefreshToken: tokens.RefreshToken, ClientID: "otk_client_other"})
	requireOAuthError(t, err, "invalid_grant")
	_, err = f.refresh(tokens.AccessToken, "")
	requireOAuthError(t, err, "invalid_grant")

	f.users.inactive[f.userID] = true
	_, err = f.refresh(tokens.RefreshToken, "")
	requireOAuthError(t, err, "invalid_grant")
	if f.verify(tokens.AccessToken) {
		t.Fatal("access token of an inactive user verified")
	}
}

func TestAccessTokenExpiresAndResourceMustMatch(t *testing.T) {
	f := newFixture(t)
	tokens := f.tokens("")
	f.now = f.now.Add(domain.AccessTokenLifetime)
	if f.verify(tokens.AccessToken) {
		t.Fatal("expired access token verified")
	}
	if f.verify(tokens.RefreshToken) {
		t.Fatal("refresh token accepted as access token")
	}
	other := application.NewService(application.Config{
		Store: nil, SiteURL: siteReader{url: "https://other.example.com"},
	})
	if _, ok, _ := other.VerifyAccessToken(context.Background(), "api-token-without-prefix"); ok {
		t.Fatal("non-OAuth token verified")
	}
}

func TestRevoke(t *testing.T) {
	f := newFixture(t)
	tokens := f.tokens("")
	if err := f.service.Revoke(context.Background(), "otk_at_unknown", f.client.ID); err != nil {
		t.Fatalf("unknown token: %v", err)
	}
	if err := f.service.Revoke(context.Background(), tokens.AccessToken, "otk_client_other"); err != nil || !f.verify(tokens.AccessToken) {
		t.Fatalf("another client revoked the token: %v", err)
	}
	if err := f.service.Revoke(context.Background(), tokens.AccessToken, f.client.ID); err != nil {
		t.Fatal(err)
	}
	if f.verify(tokens.AccessToken) {
		t.Fatal("revoked access token verified")
	}
	_, err := f.refresh(tokens.RefreshToken, "")
	requireOAuthError(t, err, "invalid_grant")
}

func TestGrantRevocation(t *testing.T) {
	f := newFixture(t)
	first := f.tokens("")
	second := f.tokens("")
	grants, _ := f.service.ListGrants(context.Background(), f.userID)
	if len(grants) != 2 {
		t.Fatalf("grants = %+v", grants)
	}
	other := f.insertUser("other@example.com")
	if err := f.service.RevokeGrant(context.Background(), other, grants[0].ID); !errors.Is(err, application.ErrGrantNotFound) {
		t.Fatalf("another user revoked the grant: %v", err)
	}
	if err := f.service.RevokeGrant(context.Background(), f.userID, grants[0].ID); err != nil {
		t.Fatal(err)
	}
	if f.verify(second.AccessToken) || !f.verify(first.AccessToken) {
		t.Fatal("revoking one grant must revoke only its tokens")
	}
	if err := f.service.RevokeUserGrants(context.Background(), f.userID); err != nil {
		t.Fatal(err)
	}
	if f.verify(first.AccessToken) {
		t.Fatal("RevokeUserGrants left a usable token")
	}
}

func TestClientMetadataDocumentIsCached(t *testing.T) {
	f := newFixture(t)
	const clientID = "https://client.example.com/oauth/meta.json"
	f.fetcher.documents[clientID] = application.FetchedDocument{
		Body:     []byte(`{"client_id":"` + clientID + `","client_name":"Metadata client","redirect_uris":["https://client.example.com/cb"]}`),
		CacheFor: time.Minute,
	}
	params := f.params("")
	params.ClientID = clientID
	params.RedirectURI = "https://client.example.com/cb"
	requestID := f.start(params)
	f.start(params)
	if f.fetcher.calls.Load() != 1 {
		t.Fatalf("fetched %d times, want 1 (cached)", f.fetcher.calls.Load())
	}
	pending, _ := f.service.PendingAuthorizationRequest(context.Background(), requestID)
	if pending.ClientName != "Metadata client" || pending.ClientHost != "client.example.com" {
		t.Fatalf("pending = %+v", pending)
	}
	// The minimum cache lifetime is five minutes, even when headers ask less.
	f.now = f.now.Add(4 * time.Minute)
	f.start(params)
	f.now = f.now.Add(2 * time.Minute)
	f.start(params)
	if f.fetcher.calls.Load() != 2 {
		t.Fatalf("fetched %d times, want 2", f.fetcher.calls.Load())
	}
}

func TestCleanup(t *testing.T) {
	f := newFixture(t)
	live := f.tokens("")
	f.start(f.params(""))
	f.approve(f.start(f.params("")))
	stale, err := f.service.RegisterClient(context.Background(), domain.ClientMetadata{ClientName: "Stale", RedirectURIs: []string{"https://stale.example.com/cb"}})
	if err != nil {
		t.Fatal(err)
	}
	// Keep the first grant alive; everything else goes stale.
	f.now = f.now.Add(20 * 24 * time.Hour)
	if _, err := f.refresh(live.RefreshToken, ""); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(11 * 24 * time.Hour)
	if _, err := f.service.Cleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := count(t, f, `select count(*) from oauth_authorization_requests`); n != 0 {
		t.Errorf("%d requests left", n)
	}
	if n := count(t, f, `select count(*) from oauth_authorization_codes`); n != 0 {
		t.Errorf("%d codes left", n)
	}
	if n := count(t, f, `select count(*) from oauth_tokens`); n != 1 {
		t.Errorf("%d tokens left, want only the live refresh token", n)
	}
	if n := count(t, f, `select count(*) from oauth_grants`); n != 1 {
		t.Errorf("%d grants left, want only the live grant", n)
	}
	if n := count(t, f, `select count(*) from oauth_clients where client_id = $1`, stale.ID); n != 0 {
		t.Error("unused DCR client kept after 30 days")
	}
	if n := count(t, f, `select count(*) from oauth_clients where client_id = $1`, f.client.ID); n != 1 {
		t.Error("DCR client with a grant was deleted")
	}
	if _, err := f.service.Cleanup(context.Background()); err != nil {
		t.Fatal("cleanup is not idempotent:", err)
	}
}
