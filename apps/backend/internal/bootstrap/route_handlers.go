package bootstrap

import (
	"context"
	"errors"
	"net/http"
	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"strconv"
	"strings"
	"time"

	billingapplication "opentoggl/backend/apps/backend/internal/billing/application"
	billingdomain "opentoggl/backend/apps/backend/internal/billing/domain"
	billingpostgres "opentoggl/backend/apps/backend/internal/billing/infra/postgres"
	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	catalogpostgres "opentoggl/backend/apps/backend/internal/catalog/infra/postgres"
	filespostgres "opentoggl/backend/apps/backend/internal/files/infra/postgres"
	governanceapplication "opentoggl/backend/apps/backend/internal/governance/application"
	governancepostgres "opentoggl/backend/apps/backend/internal/governance/infra/postgres"
	httpapp "opentoggl/backend/apps/backend/internal/http"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	identityapplication "opentoggl/backend/apps/backend/internal/identity/application"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	identitypostgres "opentoggl/backend/apps/backend/internal/identity/infra/postgres"
	identitysaml "opentoggl/backend/apps/backend/internal/identity/saml"
	identitypublicapi "opentoggl/backend/apps/backend/internal/identity/transport/http/public-api"
	identityweb "opentoggl/backend/apps/backend/internal/identity/transport/http/web"
	importingapplication "opentoggl/backend/apps/backend/internal/importing/application"
	importingpostgres "opentoggl/backend/apps/backend/internal/importing/infra/postgres"
	instanceadminpostgres "opentoggl/backend/apps/backend/internal/instance-admin/infra/postgres"
	"opentoggl/backend/apps/backend/internal/log"
	membershipapplication "opentoggl/backend/apps/backend/internal/membership/application"
	membershippostgres "opentoggl/backend/apps/backend/internal/membership/infra/postgres"
	oauthapplication "opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/platform"
	"opentoggl/backend/apps/backend/internal/platform/websession"
	referenceapplication "opentoggl/backend/apps/backend/internal/reference/application"
	reportsapplication "opentoggl/backend/apps/backend/internal/reports/application"
	reportspostgres "opentoggl/backend/apps/backend/internal/reports/infra/postgres"
	telemetryapplication "opentoggl/backend/apps/backend/internal/telemetry/application"
	tenantapplication "opentoggl/backend/apps/backend/internal/tenant/application"
	tenantpostgres "opentoggl/backend/apps/backend/internal/tenant/infra/postgres"
	tenantweb "opentoggl/backend/apps/backend/internal/tenant/transport/http/web"
	trackingapplication "opentoggl/backend/apps/backend/internal/tracking/application"
	trackingpostgres "opentoggl/backend/apps/backend/internal/tracking/infra/postgres"
	webhooksapplication "opentoggl/backend/apps/backend/internal/webhooks/application"
	webhookspostgres "opentoggl/backend/apps/backend/internal/webhooks/infra/postgres"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
)

const currentSessionHomeContextKey = "current_session_home"

func newWebRoutes(handlers *routeHandlers) (httpapp.RouteRegistrar, error) {
	return httpapp.NewGeneratedWebRouteRegistrar(newWebOpenAPIServer(handlers), memberAccessPolicy(handlers), newAuditLogMiddleware(handlers))
}

type routeHandlers struct {
	browserSentry   webapi.BrowserSentryConfig
	pool            *pgxpool.Pool
	platformHandles *platform.Handles
	catalogApp      *catalogapplication.Service
	identity        *identityweb.Handler
	identityApp     *identityapplication.Service
	identityAPI     *identitypublicapi.Handler
	oauthApp        *oauthapplication.Service
	membershipApp   *membershipapplication.Service
	importingApp    *importingapplication.Service
	trackingApp     *trackingapplication.Service
	reportsApp      *reportsapplication.Service
	governanceApp   *governanceapplication.Service
	webhooksApp     *webhooksapplication.Service
	fileStore       *filespostgres.Store
	userHomes       userHomeRepository
	tenant          *tenantweb.Handler
	tenantApp       *tenantapplication.Service
	billingApp      *billingapplication.Service
	invoiceApp      *billingapplication.InvoiceService
	referenceApp    *referenceapplication.ReferenceService
	telemetryPinger *telemetryapplication.Pinger // nil when OPENTOGGL_TELEMETRY=off
	samlManager     *identitysaml.Manager
	samlConfig      *samlConfigStore
	oidcConfig      *instanceadminpostgres.Store
	oidcProviders   *oidcProviderCache
	siteURL         *siteURLReaderFromDB
	// authEmailLimiter caps the unauthenticated endpoints that mail a
	// caller-supplied address.
	authEmailLimiter *authEmailRateLimiter
	// authLimiter caps login, two-factor verification, and two-factor management.
	authLimiter *authRateLimiters
}

func newRouteHandlers(pool *pgxpool.Pool, platformHandles *platform.Handles, appLogger log.Logger, telemetryPinger *telemetryapplication.Pinger, totpBox *identitydomain.TOTPSecretBox) (*routeHandlers, error) {
	cache := platformHandles.Cache

	referenceService, err := referenceapplication.NewReferenceService()
	if err != nil {
		return nil, err
	}

	// Workspace deletion must be visible before resolving the billing account.
	billingService, err := billingapplication.NewService(
		newCachedAccountRepository(billingpostgres.NewAccountRepository(pool), cache),
		billingpostgres.NewWorkspaceOwnershipLookup(pool),
		[]billingdomain.CapabilityRule{
			{Key: "reports.profitability", MinimumPlan: billingdomain.PlanEnterprise},
			{Key: "reports.summary", MinimumPlan: billingdomain.PlanStarter, RequiresQuota: true},
			{Key: "time_tracking", MinimumPlan: billingdomain.PlanFree},
		},
		appLogger,
	)
	if err != nil {
		return nil, err
	}

	invoiceService, err := billingapplication.NewInvoiceService(
		billingpostgres.NewInvoiceStore(pool),
		appLogger,
	)
	if err != nil {
		return nil, err
	}

	tenantService, err := tenantapplication.NewService(tenantpostgres.NewStore(pool), billingService, appLogger)
	if err != nil {
		return nil, err
	}
	tenantHandler := tenantweb.NewHandler(tenantService, billingService)

	// Workspace settings and member role lookups for service-layer enforcement.
	tenantStore := tenantpostgres.NewStore(pool)
	membershipStore := membershippostgres.NewStore(pool)
	catalogSettingsLookup := catalogapplication.WorkspaceSettingsFromTenantStore(tenantStore.GetWorkspace)
	catalogMemberLookup := catalogapplication.MemberRoleFromMembershipStore(
		func(ctx context.Context, workspaceID int64, userID int64) (string, bool, error) {
			member, found, err := membershipStore.FindWorkspaceMemberByUserID(ctx, workspaceID, userID)
			if err != nil || !found {
				return "", false, err
			}
			return string(member.Role), true, nil
		},
	)

	catalogStore := &catalogClientDisplayStore{Store: catalogpostgres.NewStore(pool), cache: cache}
	catalogService, err := catalogapplication.NewService(
		catalogStore,
		appLogger,
		catalogapplication.WithClientDisplayLookup(catalogStore.displayClient),
		catalogapplication.WithWorkspaceSettings(catalogSettingsLookup),
		catalogapplication.WithMemberRoleLookup(catalogMemberLookup),
	)
	if err != nil {
		return nil, err
	}
	trackingSettingsLookup := trackingapplication.WorkspaceSettingsFromTenantStore(tenantStore.GetWorkspace)
	// Timer transitions and the joined catalog fields need current data.
	trackingService, err := trackingapplication.NewService(
		trackingpostgres.NewStore(pool),
		catalogService,
		appLogger,
		trackingapplication.WithWorkspaceSettings(trackingSettingsLookup),
	)
	if err != nil {
		return nil, err
	}

	emailSender := newEmailSenderFromDB(pool)
	siteURLReader := &siteURLReaderFromDB{pool: pool}
	membershipService, err := membershipapplication.NewService(
		membershipStore,
		membershipapplication.WithLogger(appLogger),
		membershipapplication.WithEmailSender(emailSender),
		membershipapplication.WithSiteURLReader(siteURLReader),
	)
	if err != nil {
		return nil, err
	}
	rateResolver := reportspostgres.NewBillableRateStore(pool)
	reportsService := reportsapplication.NewService(trackingService, membershipService, rateResolver, appLogger)
	reportsService.WithSavedReportStore(reportspostgres.NewSavedReportStore(pool))
	reportsService.WithScheduledReportStore(reportspostgres.NewScheduledReportStore(pool))
	webhookProber := newSafeHTTPProber(platformHandles.Webhook.HTTPClient())
	webhooksService := webhooksapplication.NewService(webhookspostgres.NewStore(pool), appLogger, webhookProber)

	governanceService, err := governanceapplication.NewService(governancepostgres.NewStore(pool), appLogger)
	if err != nil {
		return nil, err
	}
	if err := platformHandles.Jobs.Register(governancepostgres.NewAuditLogJobDefinition(governanceService)); err != nil {
		return nil, err
	}
	importingService, err := importingapplication.NewService(
		importingpostgres.NewStore(pool).WithArchiveClientInvalidation(catalogStore.invalidateClients), appLogger,
	)
	if err != nil {
		return nil, err
	}

	emailVerifier := newEmailVerifierFromDB(pool, emailSender)
	passwordResetEmailer := newPasswordResetEmailerFromDB(pool, emailSender)
	oauthService, oauthUsers := newOAuthService(pool, siteURLReader)
	identityService := identityapplication.NewService(identityapplication.Config{
		Users:                newCachedUserRepository(identitypostgres.NewUserRepository(pool), cache),
		Sessions:             newCachedSessionRepository(identitypostgres.NewSessionRepository(pool), cache),
		PushServices:         identitypostgres.NewPushServiceRepository(pool),
		JobRecorder:          identitypostgres.NewJobRecorder(pool),
		RunningTimerLookup:   trackingpostgres.NewRunningTimerLookup(pool),
		IDs:                  identitypostgres.NewSequence(pool),
		KnownAlphaFeatures:   []string{"calendar-redesign"},
		RegistrationGuard:    &registrationPolicyGuard{pool: pool},
		EmailVerifier:        emailVerifier,
		VerificationTokens:   identitypostgres.NewVerificationTokenRepository(pool),
		PasswordResetTokens:  identitypostgres.NewPasswordResetTokenRepository(pool),
		PasswordResetEmailer: passwordResetEmailer,
		Logger:               appLogger,
		SSO:                  identitypostgres.NewSSORepository(pool),
		TwoFactor:            identitypostgres.NewTwoFactorRepository(pool),
		TOTPBox:              totpBox,
		Passkeys:             identitypostgres.NewPasskeyRepository(pool),
		SiteURL:              siteURLReader,
		OAuthGrants:          oauthService,
		OIDC:                 identitypostgres.NewOIDCRepository(pool).WithAdminAutoLink(platformHandles.OIDC.AutoLinkIssuer, platformHandles.OIDC.AutoLinkClientID),
	})
	oauthUsers.identity = identityService
	userHomes := tenantpostgres.NewUserHomeRepository(pool)
	shellProvider := newBillingBackedSessionShell(
		tenantService, billingService, identityService, membershipService, userHomes,
	)
	identityHandler := identityweb.NewHandlerWithShell(identityService, shellProvider, siteURLReader)

	return &routeHandlers{
		pool:             pool,
		platformHandles:  platformHandles,
		fileStore:        filespostgres.NewStore(pool),
		catalogApp:       catalogService,
		identity:         identityHandler,
		identityApp:      identityService,
		identityAPI:      identitypublicapi.NewHandler(identityService),
		oauthApp:         oauthService,
		membershipApp:    membershipService,
		importingApp:     importingService,
		trackingApp:      trackingService,
		reportsApp:       reportsService,
		governanceApp:    governanceService,
		webhooksApp:      webhooksService,
		userHomes:        userHomes,
		tenant:           tenantHandler,
		tenantApp:        tenantService,
		billingApp:       billingService,
		invoiceApp:       invoiceService,
		referenceApp:     referenceService,
		telemetryPinger:  telemetryPinger,
		samlManager:      identitysaml.NewManager(),
		samlConfig:       &samlConfigStore{pool: pool},
		oidcConfig:       instanceadminpostgres.NewStore(pool).WithOIDCSecretBox(platformHandles.OIDC.SecretBox),
		oidcProviders:    newOIDCProviderCache(platformHandles.OIDC.HTTPClient()),
		siteURL:          siteURLReader,
		authEmailLimiter: newAuthEmailRateLimiter(),
		authLimiter:      newAuthRateLimiters(),
	}, nil
}

// --- Shared helpers ---

func sessionID(ctx *echo.Context) string {
	cookie, err := ctx.Cookie(websession.CookieName)
	if err == nil {
		return cookie.Value
	}

	raw := ctx.Request().Header.Get("Cookie")
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, ";")
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if strings.HasPrefix(token, websession.CookieName+"=") {
			return strings.TrimPrefix(token, websession.CookieName+"=")
		}
	}
	return ""
}

func parsePathID(ctx *echo.Context, key string) (int64, bool) {
	value, err := strconv.ParseInt(ctx.Param(key), 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func (handlers *routeHandlers) writeIdentityResponse(ctx *echo.Context, response identityweb.Response) error {
	if response.SessionID != "" && response.StatusCode < http.StatusBadRequest {
		setSessionCookie(ctx, response.SessionID)
	}
	if response.StatusCode == http.StatusNoContent {
		if response.SessionID == "" {
			clearSessionCookie(ctx)
		}
		return ctx.NoContent(http.StatusNoContent)
	}
	return ctx.JSON(response.StatusCode, response.Body)
}

func (handlers *routeHandlers) authorizeSession(ctx *echo.Context) (error, bool) {
	response := handlers.identity.GetSession(ctx.Request().Context(), sessionID(ctx))
	if response.StatusCode == http.StatusOK {
		return nil, true
	}
	return identityHTTPError(response), false
}

func writeTenantResponse(ctx *echo.Context, response tenantweb.Response) error {
	if response.StatusCode == http.StatusNoContent {
		return ctx.NoContent(http.StatusNoContent)
	}
	return ctx.JSON(response.StatusCode, response.Body)
}

func setSessionCookie(ctx *echo.Context, sessionID string) {
	ctx.SetCookie(&http.Cookie{
		Name:     websession.CookieName,
		Value:    sessionID,
		HttpOnly: true,
		Secure:   resolveCookieSecure(ctx),
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   30 * 24 * 60 * 60, // 30 days
	})
}

func identityHTTPError(response identityweb.Response) error {
	return httperror.New(response.StatusCode, response.Body)
}

func (handlers *routeHandlers) requireCurrentSessionWorkspace(ctx *echo.Context, workspaceID int64) error {
	home, err := handlers.currentSessionHome(ctx)
	if err != nil {
		return err
	}
	if home.workspaceID != workspaceID {
		return httperror.New(http.StatusForbidden, "Forbidden").
			WithCause(errors.New("requested workspace does not match the current session workspace"))
	}
	return nil
}

func (handlers *routeHandlers) currentSessionHome(ctx *echo.Context) (sessionHome, error) {
	if cached, ok := ctx.Get(currentSessionHomeContextKey).(*sessionHome); ok && cached != nil {
		return *cached, nil
	}

	user, err := handlers.identityApp.ResolveCurrentUser(ctx.Request().Context(), sessionID(ctx))
	if err != nil {
		switch {
		case errors.Is(err, identityapplication.ErrSessionNotFound),
			errors.Is(err, identitydomain.ErrUserDeactivated),
			errors.Is(err, identitydomain.ErrUserDeleted):
			return sessionHome{}, httperror.New(http.StatusForbidden, "Forbidden").WithCause(err)
		default:
			return sessionHome{}, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
	}

	organizationID, workspaceID, found, lookupErr := handlers.userHomes.FindByUserID(ctx.Request().Context(), user.ID)
	switch {
	case lookupErr != nil:
		return sessionHome{}, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(lookupErr)
	case !found:
		return sessionHome{}, httperror.New(http.StatusInternalServerError, "Internal Server Error").
			WithCause(errors.New("session home was not found for the current user"))
	default:
		home := &sessionHome{
			organizationID: organizationID,
			workspaceID:    workspaceID,
		}
		ctx.Set(currentSessionHomeContextKey, home)
		return *home, nil
	}
}

func clearSessionCookie(ctx *echo.Context) {
	ctx.SetCookie(&http.Cookie{
		Name:     websession.CookieName,
		Value:    "",
		HttpOnly: true,
		Secure:   ctx.Scheme() == "https",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func resolveCookieSecure(ctx *echo.Context) bool {
	return ctx.Scheme() == "https"
}

// siteURLReaderFromDB reads the public site_url from instance_admin_config.
// It exposes only the site URL — no sensitive fields like SMTP credentials.
type siteURLReaderFromDB struct {
	pool *pgxpool.Pool
}

func (r *siteURLReaderFromDB) ReadSiteURL(ctx context.Context) string {
	var siteURL string
	_ = r.pool.QueryRow(ctx,
		`SELECT site_url FROM instance_admin_config WHERE id = 1`,
	).Scan(&siteURL)
	return siteURL
}
