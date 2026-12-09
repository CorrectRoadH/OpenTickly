package bootstrap

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/http/httperror"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"golang.org/x/time/rate"
)

const (
	loginIPRateLimitBurst                    = 120
	loginIPRateLimitInterval                 = 500 * time.Millisecond
	loginAccountRateLimitBurst               = 20
	loginAccountRateLimitInterval            = 3 * time.Second
	twoFactorLoginIPRateLimitBurst           = 30
	twoFactorLoginIPRateLimitInterval        = 3 * time.Second
	twoFactorLoginChallengeRateLimitBurst    = 10
	twoFactorLoginChallengeRateLimitInterval = 6 * time.Second
	twoFactorManageIPRateLimitBurst          = 20
	twoFactorManageIPRateLimitInterval       = 3 * time.Second
	twoFactorManageUserRateLimitBurst        = 15
	twoFactorManageUserRateLimitInterval     = 4 * time.Second
)

type keyedRateLimiter struct {
	store *middleware.RateLimiterMemoryStore
}

func newKeyedRateLimiter(interval time.Duration, burst int, expiresIn time.Duration) *keyedRateLimiter {
	return &keyedRateLimiter{
		store: middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
			Rate:      float64(rate.Every(interval)),
			Burst:     burst,
			ExpiresIn: expiresIn,
		}),
	}
}

func (limiter *keyedRateLimiter) allow(key string) (bool, error) {
	return limiter.store.Allow(key)
}

type authRateLimiters struct {
	loginIP                 *keyedRateLimiter
	loginAccount            *keyedRateLimiter
	twoFactorLoginIP        *keyedRateLimiter
	twoFactorLoginChallenge *keyedRateLimiter
	twoFactorManageIP       *keyedRateLimiter
	twoFactorManageUser     *keyedRateLimiter
}

func newAuthRateLimiters() *authRateLimiters {
	return &authRateLimiters{
		loginIP:                 newKeyedRateLimiter(loginIPRateLimitInterval, loginIPRateLimitBurst, time.Hour),
		loginAccount:            newKeyedRateLimiter(loginAccountRateLimitInterval, loginAccountRateLimitBurst, time.Hour),
		twoFactorLoginIP:        newKeyedRateLimiter(twoFactorLoginIPRateLimitInterval, twoFactorLoginIPRateLimitBurst, time.Hour),
		twoFactorLoginChallenge: newKeyedRateLimiter(twoFactorLoginChallengeRateLimitInterval, twoFactorLoginChallengeRateLimitBurst, 15*time.Minute),
		twoFactorManageIP:       newKeyedRateLimiter(twoFactorManageIPRateLimitInterval, twoFactorManageIPRateLimitBurst, time.Hour),
		twoFactorManageUser:     newKeyedRateLimiter(twoFactorManageUserRateLimitInterval, twoFactorManageUserRateLimitBurst, time.Hour),
	}
}

func (limiters *authRateLimiters) allowLoginIP(ctx *echo.Context) error {
	return checkAuthLimit(ctx, limiters.loginIP, ctx.RealIP(), "Too many login attempts. Wait a minute and try again.")
}

func (limiters *authRateLimiters) allowLoginAccount(ctx *echo.Context, identifier string) error {
	normalized := strings.ToLower(strings.TrimSpace(identifier))
	if normalized == "" {
		return nil
	}
	return checkAuthLimit(ctx, limiters.loginAccount, normalized, "Too many login attempts. Wait a minute and try again.")
}

func (limiters *authRateLimiters) allowTwoFactorLoginIP(ctx *echo.Context) error {
	return checkAuthLimit(ctx, limiters.twoFactorLoginIP, ctx.RealIP(), "Too many verification attempts. Wait a minute and try again.")
}

func (limiters *authRateLimiters) allowTwoFactorLoginChallenge(ctx *echo.Context, token string) error {
	if token == "" {
		return nil
	}
	return checkAuthLimit(ctx, limiters.twoFactorLoginChallenge, rateLimitKeyHash(token), "Too many verification attempts. Wait a minute and try again.")
}

func (limiters *authRateLimiters) allowTwoFactorManage(ctx *echo.Context, actorKey string) error {
	if err := checkAuthLimit(ctx, limiters.twoFactorManageIP, ctx.RealIP(), "Too many two-factor management attempts. Wait a minute and try again."); err != nil {
		return err
	}
	if actorKey == "" {
		return nil
	}
	return checkAuthLimit(ctx, limiters.twoFactorManageUser, actorKey, "Too many two-factor management attempts. Wait a minute and try again.")
}

func checkAuthLimit(ctx *echo.Context, limiter *keyedRateLimiter, key, message string) error {
	allowed, err := limiter.allow(key)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	if !allowed {
		ctx.Response().Header().Set("Cache-Control", "no-store")
		return httperror.New(http.StatusTooManyRequests, webapi.TwoFactorError{
			Code:    "rate_limited",
			Message: message,
		})
	}
	return nil
}

func rateLimitKeyHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
