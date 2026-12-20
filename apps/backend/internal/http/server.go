package httpapp

import (
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/monitoring"
	"opentoggl/backend/apps/backend/internal/platform/websession"
	"opentoggl/backend/apps/backend/internal/web"

	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

type ServerOptions struct {
	BrowserTelemetry webapi.BrowserSentryConfig
	Logger           *slog.Logger
	Readiness        web.ReadinessProbe
	SentryClient     *sentry.Client
}

type RouteRegistrar func(*echo.Echo)

func ComposeRouteRegistrars(registrars ...RouteRegistrar) RouteRegistrar {
	return func(server *echo.Echo) {
		for _, registrar := range registrars {
			if registrar == nil {
				continue
			}
			registrar(server)
		}
	}
}

func NewServer(health web.HealthSnapshot, registerRoutes RouteRegistrar) *echo.Echo {
	return NewServerWithOptions(health, registerRoutes, ServerOptions{})
}

var defaultSystemLogger = slog.Default()

func NewServerWithOptions(
	health web.HealthSnapshot,
	registerRoutes RouteRegistrar,
	options ServerOptions,
) *echo.Echo {
	server := echo.New()
	logger := options.Logger
	if logger == nil {
		if slog.Default() == defaultSystemLogger {
			logger = monitoring.NewJSONLogger(os.Stderr)
		} else {
			logger = slog.Default()
		}
	}
	server.HTTPErrorHandler = newHTTPErrorHandler(logger)
	readiness := options.Readiness
	if readiness == nil {
		readiness = web.NewStaticReadinessProbe(health.Service)
	}

	server.Use(middleware.RequestID())
	if options.SentryClient != nil {
		server.Use(monitoring.Middleware(options.SentryClient))
	}
	server.Use(newRequestLogMiddleware(logger))
	server.Use(newSecureHeadersMiddleware())
	server.Use(newCookieOriginMiddleware())
	server.Use(middleware.BodyLimit(16 << 20))

	healthHandler := func(c *echo.Context) error {
		return c.JSON(http.StatusOK, health)
	}
	readinessHandler := func(c *echo.Context) error {
		report := readiness.Check(c.Request().Context())
		if report.Status == web.StatusOK {
			return c.JSON(http.StatusOK, report)
		}
		logReadinessFailure(c, logger, report)
		if err := c.JSON(http.StatusServiceUnavailable, report); err != nil {
			return err
		}
		return report.Err()
	}
	server.GET("/healthz", healthHandler)
	server.GET("/readyz", readinessHandler)
	if registerRoutes != nil {
		registerRoutes(server)
	}
	if staticFiles, ok := web.StaticFiles(); ok {
		registerStaticWebRoutes(server, BrowserTelemetryFiles(staticFiles, options.BrowserTelemetry))
	}

	return server
}

func newRequestLogMiddleware(logger *slog.Logger) echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogMethod:    true,
		LogStatus:    true,
		LogLatency:   true,
		LogRequestID: true,
		HandleError:  true,
		LogValuesFunc: func(c *echo.Context, values middleware.RequestLoggerValues) error {
			requestPath := c.Request().URL.Path
			if isHealthProbePath(requestPath) && values.Status < http.StatusBadRequest {
				return nil
			}
			requestPath = monitoring.RedactRequestPath(requestPath)
			correlation := requestCorrelationFromRequest(c.Request(), values.RequestID)
			fields := []any{
				"method", values.Method,
				"path", requestPath,
				"status", values.Status,
				"duration", values.Latency.String(),
			}
			fields = append(fields, correlation.logFields()...)
			logger.InfoContext(c.Request().Context(), "http request", fields...)
			return nil
		},
	})
}

func logReadinessFailure(c *echo.Context, logger *slog.Logger, report web.ReadinessReport) {
	correlation := requestCorrelationFromRequest(c.Request(), requestIDFromContext(c))
	baseFields := []any{
		"service", report.Service,
		"path", c.Request().URL.Path,
		"status", report.Status,
	}
	baseFields = append(baseFields, correlation.logFields()...)

	for _, check := range report.Checks {
		if check.Status == web.StatusOK {
			continue
		}

		fields := append([]any{}, baseFields...)
		fields = append(fields,
			"check", check.Name,
			"target", check.Target,
			"message", check.Message,
		)
		logger.WarnContext(c.Request().Context(), "readiness check failed", fields...)
	}
}

type requestCorrelation struct {
	requestID   string
	traceparent string
	traceID     string
	spanID      string
}

func isHealthProbePath(path string) bool {
	return path == "/healthz" || path == "/readyz"
}

func requestCorrelationFromRequest(request *http.Request, requestID string) requestCorrelation {
	correlation := requestCorrelation{
		requestID:   strings.TrimSpace(requestID),
		traceparent: strings.TrimSpace(request.Header.Get("Traceparent")),
	}

	if span := sentry.SpanFromContext(request.Context()); span != nil {
		traceID := span.TraceID.String()
		spanID := span.SpanID.String()
		if isValidTraceID(traceID) {
			correlation.traceID = traceID
		}
		if isValidSpanID(spanID) {
			correlation.spanID = spanID
		}
		if correlation.traceID != "" || correlation.spanID != "" {
			return correlation
		}
	}

	if traceID, spanID, ok := parseSentryTrace(request.Header.Get("sentry-trace")); ok {
		correlation.traceID = traceID
		correlation.spanID = spanID
		return correlation
	}

	if correlation.traceparent != "" {
		if traceID, spanID, ok := parseTraceparent(correlation.traceparent); ok {
			correlation.traceID = traceID
			correlation.spanID = spanID
		}
	}

	return correlation
}

func (correlation requestCorrelation) logFields() []any {
	fields := []any{}
	if correlation.requestID != "" {
		fields = append(fields, "request_id", correlation.requestID)
	}
	if correlation.traceparent != "" {
		fields = append(fields, "traceparent", correlation.traceparent)
	}
	if correlation.traceID != "" {
		fields = append(fields, "trace_id", correlation.traceID)
	}
	if correlation.spanID != "" {
		fields = append(fields, "span_id", correlation.spanID)
	}
	return fields
}

func requestIDFromContext(c *echo.Context) string {
	if value := strings.TrimSpace(c.Response().Header().Get(echo.HeaderXRequestID)); value != "" {
		return value
	}

	if value, ok := c.Get("requestid").(string); ok {
		return strings.TrimSpace(value)
	}

	return ""
}

func parseSentryTrace(header string) (traceID string, spanID string, ok bool) {
	parts := strings.Split(strings.TrimSpace(header), "-")
	if len(parts) != 2 && len(parts) != 3 {
		return "", "", false
	}
	if len(parts) == 3 && parts[2] != "0" && parts[2] != "1" {
		return "", "", false
	}
	if !isValidTraceID(parts[0]) || !isValidSpanID(parts[1]) {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func parseTraceparent(header string) (traceID string, spanID string, ok bool) {
	parts := strings.Split(strings.TrimSpace(header), "-")
	if len(parts) != 4 {
		return "", "", false
	}
	if !isValidTraceID(parts[1]) || !isValidSpanID(parts[2]) {
		return "", "", false
	}

	return parts[1], parts[2], true
}

func isValidTraceID(value string) bool {
	return len(value) == 32 && isLowerHex(value) && value != strings.Repeat("0", 32)
}

func isValidSpanID(value string) bool {
	return len(value) == 16 && isLowerHex(value) && value != strings.Repeat("0", 16)
}

func isLowerHex(value string) bool {
	for _, character := range value {
		switch {
		case character >= '0' && character <= '9':
		case character >= 'a' && character <= 'f':
		default:
			return false
		}
	}
	return true
}

// newSecureHeadersMiddleware applies static response hardening that is safe for
// both HTTP and HTTPS self-hosted deployments. HSTS is intentionally omitted
// because many self-hosted instances serve plain HTTP.
func newSecureHeadersMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			headers := c.Response().Header()
			headers.Set("X-Content-Type-Options", "nosniff")
			headers.Set("X-Frame-Options", "SAMEORIGIN")
			headers.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			headers.Set("X-Permitted-Cross-Domain-Policies", "none")
			return next(c)
		}
	}
}

func newCookieOriginMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			request := c.Request()
			// SAML POST binding is cross-origin by design. The ACS independently
			// verifies its Secure browser-bound, one-time state and signed response.
			if request.Method == http.MethodPost && c.Path() == "/auth/saml2/acs/:workspace_id" {
				return next(c)
			}
			if !isMutatingMethod(request.Method) || !hasSessionCookie(request) || hasAuthorizationHeader(request) {
				return next(c)
			}

			sourceHost, ok := sourceHostFromRequest(request)
			if !ok {
				return next(c)
			}
			if !sameOriginHost(sourceHost, request.Host) {
				return echo.ErrForbidden
			}

			return next(c)
		}
	}
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func hasSessionCookie(request *http.Request) bool {
	_, err := request.Cookie(websession.CookieName)
	return err == nil
}

func hasAuthorizationHeader(request *http.Request) bool {
	return strings.TrimSpace(request.Header.Get("Authorization")) != ""
}

func sourceHostFromRequest(request *http.Request) (string, bool) {
	if origin := strings.TrimSpace(request.Header.Get("Origin")); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Host == "" {
			return "", true
		}
		return parsed.Host, true
	}
	if referer := strings.TrimSpace(request.Header.Get("Referer")); referer != "" {
		parsed, err := url.Parse(referer)
		if err != nil || parsed.Host == "" {
			return "", true
		}
		return parsed.Host, true
	}
	return "", false
}

func sameOriginHost(sourceHost string, requestHost string) bool {
	sourceHost = strings.TrimSpace(strings.ToLower(sourceHost))
	requestHost = strings.TrimSpace(strings.ToLower(requestHost))
	return sourceHost != "" && requestHost != "" && sourceHost == requestHost
}
