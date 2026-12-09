package httpapp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"opentoggl/backend/apps/backend/internal/http/httperror"
	"opentoggl/backend/apps/backend/internal/monitoring"
	"opentoggl/backend/apps/backend/internal/web"

	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"
)

func TestServerDoesNotServeFrontendFallbackWithoutCompiledWebsiteAssets(t *testing.T) {
	server := NewServer(web.NewHealthSnapshot("opentoggl", []string{"identity"}), nil)

	for _, path := range []string{"/", "/projects", "/settings/profile"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Accept", "text/html")
		recorder := httptest.NewRecorder()

		server.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("expected %s to return 404 without compiled website assets, got %d", path, recorder.Code)
		}
	}
}

func TestServerDoesNotServeEmbeddedStaticFilesWithoutCompiledWebsiteAssets(t *testing.T) {
	server := NewServer(web.NewHealthSnapshot("opentoggl", []string{"identity"}), nil)

	request := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	request.Header.Set("Accept", "text/html")
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected /index.html to return 404 without compiled website assets, got %d", recorder.Code)
	}
}

func TestServerDoesNotFallbackReservedRoutes(t *testing.T) {
	server := NewServer(web.NewHealthSnapshot("opentoggl", []string{"identity"}), nil)

	cases := []struct {
		path       string
		statusCode int
	}{
		{path: "/web/v1/session", statusCode: http.StatusNotFound},
		{path: "/web/v1/unknown", statusCode: http.StatusNotFound},
		{path: "/healthz", statusCode: http.StatusOK},
		{path: "/readyz", statusCode: http.StatusOK},
	}

	for _, testCase := range cases {
		request := httptest.NewRequest(http.MethodGet, testCase.path, nil)
		request.Header.Set("Accept", "text/html")
		recorder := httptest.NewRecorder()

		server.ServeHTTP(recorder, request)

		if recorder.Code != testCase.statusCode {
			t.Fatalf("expected %s to return %d, got %d", testCase.path, testCase.statusCode, recorder.Code)
		}
	}
}

func TestServerReturnsJSONForHealthRoutes(t *testing.T) {
	server := NewServer(web.NewHealthSnapshot("opentoggl", []string{"identity"}), nil)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected /healthz to return 200, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("expected /healthz response to be valid json: %v", err)
	}

	if _, ok := response["service"]; !ok {
		t.Fatalf("expected /healthz response to include service")
	}

	if _, ok := response["modules"]; !ok {
		t.Fatalf("expected /healthz response to include modules")
	}
}

func TestServerReturnsReadinessPayloadForReadyz(t *testing.T) {
	server := NewServer(web.NewHealthSnapshot("opentoggl", []string{"identity"}), nil)
	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected /readyz to return 200, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("expected /readyz response to be valid json: %v", err)
	}

	if _, ok := response["service"]; !ok {
		t.Fatalf("expected /readyz response to include service")
	}

	if _, ok := response["checks"]; !ok {
		t.Fatalf("expected /readyz response to include checks")
	}

	if _, ok := response["modules"]; ok {
		t.Fatalf("expected /readyz response to not reuse health snapshot modules payload: %#v", response)
	}
}

func TestServerAssignsRequestIDAndLogsRequestFields(t *testing.T) {
	var logs strings.Builder
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() {
		slog.SetDefault(previousLogger)
	})

	server := NewServer(web.NewHealthSnapshot("opentoggl", []string{"identity"}), func(server *echo.Echo) {
		server.GET("/ping", func(c *echo.Context) error {
			return c.NoContent(http.StatusOK)
		})
	})
	request := httptest.NewRequest(http.MethodGet, "/ping", nil)
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	requestID := recorder.Header().Get(echo.HeaderXRequestID)
	if requestID == "" {
		t.Fatal("expected request log middleware to assign an X-Request-Id header")
	}

	var record map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &record); err != nil {
		t.Fatalf("expected request log to emit json, got %q: %v", logs.String(), err)
	}

	if record["msg"] != "http request" {
		t.Fatalf("expected request log message, got %#v", record["msg"])
	}

	if record["method"] != http.MethodGet {
		t.Fatalf("expected request log method %q, got %#v", http.MethodGet, record["method"])
	}

	if record["path"] != "/ping" {
		t.Fatalf("expected request log path /ping, got %#v", record["path"])
	}

	if status, ok := record["status"].(float64); !ok || int(status) != http.StatusOK {
		t.Fatalf("expected request log status %d, got %#v", http.StatusOK, record["status"])
	}

	if record["request_id"] != requestID {
		t.Fatalf("expected request log request_id %q, got %#v", requestID, record["request_id"])
	}

	if _, ok := record["duration"]; !ok {
		t.Fatalf("expected request log to include duration, got %#v", record)
	}
}

func TestServerSuppressesHealthyProbeAccessLogs(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	server := NewServerWithOptions(
		web.NewHealthSnapshot("opentoggl", []string{"identity"}),
		nil,
		ServerOptions{Logger: logger},
	)

	for _, path := range []string{"/healthz", "/readyz"} {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("expected %s to return 200, got %d", path, recorder.Code)
		}
	}

	if strings.TrimSpace(logs.String()) != "" {
		t.Fatalf("expected healthy /healthz and /readyz requests to suppress INFO access logs, got %q", logs.String())
	}
}

func TestServerLogsTraceCorrelationFieldsWhenPresent(t *testing.T) {
	var logs strings.Builder
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() {
		slog.SetDefault(previousLogger)
	})

	server := NewServer(web.NewHealthSnapshot("opentoggl", []string{"identity"}), func(server *echo.Echo) {
		server.GET("/ping", func(c *echo.Context) error {
			return c.NoContent(http.StatusOK)
		})
	})
	request := httptest.NewRequest(http.MethodGet, "/ping", nil)
	request.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	var record map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &record); err != nil {
		t.Fatalf("expected request log to emit json, got %q: %v", logs.String(), err)
	}

	if record["traceparent"] != "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" {
		t.Fatalf("expected request log traceparent, got %#v", record["traceparent"])
	}

	if record["trace_id"] != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("expected request log trace_id, got %#v", record["trace_id"])
	}

	if record["span_id"] != "00f067aa0ba902b7" {
		t.Fatalf("expected request log span_id, got %#v", record["span_id"])
	}
}

type nopSentryTransport struct{}

func (*nopSentryTransport) Configure(sentry.ClientOptions)        {}
func (*nopSentryTransport) SendEvent(*sentry.Event)               {}
func (*nopSentryTransport) Flush(time.Duration) bool              { return true }
func (*nopSentryTransport) FlushWithContext(context.Context) bool { return true }
func (*nopSentryTransport) Close()                                {}

func TestServerCorrelatesJSONLogsWithSentrySpanAndSentryTraceHeader(t *testing.T) {
	t.Run("prefers active Sentry span from middleware context", func(t *testing.T) {
		var logs strings.Builder
		logger := monitoring.NewJSONLogger(&logs)
		options := monitoring.Options("https://public@example.invalid/1", "production", "api@test", &nopSentryTransport{})
		options.TracesSampleRate = 1
		client, err := sentry.NewClient(options)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()

		var capturedTraceID, capturedSpanID string
		server := NewServerWithOptions(
			web.NewHealthSnapshot("opentoggl", []string{"identity"}),
			func(server *echo.Echo) {
				server.GET("/traced", func(c *echo.Context) error {
					span := sentry.SpanFromContext(c.Request().Context())
					if span == nil {
						t.Error("expected Sentry span in handler context")
						return c.NoContent(http.StatusInternalServerError)
					}
					capturedTraceID = span.TraceID.String()
					capturedSpanID = span.SpanID.String()
					return c.NoContent(http.StatusOK)
				})
			},
			ServerOptions{
				Logger:       logger,
				SentryClient: client,
			},
		)

		request := httptest.NewRequest(http.MethodGet, "/traced", nil)
		request.Header.Set("sentry-trace", "0123456789abcdef0123456789abcdef-fedcba9876543210-1")
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", recorder.Code)
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &record); err != nil {
			t.Fatalf("expected valid json log, got %q: %v", logs.String(), err)
		}
		if record["trace_id"] != "0123456789abcdef0123456789abcdef" || record["trace_id"] != capturedTraceID {
			t.Fatalf("expected Sentry trace_id %q, got %#v", capturedTraceID, record["trace_id"])
		}
		if record["span_id"] != capturedSpanID || capturedSpanID == "" || capturedSpanID == "fedcba9876543210" {
			t.Fatalf("expected server Sentry span_id %q, got %#v", capturedSpanID, record["span_id"])
		}
	})

	t.Run("falls back to sentry-trace header when no Sentry span is in context", func(t *testing.T) {
		var logs strings.Builder
		logger := slog.New(slog.NewJSONHandler(&logs, nil))
		server := NewServerWithOptions(
			web.NewHealthSnapshot("opentoggl", []string{"identity"}),
			func(server *echo.Echo) {
				server.GET("/fallback", func(c *echo.Context) error {
					return c.NoContent(http.StatusOK)
				})
			},
			ServerOptions{Logger: logger},
		)

		request := httptest.NewRequest(http.MethodGet, "/fallback", nil)
		request.Header.Set("sentry-trace", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-bbbbbbbbbbbbbbbb-1")
		request.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		server.ServeHTTP(httptest.NewRecorder(), request)

		var record map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &record); err != nil {
			t.Fatalf("expected valid json log, got %q: %v", logs.String(), err)
		}
		if record["trace_id"] != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
			t.Fatalf("expected sentry-trace trace_id fallback, got %#v", record["trace_id"])
		}
		if record["span_id"] != "bbbbbbbbbbbbbbbb" {
			t.Fatalf("expected sentry-trace span_id fallback, got %#v", record["span_id"])
		}
	})
}

func TestServerRejectsCrossOriginCookieMutations(t *testing.T) {
	server := NewServerWithOptions(
		web.NewHealthSnapshot("opentoggl", []string{"identity"}),
		func(server *echo.Echo) {
			server.POST("/web/v1/profile", func(c *echo.Context) error {
				return c.NoContent(http.StatusNoContent)
			})
		},
		ServerOptions{},
	)

	request := httptest.NewRequest(http.MethodPost, "https://opentickly.example/web/v1/profile", nil)
	request.Header.Set("Origin", "https://evil.example")
	request.Header.Set("Cookie", "opentoggl_session=session-123")
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected cross-origin cookie mutation to return 403, got %d", recorder.Code)
	}
}

func TestServerAllowsSameOriginCookieMutations(t *testing.T) {
	server := NewServerWithOptions(
		web.NewHealthSnapshot("opentoggl", []string{"identity"}),
		func(server *echo.Echo) {
			server.POST("/web/v1/profile", func(c *echo.Context) error {
				return c.NoContent(http.StatusNoContent)
			})
		},
		ServerOptions{},
	)

	request := httptest.NewRequest(http.MethodPost, "https://opentickly.example/web/v1/profile", nil)
	request.Header.Set("Origin", "https://opentickly.example")
	request.Header.Set("Cookie", "opentoggl_session=session-123")
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected same-origin cookie mutation to return 204, got %d", recorder.Code)
	}
}

func TestServerLogsHandlerErrorsWithInternalCause(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	server := NewServerWithOptions(
		web.NewHealthSnapshot("opentoggl", []string{"identity"}),
		func(server *echo.Echo) {
			server.GET("/boom", func(c *echo.Context) error {
				return httperror.New(http.StatusInternalServerError, "Internal Server Error").
					WithCause(errors.New("boom cause"))
			})
		},
		ServerOptions{
			Logger: logger,
		},
	)

	request := httptest.NewRequest(http.MethodGet, "/boom", nil)
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected /boom to return 500, got %d", recorder.Code)
	}

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected handler error log plus request log, got %q", logs.String())
	}

	var errorRecord map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &errorRecord); err != nil {
		t.Fatalf("expected error log to emit json, got %q: %v", lines[0], err)
	}

	if errorRecord["msg"] != "http handler error" {
		t.Fatalf("expected first log message to be handler error, got %#v", errorRecord["msg"])
	}
	if errorRecord["level"] != "ERROR" {
		t.Fatalf("expected 5xx handler error to log at ERROR level, got %#v", errorRecord["level"])
	}
	if errorRecord["error"] != "boom cause" {
		t.Fatalf("expected handler error cause to be logged, got %#v", errorRecord["error"])
	}
	if errorRecord["path"] != "/boom" {
		t.Fatalf("expected handler error path /boom, got %#v", errorRecord["path"])
	}
	if _, ok := errorRecord["request_id"]; !ok {
		t.Fatalf("expected handler error log to include request_id, got %#v", errorRecord)
	}
}

func TestServerLogsClientErrorsWithInternalCauseAndReturnsRealMessage(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	server := NewServerWithOptions(
		web.NewHealthSnapshot("opentoggl", []string{"identity"}),
		func(server *echo.Echo) {
			server.GET("/bad", func(c *echo.Context) error {
				return httperror.New(http.StatusBadRequest, "Bad Request").
					WithCause(errors.New("tracking time entry values are inconsistent"))
			})
		},
		ServerOptions{
			Logger: logger,
		},
	)

	request := httptest.NewRequest(http.MethodGet, "/bad", nil)
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected /bad to return 400, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("expected /bad response to be valid json: %v", err)
	}

	if response["message"] != "tracking time entry values are inconsistent" {
		t.Fatalf("expected real error message in response, got %#v", response["message"])
	}

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected handler error log plus request log, got %q", logs.String())
	}

	var errorRecord map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &errorRecord); err != nil {
		t.Fatalf("expected error log to emit json, got %q: %v", lines[0], err)
	}

	if errorRecord["msg"] != "http handler error" {
		t.Fatalf("expected first log message to be handler error, got %#v", errorRecord["msg"])
	}
	if errorRecord["level"] != "INFO" {
		t.Fatalf("expected 4xx client error to log at INFO level, got %#v", errorRecord["level"])
	}
	if errorRecord["error"] != "tracking time entry values are inconsistent" {
		t.Fatalf("expected client error cause to be logged, got %#v", errorRecord["error"])
	}
	if status, ok := errorRecord["status"].(float64); !ok || int(status) != http.StatusBadRequest {
		t.Fatalf("expected client error status %d, got %#v", http.StatusBadRequest, errorRecord["status"])
	}
}

func TestServerPreservesStructuredClientErrorWhileLoggingInternalCause(t *testing.T) {
	type deliveryError struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	server := NewServerWithOptions(
		web.NewHealthSnapshot("opentoggl", []string{"identity"}),
		func(server *echo.Echo) {
			server.POST("/invite", func(c *echo.Context) error {
				return httperror.New(http.StatusUnprocessableEntity, deliveryError{
					Error:   "timeout",
					Message: "Invitation email delivery failed.",
				}).WithCause(errors.New("smtp resolver timed out"))
			})
		},
		ServerOptions{},
	)

	request := httptest.NewRequest(http.MethodPost, "/invite", nil)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected /invite to return 422, got %d", recorder.Code)
	}
	var response deliveryError
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("expected structured response body: %v", err)
	}
	if response.Error != "timeout" || response.Message != "Invitation email delivery failed." {
		t.Fatalf("unexpected structured response: %#v", response)
	}
}

func TestServerReturns503WhenReadinessProbeFails(t *testing.T) {
	postgresListener := mustListenTCP(t)
	closedAddress := postgresListener.Addr().String()
	postgresListener.Close()

	redisListener := mustListenTCP(t)
	defer redisListener.Close()

	var logs strings.Builder
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	server := NewServerWithOptions(
		web.NewHealthSnapshot("opentoggl", []string{"identity"}),
		nil,
		ServerOptions{
			Logger: logger,
			Readiness: web.NewStartupReadinessProbe(web.StartupReadinessConfig{
				Service:     "opentoggl",
				DatabaseURL: "postgres://opentoggl@" + closedAddress + "/opentoggl",
				RedisURL:    "redis://" + redisListener.Addr().String() + "/0",
				Timeout:     100 * time.Millisecond,
			}),
		},
	)
	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	request.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected /readyz to return 503, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("expected /readyz response to be valid json: %v", err)
	}

	if response["status"] != web.StatusError {
		t.Fatalf("expected /readyz status error, got %#v", response["status"])
	}

	var readinessRecord map[string]any
	var requestRecord map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("expected readiness failure logs to be valid json, got %q: %v", line, err)
		}

		if record["msg"] == "readiness check failed" {
			readinessRecord = record
		}
		if record["msg"] == "http request" && record["path"] == "/readyz" {
			requestRecord = record
		}
	}

	if readinessRecord == nil {
		t.Fatalf("expected readiness failure diagnostics in logs, got %q", logs.String())
	}

	if readinessRecord["service"] != "opentoggl" {
		t.Fatalf("expected readiness failure log service %q, got %#v", "opentoggl", readinessRecord["service"])
	}

	if readinessRecord["check"] != "postgres" {
		t.Fatalf("expected readiness failure log check %q, got %#v", "postgres", readinessRecord["check"])
	}

	if readinessRecord["target"] != closedAddress {
		t.Fatalf("expected readiness failure log target %q, got %#v", closedAddress, readinessRecord["target"])
	}

	readinessMessage, ok := readinessRecord["message"].(string)
	if !ok || !strings.Contains(readinessMessage, closedAddress) {
		t.Fatalf(
			"expected readiness failure log message to mention %q, got %#v",
			closedAddress,
			readinessRecord["message"],
		)
	}

	if requestRecord == nil {
		t.Fatalf("expected request log for failing /readyz request, got %q", logs.String())
	}

	if requestRecord["method"] != http.MethodGet {
		t.Fatalf("expected /readyz request log method %q, got %#v", http.MethodGet, requestRecord["method"])
	}

	if status, ok := requestRecord["status"].(float64); !ok || int(status) != http.StatusServiceUnavailable {
		t.Fatalf(
			"expected /readyz request log status %d, got %#v",
			http.StatusServiceUnavailable,
			requestRecord["status"],
		)
	}

	if requestRecord["request_id"] == "" {
		t.Fatalf("expected /readyz request log request_id, got %#v", requestRecord["request_id"])
	}

	if requestRecord["trace_id"] != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("expected /readyz request log trace_id, got %#v", requestRecord["trace_id"])
	}

	if requestRecord["span_id"] != "00f067aa0ba902b7" {
		t.Fatalf("expected /readyz request log span_id, got %#v", requestRecord["span_id"])
	}

	if readinessRecord["request_id"] != requestRecord["request_id"] {
		t.Fatalf(
			"expected readiness failure log request_id %#v to match request log %#v",
			readinessRecord["request_id"],
			requestRecord["request_id"],
		)
	}

	if readinessRecord["trace_id"] != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("expected readiness failure log trace_id, got %#v", readinessRecord["trace_id"])
	}
}

func TestReadinessFailuresReachSentry(t *testing.T) {
	events := make(chan sentry.Event, 1)
	ingestion := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		decoder := json.NewDecoder(r.Body)
		var envelope json.RawMessage
		var item struct{ Type string }
		if err := decoder.Decode(&envelope); err != nil {
			t.Error(err)
		} else if err := decoder.Decode(&item); err != nil {
			t.Error(err)
		} else if item.Type == "event" {
			var event sentry.Event
			if err := decoder.Decode(&event); err != nil {
				t.Error(err)
			} else {
				select {
				case events <- event:
				default:
					t.Error("received more than one readiness event")
				}
			}
		}
	}))
	defer ingestion.Close()
	dsn := strings.Replace(ingestion.URL, "http://", "http://public@", 1) + "/1"
	client, err := sentry.NewClient(monitoring.Options(dsn, "production", "api@test", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	listener := mustListenTCP(t)
	address := listener.Addr().String()
	listener.Close()
	probe := web.NewStartupReadinessProbe(web.StartupReadinessConfig{
		Service:     "opentoggl",
		DatabaseURL: "postgres://" + address + "/db",
		RedisURL:    "redis://probe:SENSITIVE%zz@cache.invalid/0",
	})
	server := NewServerWithOptions(web.NewHealthSnapshot("opentoggl", nil), nil, ServerOptions{Readiness: probe})
	server.Use(monitoring.Middleware(client))
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if response.Code != http.StatusServiceUnavailable || !client.Flush(2*time.Second) || len(events) != 1 {
		t.Fatalf("expected one readiness event after HTTP 503, got status %d and %d events", response.Code, len(events))
	}
	event := <-events
	if strings.Contains(response.Body.String(), "SENSITIVE") || slices.ContainsFunc(event.Exception, func(e sentry.Exception) bool {
		return strings.Contains(e.Value, "SENSITIVE")
	}) {
		t.Fatal("readiness failure exposed the configured DSN")
	}
	if event.Transaction != "health.check" || event.Tags["http.status_code"] != "503" {
		t.Fatalf("missing health route context: %s, %v", event.Transaction, event.Tags)
	}
	isProbeFrame := func(frame sentry.Frame) bool {
		return filepath.Base(cmp.Or(frame.AbsPath, frame.Filename)) == "health.go" &&
			strings.Contains(frame.Function, "tcpDependencyCheck") && frame.Lineno > 0
	}
	for _, name := range []string{"postgres", "redis"} {
		if !slices.ContainsFunc(event.Exception, func(e sentry.Exception) bool {
			return strings.Contains(e.Value, name) && e.Stacktrace != nil && slices.ContainsFunc(e.Stacktrace.Frames, isProbeFrame)
		}) {
			t.Fatalf("missing %s readiness failure and probe frame in %v", name, event.Exception)
		}
	}
	if !slices.ContainsFunc(event.Exception, func(e sentry.Exception) bool {
		return e.Type == "*net.OpError" && strings.Contains(e.Value, address) && e.Mechanism != nil && e.Mechanism.ParentID != nil
	}) {
		t.Fatalf("missing underlying TCP error in %v", event.Exception)
	}
}

func TestServerDoesNotFallbackMissingStaticAssets(t *testing.T) {
	server := NewServer(web.NewHealthSnapshot("opentoggl", []string{"identity"}), nil)

	request := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	request.Header.Set("Accept", "*/*")
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected missing asset request to return 404, got %d", recorder.Code)
	}
}

func TestComposeRouteRegistrarsRegistersEachNonNilRegistrarInOrder(t *testing.T) {
	var calls []string
	server := NewServer(
		web.NewHealthSnapshot("opentoggl", []string{"identity"}),
		ComposeRouteRegistrars(
			func(*echo.Echo) { calls = append(calls, "first") },
			nil,
			func(*echo.Echo) { calls = append(calls, "second") },
		),
	)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected /healthz to return 200, got %d", recorder.Code)
	}

	if len(calls) != 2 {
		t.Fatalf("expected 2 registrar calls, got %d", len(calls))
	}

	if calls[0] != "first" || calls[1] != "second" {
		t.Fatalf("expected registrar order [first second], got %#v", calls)
	}
}

func mustListenTCP(t *testing.T) net.Listener {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("expected tcp listener to start: %v", err)
	}

	return listener
}
