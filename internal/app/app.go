// Package app wires Kpivia's modules into a runnable server.
//
// This is the composition root: it is the only package that knows about
// every module. New modules are constructed in New, register their readiness
// checks on a.Readiness, and expose HTTP operations through internal/api
// (spec-first) rather than by adding ad-hoc routes here.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/api"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/health"
	"github.com/AxelBroberg/kpivia/internal/platform/httpserver"
	"github.com/AxelBroberg/kpivia/internal/webui"
)

// App is a configured Kpivia server.
type App struct {
	Config    config.Config
	Logger    *slog.Logger
	Readiness *health.Registry
	// DB is the metadata database pool; nil only in tests that do not need it.
	DB *pgxpool.Pool

	server *httpserver.Server
}

// Option configures New.
type Option func(*App)

// WithDatabase supplies the metadata database pool (see
// internal/platform/database) and registers its readiness check. The caller
// owns the pool and closes it after Run returns.
func WithDatabase(pool *pgxpool.Pool) Option {
	return func(a *App) { a.DB = pool }
}

// New builds the application from cfg.
func New(cfg config.Config, logger *slog.Logger, opts ...Option) (*App, error) {
	a := &App{
		Config:    cfg,
		Logger:    logger,
		Readiness: health.NewRegistry(logger, health.DefaultTimeout),
	}
	for _, opt := range opts {
		opt(a)
	}
	if a.DB != nil {
		a.Readiness.Register("database", a.DB.Ping)
	}

	h, err := a.routes()
	if err != nil {
		return nil, err
	}
	a.server = httpserver.New(cfg.HTTP, logger, h)
	return a, nil
}

// routes builds the HTTP routing table:
//
//	/healthz, /readyz, /api/v1/...  operations from api/openapi.yaml
//	/api/...                        problem+json 404 for unknown API paths
//	/...                            single-page application
func (a *App) routes() (http.Handler, error) {
	mux := http.NewServeMux()
	api.Register(mux, api.NewServer(api.Deps{
		Logger:    a.Logger,
		Readiness: a.Readiness,
	}))

	spa, err := webui.Handler(webui.Assets())
	if err != nil {
		return nil, fmt.Errorf("web ui: %w", err)
	}
	mux.Handle("/", spa)
	return mux, nil
}

// Handler returns the fully wrapped HTTP handler; intended for tests.
func (a *App) Handler() http.Handler { return a.server.Handler() }

// Run serves until ctx is cancelled, then shuts down gracefully.
func (a *App) Run(ctx context.Context) error {
	return a.server.Run(ctx)
}
