// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package httpserver runs Kpivia's HTTP server: hardened net/http settings,
// TLS, the standard middleware stack and graceful shutdown.
package httpserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

// Server is an HTTP server with graceful shutdown.
type Server struct {
	cfg    config.HTTP
	logger *slog.Logger
	srv    *http.Server
}

// New returns a server that serves handler wrapped in the standard middleware
// stack (request ID, security headers, access log, panic recovery). The
// optional outer middlewares run before the standard stack, outermost first;
// they are meant for instrumentation such as tracing.
func New(cfg config.HTTP, logger *slog.Logger, handler http.Handler, outer ...Middleware) *Server {
	stack := append(outer[:len(outer):len(outer)],
		RequestID(logger),
		SecurityHeaders(SecurityHeaderOptions{HSTS: cfg.TLS.Enabled(), EmbedFrameAncestors: cfg.EmbedFrameAncestors}),
		AccessLog(),
		Recover(),
	)
	h := Chain(handler, stack...)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           h,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
	return &Server{cfg: cfg, logger: logger, srv: srv}
}

// Run listens on the configured address and serves until ctx is cancelled,
// then shuts down gracefully within the configured shutdown timeout.
func (s *Server) Run(ctx context.Context) error {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.cfg.Addr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve is like Run but accepts connections on ln, which it closes. It is
// useful in tests that listen on an ephemeral port.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	errc := make(chan error, 1)
	go func() {
		s.logger.InfoContext(ctx, "http server listening",
			slog.String("addr", ln.Addr().String()),
			slog.Bool("tls", s.cfg.TLS.Enabled()),
		)
		if s.cfg.TLS.Enabled() {
			errc <- s.srv.ServeTLS(ln, s.cfg.TLS.CertFile, s.cfg.TLS.KeyFile)
		} else {
			errc <- s.srv.Serve(ln)
		}
	}()

	select {
	case err := <-errc:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	s.logger.Info("http server shutting down", slog.Duration("timeout", s.cfg.ShutdownTimeout))
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.cfg.ShutdownTimeout)
	defer cancel()
	if err := s.srv.Shutdown(shutdownCtx); err != nil {
		// Deadline exceeded: force-close remaining connections.
		_ = s.srv.Close()
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}
	s.logger.Info("http server stopped")
	return nil
}

// Handler returns the fully wrapped handler; intended for tests.
func (s *Server) Handler() http.Handler { return s.srv.Handler }
