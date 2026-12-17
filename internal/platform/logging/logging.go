// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package logging builds the process-wide structured logger (log/slog).
//
// Use the *slog.Logger passed through constructors. Inside request handlers,
// prefer FromContext, which returns a logger annotated with the request ID,
// and the *Context logging methods (InfoContext, LogAttrs, ...) so that the
// record carries the trace and span IDs of the active span.
package logging

import (
	"context"
	"io"
	"log/slog"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

// New returns a logger that writes cfg.Format records at cfg.Level or above
// to w. Records logged with a context carrying an OpenTelemetry span get
// trace_id and span_id attributes (see TraceHandler).
func New(w io.Writer, cfg config.Log) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.Level}
	var h slog.Handler
	switch cfg.Format {
	case config.LogFormatText:
		h = slog.NewTextHandler(w, opts)
	default:
		h = slog.NewJSONHandler(w, opts)
	}
	return slog.New(NewTraceHandler(h))
}

type ctxKey struct{}

// NewContext returns a copy of ctx carrying l.
func NewContext(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// FromContext returns the logger stored in ctx, or slog.Default() if none.
func FromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

// ErrorText returns err's text with line breaks removed, for log attributes
// where the error may echo request data: a value with a newline could
// otherwise forge a log line (CWE-117).
func ErrorText(err error) string {
	if err == nil {
		return ""
	}
	s := strings.ReplaceAll(err.Error(), "\n", " ")
	return strings.ReplaceAll(s, "\r", " ")
}
