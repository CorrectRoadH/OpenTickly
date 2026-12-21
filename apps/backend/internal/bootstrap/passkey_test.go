package bootstrap

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"

	"github.com/fxamacker/cbor/v2"
	openapitypes "github.com/oapi-codegen/runtime/types"
	"github.com/samber/lo"
)

type fakeWebAuthnAuthenticator struct {
	credID     []byte
	privateKey *ecdsa.PrivateKey
	userHandle []byte
	rpID       string
	origin     string
	signCount  uint32
}

func newFakeAuthenticator(t *testing.T, rpID, origin string, userHandle []byte) *fakeWebAuthnAuthenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate p256 key: %v", err)
	}
	credID := make([]byte, 32)
	if _, err := rand.Read(credID); err != nil {
		t.Fatalf("random cred id: %v", err)
	}
	return &fakeWebAuthnAuthenticator{
		credID:     credID,
		privateKey: key,
		userHandle: userHandle,
		rpID:       rpID,
		origin:     origin,
		signCount:  1,
	}
}

func (a *fakeWebAuthnAuthenticator) createAttestation(t *testing.T, challengeB64 string) map[string]any {
	t.Helper()
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   challengeB64,
		"origin":      a.origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatal(err)
	}

	coseKey, err := cbor.Marshal(map[int]any{
		1:  2, // EC2
		3:  -7, // ES256
		-1: 1, // P-256
		-2: pad32(a.privateKey.PublicKey.X.Bytes()),
		-3: pad32(a.privateKey.PublicKey.Y.Bytes()),
	})
	if err != nil {
		t.Fatal(err)
	}

	rpHash := sha256.Sum256([]byte(a.rpID))
	// Flags: UP(0x01) | UV(0x04) | BE(0x08) | BS(0x10) | AT(0x40) = 0x5d
	authData := make([]byte, 0, 37+16+2+len(a.credID)+len(coseKey))
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x5d)
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], a.signCount)
	authData = append(authData, cnt[:]...)
	authData = append(authData, make([]byte, 16)...) // AAGUID
	var idLen [2]byte
	binary.BigEndian.PutUint16(idLen[:], uint16(len(a.credID)))
	authData = append(authData, idLen[:]...)
	authData = append(authData, a.credID...)
	authData = append(authData, coseKey...)

	attestationObj, err := cbor.Marshal(map[string]any{
		"fmt":      "none",
		"attStmt":  map[string]any{},
		"authData": authData,
	})
	if err != nil {
		t.Fatal(err)
	}

	credIDB64 := base64.RawURLEncoding.EncodeToString(a.credID)
	return map[string]any{
		"id":    credIDB64,
		"rawId": credIDB64,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"attestationObject": base64.RawURLEncoding.EncodeToString(attestationObj),
			"transports":        []string{"internal"},
		},
	}
}

func (a *fakeWebAuthnAuthenticator) createAssertion(t *testing.T, challengeB64 string, nextCount uint32) map[string]any {
	t.Helper()
	a.signCount = nextCount
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   challengeB64,
		"origin":      a.origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatal(err)
	}

	rpHash := sha256.Sum256([]byte(a.rpID))
	// Flags: UP(0x01) | UV(0x04) | BE(0x08) | BS(0x10) = 0x1d
	authData := make([]byte, 0, 37)
	authData = append(authData, rpHash[:]...)
	authData = append(authData, 0x1d)
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], a.signCount)
	authData = append(authData, cnt[:]...)

	clientHash := sha256.Sum256(clientData)
	signed := append(append([]byte(nil), authData...), clientHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, a.privateKey, digest[:])
	if err != nil {
		t.Fatal(err)
	}

	credIDB64 := base64.RawURLEncoding.EncodeToString(a.credID)
	return map[string]any{
		"id":    credIDB64,
		"rawId": credIDB64,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"authenticatorData": base64.RawURLEncoding.EncodeToString(authData),
			"signature":         base64.RawURLEncoding.EncodeToString(sig),
			"userHandle":        base64.RawURLEncoding.EncodeToString(a.userHandle),
		},
	}
}

func pad32(b []byte) []byte {
	if len(b) >= 32 {
		return b[len(b)-32:]
	}
	out := make([]byte, 32)
	copy(out[32-len(b):], b)
	return out
}

func extractChallengeFromOptions(t *testing.T, options map[string]any) string {
	t.Helper()
	pk, ok := options["publicKey"].(map[string]any)
	if !ok {
		t.Fatalf("missing publicKey in options: %#v", options)
	}
	ch, ok := pk["challenge"].(string)
	if !ok || ch == "" {
		t.Fatalf("missing challenge in publicKey options: %#v", pk)
	}
	return ch
}

func TestPasskeyLifecycleAndSecurity(t *testing.T) {
	db := pgtest.Open(t)
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://127.0.0.1:6379/15"
	}
	app, err := NewApp(Config{
		ServiceName: "passkey-test",
		Server:      ServerConfig{ListenAddress: ":0"},
		Database:    DatabaseConfig{PrimaryDSN: db.ConnString()},
		Redis:       RedisConfig{Address: redisURL},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Platform.Database.Close)

	// Ensure site_url starts blank so we verify unavailable behavior first.
	if _, err := db.Pool.Exec(t.Context(), `
		insert into instance_admin_config (id, site_url) values (1, '')
		on conflict (id) do update set site_url = ''
	`); err != nil {
		t.Fatal(err)
	}

	email := uniqueTestEmail("passkey-owner")
	register := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register",
		webapi.RegisterRequest{Email: openapitypes.Email(email), Fullname: lo.ToPtr("Passkey Owner"), Password: "secret1"}, "")
	if register.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", register.Code, register.Body.String())
	}
	cookie := twoFactorCookie(t, register, http.StatusCreated)
	var sessionBody struct {
		User struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	mustDecodeJSON(t, register.Body.Bytes(), &sessionBody)

	// 1. Unavailable when site_url is unset.
	providersResp := performJSONRequest(t, app, http.MethodGet, "/web/v1/auth/sso-providers", nil, "")
	if providersResp.Code != http.StatusOK {
		t.Fatalf("sso providers: %d %s", providersResp.Code, providersResp.Body.String())
	}
	var providers webapi.SsoProviders
	mustDecodeJSON(t, providersResp.Body.Bytes(), &providers)
	if providers.Passkeys == nil || providers.Passkeys.Enabled {
		t.Fatalf("expected passkeys disabled when site_url empty: %+v", providers)
	}
	listResp := performJSONRequest(t, app, http.MethodGet, "/web/v1/me/passkeys", nil, cookie)
	var listBody webapi.PasskeyListResponse
	mustDecodeJSON(t, listResp.Body.Bytes(), &listBody)
	if listResp.Code != http.StatusOK || listBody.Available {
		t.Fatalf("expected available=false: %d %s", listResp.Code, listResp.Body.String())
	}
	unavailBegin := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/passkey/begin", nil, "")
	if unavailBegin.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when unavailable, got %d %s", unavailBegin.Code, unavailBegin.Body.String())
	}

	// 2. Configure HTTPS site_url.
	const rpID = "track.example.com"
	const origin = "https://track.example.com"
	if _, err := db.Pool.Exec(t.Context(), `update instance_admin_config set site_url = $1 where id = 1`, origin); err != nil {
		t.Fatal(err)
	}
	providersResp = performJSONRequest(t, app, http.MethodGet, "/web/v1/auth/sso-providers", nil, "")
	mustDecodeJSON(t, providersResp.Body.Bytes(), &providers)
	if providers.Passkeys == nil || !providers.Passkeys.Enabled {
		t.Fatalf("expected passkeys enabled with https site_url: %+v", providers)
	}

	// 3. Register a passkey.
	beginReg := performJSONRequest(t, app, http.MethodPost, "/web/v1/me/passkeys/register/begin", nil, cookie)
	if beginReg.Code != http.StatusOK {
		t.Fatalf("begin register: %d %s", beginReg.Code, beginReg.Body.String())
	}
	var regOptions webapi.PasskeyBeginResponse
	mustDecodeJSON(t, beginReg.Body.Bytes(), &regOptions)
	auth := newFakeAuthenticator(t, rpID, origin, identitydomain.WebAuthnUserHandle(sessionBody.User.ID))
	attestation := auth.createAttestation(t, extractChallengeFromOptions(t, regOptions.Options))

	finishReg := performJSONRequest(t, app, http.MethodPost, "/web/v1/me/passkeys/register/finish",
		webapi.PasskeyRegisterFinishRequest{
			ChallengeToken: regOptions.ChallengeToken,
			Name:           lo.ToPtr("MacBook Touch ID"),
			Credential:     attestation,
		}, cookie)
	if finishReg.Code != http.StatusCreated {
		t.Fatalf("finish register: %d %s", finishReg.Code, finishReg.Body.String())
	}
	var created webapi.PasskeySummary
	mustDecodeJSON(t, finishReg.Body.Bytes(), &created)
	if created.Name != "MacBook Touch ID" || !created.BackupState {
		t.Fatalf("unexpected created passkey: %+v", created)
	}

	// 4. Replay registration challenge is rejected.
	replayReg := performJSONRequest(t, app, http.MethodPost, "/web/v1/me/passkeys/register/finish",
		webapi.PasskeyRegisterFinishRequest{
			ChallengeToken: regOptions.ChallengeToken,
			Credential:     attestation,
		}, cookie)
	if replayReg.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on replayed registration challenge, got %d %s", replayReg.Code, replayReg.Body.String())
	}

	// 5. Duplicate credential ID is rejected with 409.
	beginDup := performJSONRequest(t, app, http.MethodPost, "/web/v1/me/passkeys/register/begin", nil, cookie)
	var dupOptions webapi.PasskeyBeginResponse
	mustDecodeJSON(t, beginDup.Body.Bytes(), &dupOptions)
	dupFinish := performJSONRequest(t, app, http.MethodPost, "/web/v1/me/passkeys/register/finish",
		webapi.PasskeyRegisterFinishRequest{
			ChallengeToken: dupOptions.ChallengeToken,
			Credential:     auth.createAttestation(t, extractChallengeFromOptions(t, dupOptions.Options)),
		}, cookie)
	if dupFinish.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate credential, got %d %s", dupFinish.Code, dupFinish.Body.String())
	}

	// 6. Rename passkey & reject blank name.
	passkeyPath := "/web/v1/me/passkeys/" + intToString(int64(created.Id))
	badRename := performJSONRequest(t, app, http.MethodPatch, passkeyPath, webapi.PasskeyRenameRequest{Name: "   "}, cookie)
	if badRename.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on blank rename, got %d", badRename.Code)
	}
	renamed := performJSONRequest(t, app, http.MethodPatch, passkeyPath, webapi.PasskeyRenameRequest{Name: "Work Laptop"}, cookie)
	if renamed.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", renamed.Code, renamed.Body.String())
	}
	mustDecodeJSON(t, renamed.Body.Bytes(), &created)
	if created.Name != "Work Laptop" {
		t.Fatalf("expected renamed passkey 'Work Laptop', got %q", created.Name)
	}

	// 7. Cross-user isolation: another user gets 404 on rename/delete.
	otherEmail := uniqueTestEmail("passkey-other")
	otherReg := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register",
		webapi.RegisterRequest{Email: openapitypes.Email(otherEmail), Fullname: lo.ToPtr("Other"), Password: "secret1"}, "")
	otherCookie := twoFactorCookie(t, otherReg, http.StatusCreated)
	if resp := performJSONRequest(t, app, http.MethodPatch, passkeyPath, webapi.PasskeyRenameRequest{Name: "Stolen"}, otherCookie); resp.Code != http.StatusNotFound {
		t.Fatalf("cross-user rename = %d, want 404", resp.Code)
	}
	if resp := performJSONRequest(t, app, http.MethodDelete, passkeyPath, nil, otherCookie); resp.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete = %d, want 404", resp.Code)
	}

	// 8. Discoverable passwordless login succeeds and issues a valid session cookie.
	beginLogin := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/passkey/begin", nil, "")
	if beginLogin.Code != http.StatusOK {
		t.Fatalf("begin login: %d %s", beginLogin.Code, beginLogin.Body.String())
	}
	var loginOptions webapi.PasskeyBeginResponse
	mustDecodeJSON(t, beginLogin.Body.Bytes(), &loginOptions)
	assertion := auth.createAssertion(t, extractChallengeFromOptions(t, loginOptions.Options), 5)

	finishLogin := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/passkey/finish",
		webapi.PasskeyLoginFinishRequest{
			ChallengeToken: loginOptions.ChallengeToken,
			Credential:     assertion,
		}, "")
	if finishLogin.Code != http.StatusOK {
		t.Fatalf("finish login: %d %s", finishLogin.Code, finishLogin.Body.String())
	}
	loginCookie := twoFactorCookie(t, finishLogin, http.StatusOK)
	if sessionCheck := performJSONRequest(t, app, http.MethodGet, "/web/v1/session", nil, loginCookie); sessionCheck.Code != http.StatusOK {
		t.Fatalf("session after passkey login: %d %s", sessionCheck.Code, sessionCheck.Body.String())
	}

	// 9. Single-use login challenge rejects replay.
	replayLogin := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/passkey/finish",
		webapi.PasskeyLoginFinishRequest{
			ChallengeToken: loginOptions.ChallengeToken,
			Credential:     assertion,
		}, "")
	if replayLogin.Code != http.StatusUnauthorized {
		t.Fatalf("replayed login challenge = %d, want 401", replayLogin.Code)
	}

	// 10. Clone detection: signCount <= stored signCount (5) is rejected with 401 passkey_cloned.
	beginCloned := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/passkey/begin", nil, "")
	var clonedOptions webapi.PasskeyBeginResponse
	mustDecodeJSON(t, beginCloned.Body.Bytes(), &clonedOptions)
	clonedResp := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/passkey/finish",
		webapi.PasskeyLoginFinishRequest{
			ChallengeToken: clonedOptions.ChallengeToken,
			Credential:     auth.createAssertion(t, extractChallengeFromOptions(t, clonedOptions.Options), 3),
		}, "")
	if clonedResp.Code != http.StatusUnauthorized {
		t.Fatalf("cloned assertion = %d, want 401: %s", clonedResp.Code, clonedResp.Body.String())
	}
	var clonedErr webapi.PasskeyError
	mustDecodeJSON(t, clonedResp.Body.Bytes(), &clonedErr)
	if clonedErr.Code != "passkey_cloned" {
		t.Fatalf("cloned error code = %q, want passkey_cloned", clonedErr.Code)
	}
	if hasSessionCookie(clonedResp) {
		t.Fatal("cloned login must not set session cookie")
	}

	// 11. Delete passkey and verify subsequent login fails.
	delResp := performJSONRequest(t, app, http.MethodDelete, passkeyPath, nil, cookie)
	if delResp.Code != http.StatusNoContent {
		t.Fatalf("delete passkey: %d %s", delResp.Code, delResp.Body.String())
	}
	beginAfterDel := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/passkey/begin", nil, "")
	var afterDelOptions webapi.PasskeyBeginResponse
	mustDecodeJSON(t, beginAfterDel.Body.Bytes(), &afterDelOptions)
	afterDelLogin := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/passkey/finish",
		webapi.PasskeyLoginFinishRequest{
			ChallengeToken: afterDelOptions.ChallengeToken,
			Credential:     auth.createAssertion(t, extractChallengeFromOptions(t, afterDelOptions.Options), 9),
		}, "")
	if afterDelLogin.Code != http.StatusUnauthorized {
		t.Fatalf("login with deleted passkey = %d, want 401", afterDelLogin.Code)
	}
}

func hasSessionCookie(resp *httptest.ResponseRecorder) bool {
	for _, c := range resp.Result().Cookies() {
		if c.Name == "opentoggl_session" && c.Value != "" {
			return true
		}
	}
	return false
}
