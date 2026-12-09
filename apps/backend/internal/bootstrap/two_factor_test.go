package bootstrap

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"

	"github.com/pquerna/otp/totp"
	"github.com/samber/lo"
)

const (
	twoFactorLogin   = "/web/v1/auth/login/two-factor"
	twoFactorAccount = "/web/v1/me/two-factor"
	totpEmail        = "totp-owner@example.com"
	totpPassword     = "totp-password"
)

func TestTwoFactorWebFlow(t *testing.T) {
	app, db := newTwoFactorTestApp(t)
	cookie, apiToken := registerTwoFactorUser(t, app)
	otherCookie := twoFactorCookie(t, passwordLogin(t, app), http.StatusOK)

	twoFactorError(t, performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/setup",
		webapi.TwoFactorPasswordRequest{Password: "wrong"}, cookie), http.StatusForbidden, "invalid_password")
	password := webapi.TwoFactorPasswordRequest{Password: totpPassword}
	setup := twoFactorBody[webapi.TwoFactorSetup](t,
		performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/setup", password, cookie), http.StatusOK)
	secondSetup := twoFactorBody[webapi.TwoFactorSetup](t,
		performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/setup", password, cookie), http.StatusOK)
	if setup.Secret == secondSetup.Secret || !strings.HasPrefix(secondSetup.OtpauthUri, "otpauth://totp/") {
		t.Fatal("setup failed to replace the pending authenticator key")
	}

	twoFactorError(t, performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/enable",
		webapi.TwoFactorCodeRequest{Code: "wrong"}, cookie), http.StatusBadRequest, "invalid_two_factor_code")
	// Enrollment consumes the current time step. Login accepts the next step within its skew window.
	now := time.Now()
	enrollmentCode := generateTwoFactorTestCode(t, secondSetup.Secret, now)
	recovery := twoFactorBody[webapi.TwoFactorRecoveryCodes](t,
		performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/enable", webapi.TwoFactorCodeRequest{Code: enrollmentCode}, cookie), http.StatusOK)
	if len(recovery.RecoveryCodes) != 10 {
		t.Fatal("expected ten recovery codes when enabling")
	}
	twoFactorError(t, performJSONRequest(t, app, http.MethodGet, twoFactorAccount, nil, otherCookie), http.StatusUnauthorized, "unauthorized")
	checkTwoFactorStatus(t, app, cookie, true, 10)

	assertPublicBasicTwoFactor(t, app, apiToken)
	totpCode := generateTwoFactorTestCode(t, secondSetup.Secret, now.Add(30*time.Second))
	totpCookie := twoFactorCookie(t, completeSecondFactor(t, app, startSecondFactor(t, app), webapi.TwoFactorMethodTOTP, totpCode), http.StatusOK)
	twoFactorError(t, completeSecondFactor(t, app, startSecondFactor(t, app), webapi.TwoFactorMethodTOTP, totpCode), http.StatusUnauthorized, "invalid_two_factor_code")

	challenge := startSecondFactor(t, app)
	code := " " + strings.ToUpper(strings.ReplaceAll(recovery.RecoveryCodes[0], "-", " ")) + " "
	recoveryCookie := twoFactorCookie(t, completeSecondFactor(t, app, challenge, webapi.TwoFactorMethodRecoveryCode, code), http.StatusOK)
	twoFactorError(t, completeSecondFactor(t, app, challenge, webapi.TwoFactorMethodRecoveryCode, code), http.StatusUnauthorized, "two_factor_challenge_expired")
	twoFactorError(t, completeSecondFactor(t, app, startSecondFactor(t, app), webapi.TwoFactorMethodRecoveryCode, code), http.StatusUnauthorized, "invalid_two_factor_code")
	checkTwoFactorStatus(t, app, cookie, true, 9)
	checkChallengeFailureAndExpiry(t, app, db)

	replacement := twoFactorBody[webapi.TwoFactorRecoveryCodes](t,
		performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/recovery-codes", password, recoveryCookie), http.StatusOK)
	if len(replacement.RecoveryCodes) != 10 {
		t.Fatal("expected ten new recovery codes")
	}
	twoFactorError(t, completeSecondFactor(t, app, startSecondFactor(t, app), webapi.TwoFactorMethodRecoveryCode, recovery.RecoveryCodes[1]),
		http.StatusUnauthorized, "invalid_two_factor_code")
	checkTwoFactorStatus(t, app, recoveryCookie, true, 10)
	existing := startSecondFactor(t, app)
	disabled := performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/disable", password, cookie)
	if disabled.Code != http.StatusNoContent || len(disabled.Result().Cookies()) != 0 {
		t.Fatalf("disable returned %d or changed the session cookie", disabled.Code)
	}
	twoFactorError(t, completeSecondFactor(t, app, existing, webapi.TwoFactorMethodRecoveryCode, replacement.RecoveryCodes[0]),
		http.StatusUnauthorized, "two_factor_challenge_expired")
	checkTwoFactorStatus(t, app, totpCookie, false, 0)
	checkTwoFactorStatus(t, app, recoveryCookie, false, 0)
	twoFactorCookie(t, passwordLogin(t, app), http.StatusOK)
}

func TestTwoFactorLoginTransactionRollback(t *testing.T) {
	app, db := newTwoFactorTestApp(t)
	cookie, _ := registerTwoFactorUser(t, app)
	setup := twoFactorBody[webapi.TwoFactorSetup](t, performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/setup",
		webapi.TwoFactorPasswordRequest{Password: totpPassword}, cookie), http.StatusOK)
	code := generateTwoFactorTestCode(t, setup.Secret, time.Now())
	recovery := twoFactorBody[webapi.TwoFactorRecoveryCodes](t, performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/enable",
		webapi.TwoFactorCodeRequest{Code: code}, cookie), http.StatusOK)
	challenge := startSecondFactor(t, app)
	ctx := context.Background()
	if _, err := db.Pool.Exec(ctx, `alter table identity_sessions add constraint test_reject_session check (false) not valid`); err != nil {
		t.Fatal(err)
	}
	twoFactorError(t, completeSecondFactor(t, app, challenge, webapi.TwoFactorMethodRecoveryCode, recovery.RecoveryCodes[0]),
		http.StatusInternalServerError, "internal_error")
	checkTwoFactorStatus(t, app, cookie, true, 10)
	if _, err := db.Pool.Exec(ctx, `alter table identity_sessions drop constraint test_reject_session`); err != nil {
		t.Fatal(err)
	}
	twoFactorCookie(t, completeSecondFactor(t, app, challenge, webapi.TwoFactorMethodRecoveryCode, recovery.RecoveryCodes[0]), http.StatusOK)
	checkTwoFactorStatus(t, app, cookie, true, 9)
}

func TestTwoFactorStartupKey(t *testing.T) {
	cfg := mustStartupConfigFromRepositoryEnv(t)
	cfg.TOTPEncryptionKey = "malformed"
	if _, err := NewApp(cfg); err == nil || !strings.Contains(err.Error(), "OPENTOGGL_TOTP_ENCRYPTION_KEY") {
		t.Fatalf("malformed TOTP key returned %v", err)
	}
}

func TestTwoFactorStartupWithoutKey(t *testing.T) {
	app, db := newTwoFactorTestApp(t)
	cookie, _ := registerTwoFactorUser(t, app)
	cfg := app.Config
	cfg.TOTPEncryptionKey = ""
	if err := verifyTOTPStartup(cfg, db.Pool); err != nil {
		t.Fatalf("start without enrolled users: %v", err)
	}
	withoutKey, err := NewApp(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(withoutKey.Platform.Database.Close)
	t.Cleanup(func() { _ = withoutKey.Platform.Cache.Close() })
	status := twoFactorBody[webapi.TwoFactorStatus](t,
		performJSONRequest(t, withoutKey, http.MethodGet, twoFactorAccount, nil, cookie), http.StatusOK)
	if status.Available || status.Enabled {
		t.Fatal("status must report TOTP unavailable without a key")
	}
	password := webapi.TwoFactorPasswordRequest{Password: totpPassword}
	twoFactorError(t, performJSONRequest(t, withoutKey, http.MethodPost, twoFactorAccount+"/setup", password, cookie),
		http.StatusServiceUnavailable, "two_factor_unavailable")
	twoFactorError(t, performJSONRequest(t, withoutKey, http.MethodPost, twoFactorAccount+"/enable",
		webapi.TwoFactorCodeRequest{Code: "123456"}, cookie),
		http.StatusServiceUnavailable, "two_factor_unavailable")
	setup := twoFactorBody[webapi.TwoFactorSetup](t,
		performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/setup", password, cookie), http.StatusOK)
	code := generateTwoFactorTestCode(t, setup.Secret, time.Now())
	twoFactorBody[webapi.TwoFactorRecoveryCodes](t, performJSONRequest(t, app, http.MethodPost, twoFactorAccount+"/enable",
		webapi.TwoFactorCodeRequest{Code: code}, cookie), http.StatusOK)
	if err := verifyTOTPStartup(withoutKey.Config, db.Pool); err == nil || !strings.Contains(err.Error(), "OPENTOGGL_TOTP_ENCRYPTION_KEY") {
		t.Fatalf("startup with enrolled users and no key returned %v", err)
	}
}

func newTwoFactorTestApp(t *testing.T) (*App, *pgtest.Database) {
	t.Helper()
	cfg := mustStartupConfigFromRepositoryEnv(t)
	if cfg.TOTPEncryptionKey == "" {
		cfg.TOTPEncryptionKey = base64.StdEncoding.EncodeToString(make([]byte, 32))
	}
	db := pgtest.OpenEphemeral(t)
	cfg.Database.PrimaryDSN = db.ConnString()
	app, err := NewApp(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Platform.Database.Close)
	t.Cleanup(func() { _ = app.Platform.Cache.Close() })
	return app, db
}

func registerTwoFactorUser(t *testing.T, app *App) (string, string) {
	t.Helper()
	response := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register",
		webapi.RegisterRequest{Email: totpEmail, Fullname: lo.ToPtr("TOTP Owner"), Password: totpPassword}, "")
	user := twoFactorBody[webapi.SessionBootstrap](t, response, http.StatusCreated)
	return twoFactorCookie(t, response, http.StatusCreated), user.User.ApiToken
}

func passwordLogin(t *testing.T, app *App) *httptest.ResponseRecorder {
	t.Helper()
	return performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/login",
		webapi.LoginRequest{Email: totpEmail, Password: totpPassword}, "")
}

func startSecondFactor(t *testing.T, app *App) webapi.TwoFactorChallenge {
	t.Helper()
	response := passwordLogin(t, app)
	challenge := twoFactorBody[webapi.TwoFactorChallenge](t, response, http.StatusAccepted)
	if len(response.Result().Cookies()) != 0 || len(challenge.ChallengeToken) != 43 || len(challenge.Methods) != 2 || !challenge.ExpiresAt.After(time.Now()) {
		t.Fatal("invalid challenge or unexpected session cookie")
	}
	return challenge
}

func completeSecondFactor(t *testing.T, app *App, challenge webapi.TwoFactorChallenge, method webapi.TwoFactorMethod, code string) *httptest.ResponseRecorder {
	t.Helper()
	return performJSONRequest(t, app, http.MethodPost, twoFactorLogin,
		webapi.TwoFactorLoginRequest{ChallengeToken: challenge.ChallengeToken, Method: method, Code: code}, "")
}

func generateTwoFactorTestCode(t *testing.T, secret string, when time.Time) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, when)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func twoFactorBody[T any](t *testing.T, response *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if response.Code != status {
		t.Fatalf("got HTTP %d, want %d", response.Code, status)
	}
	var body T
	mustDecodeJSON(t, response.Body.Bytes(), &body)
	return body
}

func twoFactorCookie(t *testing.T, response *httptest.ResponseRecorder, status int) string {
	t.Helper()
	if response.Code != status {
		t.Fatalf("got HTTP %d, want %d", response.Code, status)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Value == "" {
		t.Fatal("response is missing the session cookie")
	}
	return cookies[0].String()
}

func twoFactorError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	result := twoFactorBody[webapi.TwoFactorError](t, response, status)
	if result.Code != code || result.Message == "" || len(response.Result().Cookies()) != 0 {
		t.Fatalf("expected error %s and no session cookie, got %s", code, result.Code)
	}
}

func checkTwoFactorStatus(t *testing.T, app *App, cookie string, enabled bool, remaining int) {
	t.Helper()
	status := twoFactorBody[webapi.TwoFactorStatus](t,
		performJSONRequest(t, app, http.MethodGet, twoFactorAccount, nil, cookie), http.StatusOK)
	if !status.Available || status.Enabled != enabled || (status.EnabledAt != nil) != enabled || status.RecoveryCodesRemaining != remaining {
		t.Fatalf("unexpected two-factor status: %+v", status)
	}
}

func checkChallengeFailureAndExpiry(t *testing.T, app *App, db *pgtest.Database) {
	t.Helper()
	challenge := startSecondFactor(t, app)
	for range 5 {
		twoFactorError(t, completeSecondFactor(t, app, challenge, webapi.TwoFactorMethodRecoveryCode, "invalid"), http.StatusUnauthorized, "invalid_two_factor_code")
	}
	twoFactorError(t, completeSecondFactor(t, app, challenge, webapi.TwoFactorMethodRecoveryCode, "invalid"), http.StatusUnauthorized, "two_factor_challenge_expired")
	challenge = startSecondFactor(t, app)
	if _, err := db.Pool.Exec(context.Background(), `update identity_two_factor_challenges set expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	twoFactorError(t, completeSecondFactor(t, app, challenge, webapi.TwoFactorMethodRecoveryCode, "invalid"), http.StatusUnauthorized, "two_factor_challenge_expired")
}

func assertPublicBasicTwoFactor(t *testing.T, app *App, apiToken string) {
	t.Helper()
	const path = "/api/v9/me"
	response := performAuthorizedJSONRequest(t, app, http.MethodGet, path, nil, basicAuthorization(totpEmail, totpPassword))
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "API token") {
		t.Fatalf("password Basic auth returned HTTP %d or did not direct the client to use an API token", response.Code)
	}
	response = performAuthorizedJSONRequest(t, app, http.MethodGet, path, nil, basicAuthorization(apiToken, "api_token"))
	if response.Code != http.StatusOK {
		t.Fatalf("API token auth returned %d", response.Code)
	}
}
