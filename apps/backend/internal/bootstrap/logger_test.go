package bootstrap

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"opentoggl/backend/apps/backend/internal/monitoring"

	"github.com/getsentry/sentry-go"
)

type nopSentryTransport struct{}

func (*nopSentryTransport) Configure(sentry.ClientOptions)        {}
func (*nopSentryTransport) SendEvent(*sentry.Event)               {}
func (*nopSentryTransport) Flush(time.Duration) bool              { return true }
func (*nopSentryTransport) FlushWithContext(context.Context) bool { return true }
func (*nopSentryTransport) Close()                                {}

func TestConfigureDefaultLoggerInstallsJSONTraceLogger(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	configured := ConfigureDefaultLogger()
	if slog.Default() != configured {
		t.Fatal("expected ConfigureDefaultLogger to update slog.Default()")
	}

	var buf strings.Builder
	logger := monitoring.NewJSONLogger(&buf)
	options := monitoring.Options("https://public@example.invalid/1", "production", "api@test", &nopSentryTransport{})
	options.TracesSampleRate = 1
	client, err := sentry.NewClient(options)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	span := sentry.StartTransaction(monitoring.BackgroundContext(context.Background(), client), "http.server", sentry.WithOpName("http.server"))
	defer span.Finish()

	logger.InfoContext(span.Context(), "bootstrap json test")

	var record map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &record); err != nil {
		t.Fatalf("expected valid json output, got %q: %v", buf.String(), err)
	}
	if record["trace_id"] != span.TraceID.String() {
		t.Fatalf("expected trace_id %q, got %#v", span.TraceID.String(), record["trace_id"])
	}
	if record["span_id"] != span.SpanID.String() {
		t.Fatalf("expected span_id %q, got %#v", span.SpanID.String(), record["span_id"])
	}
}
