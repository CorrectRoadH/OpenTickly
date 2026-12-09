package monitoring

import (
	"context"
	"io"
	"log/slog"
	"os"

	"github.com/getsentry/sentry-go"
)

const (
	zeroTraceID = "00000000000000000000000000000000"
	zeroSpanID  = "0000000000000000"
)

type traceHandler struct {
	base       slog.Handler
	hasTraceID bool
	hasSpanID  bool
}

// NewTraceHandler wraps a slog.Handler so log calls with a context carrying a
// Sentry span automatically include trace_id and span_id attributes.
func NewTraceHandler(base slog.Handler) slog.Handler {
	if base == nil {
		return nil
	}
	if _, ok := base.(*traceHandler); ok {
		return base
	}
	return &traceHandler{base: base}
}

// NewJSONLogger returns a structured JSON slog.Logger wrapped with
// NewTraceHandler, writing to w (or os.Stderr when w is nil).
func NewJSONLogger(w io.Writer) *slog.Logger {
	if w == nil {
		w = os.Stderr
	}
	return slog.New(NewTraceHandler(slog.NewJSONHandler(w, nil)))
}

func (h *traceHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.base.Enabled(ctx, level)
}

func (h *traceHandler) Handle(ctx context.Context, record slog.Record) error {
	if ctx != nil && (!h.hasTraceID || !h.hasSpanID) {
		if span := sentry.SpanFromContext(ctx); span != nil {
			hasTraceID := h.hasTraceID
			hasSpanID := h.hasSpanID
			record.Attrs(func(attr slog.Attr) bool {
				switch attr.Key {
				case "trace_id":
					hasTraceID = true
				case "span_id":
					hasSpanID = true
				}
				return !(hasTraceID && hasSpanID)
			})
			if !hasTraceID || !hasSpanID {
				record = record.Clone()
				if !hasTraceID {
					if traceID := span.TraceID.String(); traceID != "" && traceID != zeroTraceID {
						record.AddAttrs(slog.String("trace_id", traceID))
					}
				}
				if !hasSpanID {
					if spanID := span.SpanID.String(); spanID != "" && spanID != zeroSpanID {
						record.AddAttrs(slog.String("span_id", spanID))
					}
				}
			}
		}
	}
	return h.base.Handle(ctx, record)
}

func (h *traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	hasTraceID := h.hasTraceID
	hasSpanID := h.hasSpanID
	for _, attr := range attrs {
		switch attr.Key {
		case "trace_id":
			hasTraceID = true
		case "span_id":
			hasSpanID = true
		}
	}
	return &traceHandler{
		base:       h.base.WithAttrs(attrs),
		hasTraceID: hasTraceID,
		hasSpanID:  hasSpanID,
	}
}

func (h *traceHandler) WithGroup(name string) slog.Handler {
	return &traceHandler{
		base:       h.base.WithGroup(name),
		hasTraceID: h.hasTraceID,
		hasSpanID:  h.hasSpanID,
	}
}
