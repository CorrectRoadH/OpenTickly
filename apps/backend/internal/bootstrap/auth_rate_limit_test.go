package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/http/httperror"

	"github.com/labstack/echo/v5"
)

func authContextForIP(t *testing.T, path, ip string) *echo.Context {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, path, nil)
	request.RemoteAddr = ip + ":54321"
	return echo.New().NewContext(request, httptest.NewRecorder())
}

func assertRateLimited(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected 429 rate_limited error, got nil")
	}
	httpErr, ok := err.(*httperror.Error)
	if !ok {
		t.Fatalf("expected *httperror.Error, got %T", err)
	}
	if httpErr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected HTTP 429, got %d", httpErr.Code)
	}
	body, ok := httpErr.Message.(webapi.TwoFactorError)
	if !ok || body.Code != "rate_limited" {
		t.Fatalf("expected rate_limited TwoFactorError, got %#v", httpErr.Message)
	}
}

func TestAuthRateLimitersLoginAccountAndIP(t *testing.T) {
	limiters := newAuthRateLimiters()
	ctx := authContextForIP(t, "/web/v1/auth/login", "203.0.113.20")

	for attempt := 1; attempt <= loginAccountRateLimitBurst; attempt++ {
		if err := limiters.allowLoginAccount(ctx, "Victim@Example.com"); err != nil {
			t.Fatalf("account attempt %d should be allowed: %v", attempt, err)
		}
	}
	assertRateLimited(t, limiters.allowLoginAccount(ctx, "  victim@example.com "))
	if err := limiters.allowLoginAccount(ctx, "other@example.com"); err != nil {
		t.Fatalf("other account must not inherit the block: %v", err)
	}

	for attempt := 1; attempt <= loginIPRateLimitBurst; attempt++ {
		if err := limiters.allowLoginIP(ctx); err != nil {
			t.Fatalf("ip attempt %d should be allowed: %v", attempt, err)
		}
	}
	assertRateLimited(t, limiters.allowLoginIP(ctx))
	if err := limiters.allowLoginIP(authContextForIP(t, "/web/v1/auth/login", "203.0.113.21")); err != nil {
		t.Fatalf("other IP must not inherit the block: %v", err)
	}
}

func TestAuthRateLimitersTwoFactorLoginAndManage(t *testing.T) {
	limiters := newAuthRateLimiters()
	ctx := authContextForIP(t, twoFactorLogin, "203.0.113.30")

	for attempt := 1; attempt <= twoFactorLoginChallengeRateLimitBurst; attempt++ {
		if err := limiters.allowTwoFactorLoginChallenge(ctx, "challenge-token-1"); err != nil {
			t.Fatalf("challenge attempt %d should be allowed: %v", attempt, err)
		}
	}
	assertRateLimited(t, limiters.allowTwoFactorLoginChallenge(ctx, "challenge-token-1"))
	if err := limiters.allowTwoFactorLoginChallenge(ctx, "challenge-token-2"); err != nil {
		t.Fatalf("different challenge must not inherit the block: %v", err)
	}

	for attempt := 1; attempt <= twoFactorLoginIPRateLimitBurst; attempt++ {
		if err := limiters.allowTwoFactorLoginIP(ctx); err != nil {
			t.Fatalf("two-factor IP attempt %d should be allowed: %v", attempt, err)
		}
	}
	assertRateLimited(t, limiters.allowTwoFactorLoginIP(ctx))

	manageCtx := authContextForIP(t, twoFactorAccount+"/setup", "203.0.113.40")
	for attempt := 1; attempt <= twoFactorManageUserRateLimitBurst; attempt++ {
		if err := limiters.allowTwoFactorManage(manageCtx, "user:99"); err != nil {
			t.Fatalf("manage user attempt %d should be allowed: %v", attempt, err)
		}
	}
	// Same user from a different IP must still be blocked by the per-user bucket.
	assertRateLimited(t, limiters.allowTwoFactorManage(authContextForIP(t, twoFactorAccount+"/setup", "203.0.113.41"), "user:99"))
	if err := limiters.allowTwoFactorManage(authContextForIP(t, twoFactorAccount+"/setup", "203.0.113.41"), "user:100"); err != nil {
		t.Fatalf("different user on clean IP must not inherit the block: %v", err)
	}
}
