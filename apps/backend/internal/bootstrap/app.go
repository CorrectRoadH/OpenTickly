package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"opentoggl/backend/apps/backend/internal/buildinfo"
	governanceapplication "opentoggl/backend/apps/backend/internal/governance/application"
	httpapp "opentoggl/backend/apps/backend/internal/http"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	"opentoggl/backend/apps/backend/internal/log"
	mcpserver "opentoggl/backend/apps/backend/internal/mcp"
	"opentoggl/backend/apps/backend/internal/monitoring"
	oauthapplication "opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/platform"
	"opentoggl/backend/apps/backend/internal/secretbox"
	"opentoggl/backend/apps/backend/internal/telemetry"
	telemetryapplication "opentoggl/backend/apps/backend/internal/telemetry/application"
	"opentoggl/backend/apps/backend/internal/web"

	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"
)

var defaultSystemLogger = slog.Default()

// ConfigureDefaultLogger installs the structured JSON slog logger with Sentry
// trace correlation as the process-wide slog default.
func ConfigureDefaultLogger() *slog.Logger {
	logger := monitoring.NewJSONLogger(os.Stderr)
	slog.SetDefault(logger)
	return logger
}

func ensureDefaultLogger() *slog.Logger {
	if slog.Default() == defaultSystemLogger {
		return ConfigureDefaultLogger()
	}
	return slog.Default()
}

type App struct {
	sentryClient    *sentry.Client
	Config          Config
	HTTP            *echo.Echo
	Platform        *platform.Handles
	Modules         []ModuleDescriptor
	governanceApp   *governanceapplication.Service
	oauthApp        *oauthapplication.Service
	telemetryPinger *telemetry.Pinger
}

func NewAppFromEnvironment(getEnv func(string) string) (*App, error) {
	ensureDefaultLogger()
	cfg, err := ConfigFromEnvironment(getEnv)
	if err != nil {
		return nil, err
	}
	if err := verifyStartupDependencies(cfg); err != nil {
		logStartupDependencyFailure(cfg, err)
		return nil, err
	}
	return NewApp(cfg)
}

func NewApp(cfg Config) (*App, error) {
	logger := ensureDefaultLogger()
	cfg = withDefaults(cfg)
	if err := validateRequiredStartupConfig(cfg); err != nil {
		logStartupAssemblyFailure(cfg, err)
		return nil, err
	}
	totpBox, err := identitydomain.NewTOTPSecretBox(cfg.TOTPEncryptionKey)
	if err != nil {
		logStartupAssemblyFailure(cfg, err)
		return nil, err
	}
	oidcSecretBox, err := secretbox.New("OPENTOGGL_OIDC_ENCRYPTION_KEY", cfg.OIDC.EncryptionKey)
	if err != nil {
		logStartupAssemblyFailure(cfg, err)
		return nil, err
	}
	modules := defaultModules()
	platform := newPlatformServices(cfg)
	platform.OIDC.SecretBox = oidcSecretBox
	telemetryPinger := newTelemetryPinger(cfg, platform)
	routeRegistrar, assembledHandlers, err := newHTTPRouteRegistrar(cfg, platform, telemetryPinger, totpBox)
	if err != nil {
		logStartupAssemblyFailure(cfg, err)
		return nil, err
	}
	moduleNames := make([]string, 0, len(modules))
	for _, module := range modules {
		moduleNames = append(moduleNames, module.Name)
	}
	health := web.NewHealthSnapshot(cfg.ServiceName, moduleNames)
	readiness := web.NewStartupReadinessProbe(web.StartupReadinessConfig{
		Service:     cfg.ServiceName,
		DatabaseURL: platform.Database.PrimaryDSN(),
		RedisURL:    platform.Redis.Address(),
	})

	sentryClient := monitoring.New(cfg.Sentry.DSN, cfg.Sentry.Environment, cfg.Sentry.Release)
	app := &App{
		sentryClient: sentryClient,
		Config:       cfg,
		HTTP: httpapp.NewServerWithOptions(health, routeRegistrar, httpapp.ServerOptions{
			Logger:           logger,
			Readiness:        readiness,
			BrowserTelemetry: publicBrowserTelemetry(cfg.BrowserSentry, web.FrontendSentryRelease()),
			SentryClient:     sentryClient,
		}),
		Platform:        platform,
		Modules:         modules,
		governanceApp:   assembledHandlers.governanceApp,
		oauthApp:        assembledHandlers.oauthApp,
		telemetryPinger: telemetryPinger,
	}
	logStartupSuccess(cfg, moduleNames)
	return app, nil
}

// newTelemetryPinger constructs the pinger when telemetry is enabled.
// Returns nil if OPENTOGGL_TELEMETRY=off or the subsystem fails to build —
// in either case, Start() simply skips kicking off the goroutine.
func newTelemetryPinger(cfg Config, p *platform.Handles) *telemetry.Pinger {
	pinger, err := telemetry.NewPinger(p.Database.Pool(), telemetry.Options{
		Enabled: cfg.Telemetry.Enabled,
		Version: buildinfo.Version,
	})
	if err != nil {
		if errors.Is(err, telemetryapplication.ErrDisabled) {
			slog.Info("telemetry disabled by config", "env", "OPENTOGGL_TELEMETRY=off")
			return nil
		}
		slog.Warn("telemetry init failed", "error", err)
		return nil
	}
	return pinger
}

func (app *App) Start() error {
	if app.Platform != nil {
		if err := verifyTOTPStartup(app.Config, app.Platform.Database.Pool()); err != nil {
			return err
		}
		if err := verifyOIDCStartup(app.Platform); err != nil {
			return err
		}
	}
	defer monitoring.Flush(app.sentryClient)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	monitoring.ServiceLog(monitoring.BackgroundContext(ctx, app.sentryClient), "service.started")
	defer monitoring.ServiceLog(monitoring.BackgroundContext(context.Background(), app.sentryClient), "service.stopped")

	if days := app.Config.Governance.AuditLogRetentionDays; days > 0 && app.governanceApp != nil {
		governanceapplication.StartAuditLogCleanupWorker(monitoring.BackgroundContext(ctx, app.sentryClient), app.governanceApp, days)
	}
	if app.oauthApp != nil {
		oauthapplication.StartCleanupWorker(monitoring.BackgroundContext(ctx, app.sentryClient), app.oauthApp)
	}
	if app.telemetryPinger != nil {
		telemetry.StartWorker(monitoring.BackgroundContext(ctx, app.sentryClient), app.telemetryPinger)
	}

	listener, err := net.Listen("tcp", app.Config.Server.ListenAddress)
	if err != nil {
		return err
	}
	return app.serveHTTP(ctx, stop, listener)
}

func (app *App) serveHTTP(ctx context.Context, stop context.CancelFunc, listener net.Listener) error {
	server := &http.Server{Addr: app.Config.Server.ListenAddress, Handler: app.HTTP}
	serverErr := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := server.Shutdown(shutdownCtx)
		<-serverErr
		return err
	}
}

/**
 * validateRequiredStartupConfig enforces explicit startup boundary config in the
 * bootstrap composition root so non-production defaults are never accepted as a
 * normal startup path.
 */
func validateRequiredStartupConfig(cfg Config) error {
	if strings.TrimSpace(cfg.Server.ListenAddress) == "" {
		return fmt.Errorf("missing required startup config server.listen_address")
	}
	if strings.TrimSpace(cfg.Database.PrimaryDSN) == "" {
		return fmt.Errorf("missing required startup config database.primary_dsn")
	}
	if strings.TrimSpace(cfg.Redis.Address) == "" {
		return fmt.Errorf("missing required startup config redis.address")
	}
	return nil
}

func newHTTPRouteRegistrar(cfg Config, platform *platform.Handles, pinger *telemetry.Pinger, totpBox *identitydomain.TOTPSecretBox) (httpapp.RouteRegistrar, *routeHandlers, error) {
	appLogger := log.NewZapLogger(slog.Default())
	assembledHandlers, err := newRouteHandlers(platform.Database.Pool(), platform, appLogger, pinger, totpBox)
	if err != nil {
		return nil, nil, err
	}
	assembledHandlers.browserSentry = publicBrowserTelemetry(cfg.BrowserSentry, web.FrontendSentryRelease())
	webRoutes, err := newWebRoutes(assembledHandlers)
	if err != nil {
		return nil, nil, err
	}
	publicTrackRoutes, err := newPublicTrackRoutes(assembledHandlers)
	if err != nil {
		return nil, nil, err
	}
	publicReportsRoutes, err := newPublicReportsRoutes(assembledHandlers)
	if err != nil {
		return nil, nil, err
	}
	publicWebhooksRoutes, err := newPublicWebhooksRoutes(assembledHandlers)
	if err != nil {
		return nil, nil, err
	}
	importRoutes, err := newImportRoutes(assembledHandlers)
	if err != nil {
		return nil, nil, err
	}
	adminRoutes, err := newAdminRoutes(assembledHandlers)
	if err != nil {
		return nil, nil, err
	}

	return httpapp.ComposeRouteRegistrars(
		webRoutes,
		publicTrackRoutes,
		publicReportsRoutes,
		publicWebhooksRoutes,
		importRoutes,
		adminRoutes,
		newFileRoutes(assembledHandlers),
		newSAML2Routes(assembledHandlers),
		newMCPRoutes(assembledHandlers),
		newOAuthRoutes(assembledHandlers),
		newOIDCRoutes(assembledHandlers),
	), assembledHandlers, nil
}

func newMCPRoutes(handlers *routeHandlers) httpapp.RouteRegistrar {
	return func(server *echo.Echo) {
		mcpHandler := mcpserver.NewHandler(server, func(ctx context.Context, token string) (int64, bool, error) {
			user, err := handlers.identityApp.ResolveBasicUser(ctx, identitydomain.BasicCredentials{
				Username: token,
				Password: "api_token",
			})
			switch {
			case err == nil:
				return user.ID, true, nil
			case errors.Is(err, identitydomain.ErrInvalidCredentials),
				errors.Is(err, identitydomain.ErrUserDeactivated),
				errors.Is(err, identitydomain.ErrUserDeleted):
				return 0, false, nil
			default:
				return 0, false, err
			}
		}, newMCPOAuth(handlers))
		server.Any("/mcp", echo.WrapHandler(mcpHandler))
	}
}
