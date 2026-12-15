// Package logging builds the process-wide structured logger (log/slog).
//
// Use the *slog.Logger passed through constructors. Inside request handlers,
// prefer FromContext, which returns a logger annotated with the request ID.
package logging

import (
	"context"
	"io"
	"log/slog"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

// New returns a logger that writes cfg.Format records at cfg.Level or above
// to w.
func New(w io.Writer, cfg config.Log) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.Level}
	var h slog.Handler
	switch cfg.Format {
	case config.LogFormatText:
		h = slog.NewTextHandler(w, opts)
	default:
		h = slog.NewJSONHandler(w, opts)
	}
	return slog.New(h)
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
