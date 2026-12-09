package bootstrap

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	identityapplication "opentoggl/backend/apps/backend/internal/identity/application"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	identitypostgres "opentoggl/backend/apps/backend/internal/identity/infra/postgres"

	"github.com/samber/lo"
)

func TestTwoFactorChallengeCap(t *testing.T) {
	app, db := newTwoFactorTestApp(t)
	cookie, _ := registerTwoFactorUser(t, app)
	recovery := enableTwoFactorForTestUser(t, app, cookie, totpPassword)

	ctx := context.Background()
	challenges := make([]webapi.TwoFactorChallenge, 0, 7)
	for i := range 7 {
		challenge := startSecondFactor(t, app)
		// Space created_at deterministically so eviction order is unambiguous.
		sum := sha256.Sum256([]byte(challenge.ChallengeToken))
		tokenHash := hex.EncodeToString(sum[:])
		createdAt := time.Now().Add(time.Duration(i-10) * time.Second)
		if _, err := db.Pool.Exec(ctx,
			`update identity_two_factor_challenges set created_at = $2 where token_hash = $1`,
			tokenHash, createdAt); err != nil {
			t.Fatal(err)
		}
		challenges = append(challenges, challenge)
	}

	var count int
	if err := db.Pool.QueryRow(ctx, `select count(*) from identity_two_factor_challenges`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 5 {
		t.Fatalf("expected at most 5 active challenges per user, got %d", count)
	}

	// The oldest two challenges must have been evicted.
	for _, evicted := range challenges[:2] {
		twoFactorError(t, completeSecondFactor(t, app, evicted, webapi.TwoFactorMethodRecoveryCode, recovery.RecoveryCodes[0]),
			http.StatusUnauthorized, "two_factor_challenge_expired")
	}
	// The newest challenge remains valid and completes login.
	twoFactorCookie(t, completeSecondFactor(t, app, challenges[len(challenges)-1],
		webapi.TwoFactorMethodRecoveryCode, recovery.RecoveryCodes[0]), http.StatusOK)
}

func TestTwoFactorPasswordResetRevokesChallenges(t *testing.T) {
	app, db := newTwoFactorTestApp(t)
	cookie, _ := registerTwoFactorUser(t, app)
	recovery := enableTwoFactorForTestUser(t, app, cookie, totpPassword)

	preResetChallenge := startSecondFactor(t, app)

	ctx := context.Background()
	var userID int64
	if err := db.Pool.QueryRow(ctx, `select id from identity_users where email = $1`, totpEmail).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	const rawResetToken = "reset-token-for-two-factor-revocation-test"
	tokenSum := sha256.Sum256([]byte(rawResetToken))
	if _, err := db.Pool.Exec(ctx, `
		insert into identity_password_reset_tokens (user_id, token_hash, expires_at)
		values ($1, $2, now() + interval '1 hour')
	`, userID, hex.EncodeToString(tokenSum[:])); err != nil {
		t.Fatal(err)
	}

	const newPassword = "new-totp-password"
	resetResp := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/reset-password",
		webapi.ResetPasswordRequest{Token: rawResetToken, Password: newPassword}, "")
	if resetResp.Code != http.StatusOK {
		t.Fatalf("reset password returned HTTP %d: %s", resetResp.Code, resetResp.Body.String())
	}

	var remaining int
	if err := db.Pool.QueryRow(ctx, `select count(*) from identity_two_factor_challenges where user_id = $1`, userID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("expected 0 pending challenges after password reset, got %d", remaining)
	}

	// Pre-reset challenge must fail with two_factor_challenge_expired even with a valid recovery code.
	twoFactorError(t, completeSecondFactor(t, app, preResetChallenge, webapi.TwoFactorMethodRecoveryCode, recovery.RecoveryCodes[0]),
		http.StatusUnauthorized, "two_factor_challenge_expired")

	// Signing in with the new password still requires the second factor.
	loginResp := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/login",
		webapi.LoginRequest{Email: totpEmail, Password: newPassword}, "")
	postResetChallenge := twoFactorBody[webapi.TwoFactorChallenge](t, loginResp, http.StatusAccepted)
	twoFactorCookie(t, completeSecondFactor(t, app, postResetChallenge, webapi.TwoFactorMethodRecoveryCode, recovery.RecoveryCodes[0]), http.StatusOK)
}

func TestTwoFactorRateLimitsHTTP(t *testing.T) {
	app, _ := newTwoFactorTestApp(t)
	cookie, _ := registerTwoFactorUser(t, app)
	enableTwoFactorForTestUser(t, app, cookie, totpPassword)

	// 1. POST /web/v1/auth/login per-account throttling.
	for range loginAccountRateLimitBurst {
		resp := performJSONRequestFromIP(t, app, http.MethodPost, "/web/v1/auth/login",
			webapi.LoginRequest{Email: totpEmail, Password: "wrong-password"}, "", "198.51.100.10")
		if resp.Code == http.StatusTooManyRequests {
			t.Fatal("login rate limit triggered before burst was exhausted")
		}
	}
	twoFactorError(t, performJSONRequestFromIP(t, app, http.MethodPost, "/web/v1/auth/login",
		webapi.LoginRequest{Email: totpEmail, Password: totpPassword}, "", "198.51.100.11"),
		http.StatusTooManyRequests, "rate_limited")

	// 2. POST /web/v1/auth/login/two-factor per-challenge throttling.
	for range twoFactorLoginChallengeRateLimitBurst {
		resp := performJSONRequestFromIP(t, app, http.MethodPost, twoFactorLogin,
			webapi.TwoFactorLoginRequest{ChallengeToken: "probed-token", Method: webapi.TwoFactorMethodTOTP, Code: "000000"},
			"", "198.51.100.20")
		if resp.Code == http.StatusTooManyRequests {
			t.Fatal("two-factor login rate limit triggered before burst was exhausted")
		}
	}
	twoFactorError(t, performJSONRequestFromIP(t, app, http.MethodPost, twoFactorLogin,
		webapi.TwoFactorLoginRequest{ChallengeToken: "probed-token", Method: webapi.TwoFactorMethodTOTP, Code: "000000"},
		"", "198.51.100.21"),
		http.StatusTooManyRequests, "rate_limited")

	// 3. POST /web/v1/me/two-factor/* per-user throttling across distinct client IPs.
	// Note enableTwoFactorForTestUser already used 2 management calls (setup + enable).
	used := 2
	for i := used; i < twoFactorManageUserRateLimitBurst; i++ {
		ip := fmt.Sprintf("198.51.100.%d", 30+i)
		resp := performJSONRequestFromIP(t, app, http.MethodPost, twoFactorAccount+"/recovery-codes",
			webapi.TwoFactorPasswordRequest{Password: "wrong"}, cookie, ip)
		if resp.Code == http.StatusTooManyRequests {
			t.Fatalf("manage rate limit triggered early on attempt %d", i+1)
		}
	}
	twoFactorError(t, performJSONRequestFromIP(t, app, http.MethodPost, twoFactorAccount+"/recovery-codes",
		webapi.TwoFactorPasswordRequest{Password: "wrong"}, cookie, "198.51.100.99"),
		http.StatusTooManyRequests, "rate_limited")
}

func TestTwoFactorUpdateProfileAndBasicAuthGuard(t *testing.T) {
	app, db := newTwoFactorTestApp(t)
	const email = "literal-token-pass@example.com"
	const literalTokenPassword = "api_token"

	reg := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register",
		webapi.RegisterRequest{Email: email, Fullname: lo.ToPtr("Literal Pass"), Password: literalTokenPassword}, "")
	bootstrapBody := twoFactorBody[webapi.SessionBootstrap](t, reg, http.StatusCreated)
	cookie := twoFactorCookie(t, reg, http.StatusCreated)
	enableTwoFactorForTestUser(t, app, cookie, literalTokenPassword)

	// Basic auth with email:"api_token" must not bypass 2FA even when the password is literally "api_token".
	resp := performAuthorizedJSONRequest(t, app, http.MethodGet, "/api/v9/me", nil, basicAuthorization(email, literalTokenPassword))
	if resp.Code == http.StatusOK {
		t.Fatal("Basic auth with password literal api_token must not succeed for 2FA user")
	}
	// Real API token Basic auth continues to succeed.
	resp = performAuthorizedJSONRequest(t, app, http.MethodGet, "/api/v9/me", nil, basicAuthorization(bootstrapBody.User.ApiToken, "api_token"))
	if resp.Code != http.StatusOK {
		t.Fatalf("API token auth returned %d", resp.Code)
	}

	// Verify UpdateProfile and UpdateAvatar preserve TwoFactorEnabled on the returned snapshot.
	identityService := identityapplication.NewService(identityapplication.Config{
		Users:     identitypostgres.NewUserRepository(db.Pool),
		Sessions:  identitypostgres.NewSessionRepository(db.Pool),
		TwoFactor: identitypostgres.NewTwoFactorRepository(db.Pool),
		TOTPBox:   mustTestTOTPBox(t, app.Config.TOTPEncryptionKey),
	})
	ctx := context.Background()
	updated, err := identityService.UpdateProfile(ctx, int64(bootstrapBody.User.Id), identitydomain.ProfileUpdate{FullName: "Updated Name"})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.TwoFactorEnabled {
		t.Fatal("UpdateProfile returned stale TwoFactorEnabled=false for 2FA-enabled user")
	}
	avatarUpdated, err := identityService.UpdateAvatar(ctx, int64(bootstrapBody.User.Id), "avatars/test.png")
	if err != nil {
		t.Fatal(err)
	}
	if !avatarUpdated.TwoFactorEnabled {
		t.Fatal("UpdateAvatar returned stale TwoFactorEnabled=false for 2FA-enabled user")
	}

	// Verify nil twoFactor repository guard in manageTwoFactor returns ErrTwoFactorUnavailable.
	unconfigured := identityapplication.NewService(identityapplication.Config{
		TOTPBox: mustTestTOTPBox(t, app.Config.TOTPEncryptionKey),
	})
	if err := unconfigured.DisableTwoFactor(ctx, int64(bootstrapBody.User.Id), "session", literalTokenPassword); err != identityapplication.ErrTwoFactorUnavailable {
		t.Fatalf("expected ErrTwoFactorUnavailable when twoFactor repo is nil, got %v", err)
	}
}

func enableTwoFactorForTestUser(t *testing.T, app *App, cookie, password string) webapi.TwoFactorRecoveryCodes {
	t.Helper()
	setup := twoFactorBody[webapi.TwoFactorSetup](t,
		performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/setup",
			webapi.TwoFactorPasswordRequest{Password: password}, cookie), http.StatusOK)
	code := generateTwoFactorTestCode(t, setup.Secret, time.Now())
	return twoFactorBody[webapi.TwoFactorRecoveryCodes](t,
		performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/enable",
			webapi.TwoFactorCodeRequest{Code: code}, cookie), http.StatusOK)
}

func performJSONRequestFromIP(t *testing.T, app *App, method, path string, payload any, cookie, ip string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, &body)
	request.RemoteAddr = ip + ":54321"
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		request.Header.Set("Cookie", cookie)
	}
	recorder := httptest.NewRecorder()
	app.HTTP.ServeHTTP(recorder, request)
	return recorder
}

func mustTestTOTPBox(t *testing.T, key string) *identitydomain.TOTPSecretBox {
	t.Helper()
	box, err := identitydomain.NewTOTPSecretBox(key)
	if err != nil {
		t.Fatal(err)
	}
	return box
}
