package application_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

func TestAuthorizationCodeFlow(t *testing.T) {
	f := newFixture(t)
	requestID := f.start(f.params("time:write time:read"))
	pending, err := f.service.PendingAuthorizationRequest(context.Background(), requestID)
	if err != nil || pending.ClientName != "Test client" || pending.ClientHost != "" || pending.RedirectHost != "127.0.0.1" ||
		!slices.Equal(pending.Scopes, []domain.Scope{domain.ScopeTimeRead, domain.ScopeTimeWrite}) {
		t.Fatalf("pending = %+v, err = %v", pending, err)
	}
	code := f.approve(requestID)
	if _, err := f.service.PendingAuthorizationRequest(context.Background(), requestID); !errors.Is(err, application.ErrRequestNotFound) {
		t.Fatalf("approved request still pending: %v", err)
	}
	if _, err := f.service.ApproveAuthorizationRequest(context.Background(), requestID, f.userID); !errors.Is(err, application.ErrRequestNotFound) {
		t.Fatalf("second approval: %v", err)
	}
	tokens, err := f.exchange(code)
	if err != nil || !strings.HasPrefix(tokens.AccessToken, "otk_at_") || !strings.HasPrefix(tokens.RefreshToken, "otk_rt_") || tokens.ExpiresIn != 3600 {
		t.Fatalf("tokens = %+v, err = %v", tokens, err)
	}
	info, ok, err := f.service.VerifyAccessToken(context.Background(), tokens.AccessToken)
	if err != nil || !ok || info.UserID != f.userID || len(info.Scopes) != 2 {
		t.Fatalf("verify = %+v %v %v", info, ok, err)
	}
	grants, err := f.service.ListGrants(context.Background(), f.userID)
	if err != nil || len(grants) != 1 || grants[0].ClientName != "Test client" || grants[0].LastUsedAt == nil {
		t.Fatalf("grants = %+v, err = %v", grants, err)
	}
	if count(t, f, `select count(*) from oauth_tokens where token_hash = $1`, tokens.AccessToken) != 0 {
		t.Fatal("a plaintext token was stored")
	}
}

func TestDenyRedirectsWithAccessDenied(t *testing.T) {
	f := newFixture(t)
	requestID := f.start(f.params(""))
	redirect, err := f.service.DenyAuthorizationRequest(context.Background(), requestID)
	if err != nil {
		t.Fatal(err)
	}
	query := mustQuery(t, redirect)
	if query.Get("error") != "access_denied" || query.Get("state") != "state-123" || query.Get("iss") != testSite || query.Has("code") {
		t.Fatalf("deny redirect %q", redirect)
	}
	if _, err := f.service.ApproveAuthorizationRequest(context.Background(), requestID, f.userID); !errors.Is(err, application.ErrRequestNotFound) {
		t.Fatalf("approve after deny: %v", err)
	}
}

func TestAuthorizationRequestExpires(t *testing.T) {
	f := newFixture(t)
	requestID := f.start(f.params(""))
	f.now = f.now.Add(domain.AuthorizationRequestTTL)
	if _, err := f.service.ApproveAuthorizationRequest(context.Background(), requestID, f.userID); !errors.Is(err, application.ErrRequestNotFound) {
		t.Fatalf("expired request approved: %v", err)
	}
}

func TestAuthorizeValidation(t *testing.T) {
	f := newFixture(t)
	for name, mutate := range map[string]func(*application.AuthorizeParams){
		"unknown client":       func(p *application.AuthorizeParams) { p.ClientID = "otk_client_unknown" },
		"unregistered":         func(p *application.AuthorizeParams) { p.RedirectURI = "https://evil.example.com/cb" },
		"loopback other path":  func(p *application.AuthorizeParams) { p.RedirectURI = "http://127.0.0.1:43123/other" },
		"unreachable metadata": func(p *application.AuthorizeParams) { p.ClientID = "https://client.example.com/meta.json" },
	} {
		params := f.params("")
		mutate(&params)
		var pageErr *application.PageError
		if _, err := f.service.StartAuthorization(context.Background(), params); !errors.As(err, &pageErr) {
			t.Errorf("%s: err = %v, want an error page", name, err)
		}
	}
	for name, test := range map[string]struct {
		mutate func(*application.AuthorizeParams)
		code   string
	}{
		"resource":      {func(p *application.AuthorizeParams) { p.Resource = "https://other.example.com/mcp" }, "invalid_target"},
		"no resource":   {func(p *application.AuthorizeParams) { p.Resource = "" }, "invalid_target"},
		"plain pkce":    {func(p *application.AuthorizeParams) { p.CodeChallengeMethod = "plain" }, "invalid_request"},
		"no challenge":  {func(p *application.AuthorizeParams) { p.CodeChallenge = "" }, "invalid_request"},
		"no state":      {func(p *application.AuthorizeParams) { p.State = "" }, "invalid_request"},
		"unknown scope": {func(p *application.AuthorizeParams) { p.Scope = "time:read admin" }, "invalid_scope"},
		"token flow":    {func(p *application.AuthorizeParams) { p.ResponseType = "token" }, "unsupported_response_type"},
	} {
		params := f.params("")
		test.mutate(&params)
		target, err := f.service.StartAuthorization(context.Background(), params)
		if err != nil {
			t.Errorf("%s: err = %v", name, err)
			continue
		}
		query := mustQuery(t, target)
		if !strings.HasPrefix(target, "http://127.0.0.1:43123/callback?") || query.Get("error") != test.code || query.Get("iss") != testSite {
			t.Errorf("%s: redirected to %q", name, target)
		}
	}
	if count(t, f, `select count(*) from oauth_authorization_requests`) != 0 {
		t.Fatal("an invalid request was stored")
	}
}

func TestSiteURLRequired(t *testing.T) {
	f := newFixture(t)
	service := application.NewService(application.Config{SiteURL: siteReader{url: "http://track.example.com"}})
	if _, err := service.StartAuthorization(context.Background(), f.params("")); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("plain-http site: %v", err)
	}
}

func TestCodeIsSingleUseAndReuseRevokesTokens(t *testing.T) {
	f := newFixture(t)
	code := f.approve(f.start(f.params("time:read")))
	tokens, err := f.exchange(code)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.exchange(code)
	requireOAuthError(t, err, "invalid_grant")
	if f.verify(tokens.AccessToken) {
		t.Fatal("access token survived code reuse")
	}
	_, err = f.refresh(tokens.RefreshToken, "")
	requireOAuthError(t, err, "invalid_grant")
}

func TestCodeBindingChecks(t *testing.T) {
	f := newFixture(t)
	code := f.approve(f.start(f.params("")))
	bad := []struct {
		name     string
		exchange application.CodeExchange
		code     string
	}{
		{"verifier", application.CodeExchange{Code: code, RedirectURI: testRedirect, ClientID: f.client.ID, CodeVerifier: strings.Repeat("x", 43), Resource: testResource}, "invalid_grant"},
		{"redirect", application.CodeExchange{Code: code, RedirectURI: "http://127.0.0.1:1/callback", ClientID: f.client.ID, CodeVerifier: testVerifier, Resource: testResource}, "invalid_grant"},
		{"client", application.CodeExchange{Code: code, RedirectURI: testRedirect, ClientID: "otk_client_other", CodeVerifier: testVerifier, Resource: testResource}, "invalid_grant"},
		{"resource", application.CodeExchange{Code: code, RedirectURI: testRedirect, ClientID: f.client.ID, CodeVerifier: testVerifier, Resource: "https://other.example.com/mcp"}, "invalid_target"},
		{"missing", application.CodeExchange{Code: code, RedirectURI: testRedirect, ClientID: f.client.ID, CodeVerifier: testVerifier}, "invalid_request"},
		{"unknown", application.CodeExchange{Code: "nope", RedirectURI: testRedirect, ClientID: f.client.ID, CodeVerifier: testVerifier, Resource: testResource}, "invalid_grant"},
	}
	for _, test := range bad {
		_, err := f.service.ExchangeCode(context.Background(), test.exchange)
		requireOAuthError(t, err, test.code)
	}
	// Failed attempts do not burn the code for its legitimate holder.
	if _, err := f.exchange(code); err != nil {
		t.Fatalf("valid exchange after failed attempts: %v", err)
	}
}

func TestCodeExpires(t *testing.T) {
	f := newFixture(t)
	code := f.approve(f.start(f.params("")))
	f.now = f.now.Add(domain.AuthorizationCodeTTL)
	_, err := f.exchange(code)
	requireOAuthError(t, err, "invalid_grant")
}
