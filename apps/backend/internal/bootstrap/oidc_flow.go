package bootstrap

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	instanceadminapplication "opentoggl/backend/apps/backend/internal/instance-admin/application"
	instanceadmindomain "opentoggl/backend/apps/backend/internal/instance-admin/domain"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/labstack/echo/v5"
	"golang.org/x/oauth2"
)

const (
	// oidcLoginStateTTL bounds an in-flight login between the redirect to the
	// provider and the callback.
	oidcLoginStateTTL          = 10 * time.Minute
	oidcBrowserCookie          = "__Secure-opentickly_oidc"
	oidcLoginErrorRedirect     = "/login?sso_error="
	oidcLoginRedirectAfterAuth = "/"
)

// oidcPendingLogin is the server-side state keyed by the random `state` value.
type oidcPendingLogin struct {
	Nonce        string
	PKCEVerifier string
	BrowserHash  string
	Revision     int64
}

func oidcStateKey(state string) string { return "oidc:login:" + state }

func (handlers *routeHandlers) oidcOAuthConfig(provider *oidc.Provider, config instanceadmindomain.OIDCConfig, redirectURL string) oauth2.Config {
	return oauth2.Config{
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  redirectURL,
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
}

// startOIDCFlow stores the pending login and returns the provider's
// authorization URL. The browser secret cookie binds the callback to this
// browser, like the SAML flow.
func (handlers *routeHandlers) startOIDCFlow(ctx *echo.Context, config instanceadmindomain.OIDCConfig) (string, error) {
	samlResponseHeaders(ctx)
	redirectURL := instanceadminapplication.OIDCRedirectURL(handlers.samlBaseURL(ctx))
	if !strings.HasPrefix(redirectURL, "https://") {
		return "", errors.New("site url must be https")
	}
	provider, err := handlers.oidcProviders.forConfig(ctx.Request().Context(), config)
	if err != nil {
		return "", err
	}
	state, err := randomToken()
	if err != nil {
		return "", err
	}
	nonce, err := randomToken()
	if err != nil {
		return "", err
	}
	browser, err := randomToken()
	if err != nil {
		return "", err
	}
	verifier := oauth2.GenerateVerifier()
	pending := oidcPendingLogin{Nonce: nonce, PKCEVerifier: verifier, BrowserHash: samlBrowserHash(browser), Revision: config.Revision}
	if err := handlers.platformHandles.Cache.Set(ctx.Request().Context(), oidcStateKey(state), pending, oidcLoginStateTTL); err != nil {
		return "", err
	}
	setOIDCBrowserCookie(ctx, browser, int(oidcLoginStateTTL.Seconds()))
	oauth := handlers.oidcOAuthConfig(provider, config, redirectURL)
	return oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// consumeOIDCFlow binds the callback to the browser that started the login and
// then consumes the state so a code can be exchanged only once. The browser
// check reads without consuming: a callback that lacks the starting browser's
// cookie must not burn that browser's in-flight login.
func (handlers *routeHandlers) consumeOIDCFlow(ctx *echo.Context) (oidcPendingLogin, error) {
	var pending oidcPendingLogin
	state := ctx.QueryParam("state")
	if state == "" || len(state) > 128 {
		return pending, errors.New("invalid OIDC state")
	}
	cookie, err := ctx.Request().Cookie(oidcBrowserCookie)
	if err != nil || len(cookie.Value) != 64 {
		return pending, errors.New("missing OIDC browser binding")
	}
	requestCtx := ctx.Request().Context()
	found, err := handlers.platformHandles.Cache.Get(requestCtx, oidcStateKey(state), &pending)
	if err != nil {
		return pending, err
	}
	if !found || subtle.ConstantTimeCompare([]byte(pending.BrowserHash), []byte(samlBrowserHash(cookie.Value))) != 1 {
		return pending, errors.New("OIDC browser binding mismatch")
	}
	// The read above only validates the browser. GETDEL is the authoritative,
	// atomic consume; a concurrent callback must fail even if both reads hit.
	found, err = handlers.platformHandles.Cache.Consume(requestCtx, oidcStateKey(state), &pending)
	if err != nil {
		return pending, err
	}
	if !found {
		return pending, errors.New("OIDC state already consumed")
	}
	setOIDCBrowserCookie(ctx, "", -1)
	return pending, nil
}

func setOIDCBrowserCookie(ctx *echo.Context, value string, maxAge int) {
	ctx.SetCookie(&http.Cookie{Name: oidcBrowserCookie, Value: value, Path: "/auth/oidc/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

func randomToken() (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	return hex.EncodeToString(secret), nil
}

// oidcSubjectFingerprint is only used for logging; subjects themselves are stored.
func oidcSubjectFingerprint(subject string) string {
	sum := sha256.Sum256([]byte(subject))
	return base64.RawURLEncoding.EncodeToString(sum[:8])
}
