// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package app wires Kpivia's modules into a runnable server.
//
// This is the composition root: it is the only package that knows about
// every module. New modules are constructed in New, register their readiness
// checks on a.Readiness, and expose HTTP operations through internal/api
// (spec-first) rather than by adding ad-hoc routes here.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/ai"
	"github.com/AxelBroberg/kpivia/internal/api"
	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/auth/passwords"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/branding"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/dataapp"
	"github.com/AxelBroberg/kpivia/internal/datasource/catalog"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/datasource/uploads"
	"github.com/AxelBroberg/kpivia/internal/extract"
	extractstore "github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/governance"
	"github.com/AxelBroberg/kpivia/internal/input"
	"github.com/AxelBroberg/kpivia/internal/licenseadmin"
	"github.com/AxelBroberg/kpivia/internal/platform/buildinfo"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database/queries"
	"github.com/AxelBroberg/kpivia/internal/platform/health"
	"github.com/AxelBroberg/kpivia/internal/platform/httpserver"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
	"github.com/AxelBroberg/kpivia/internal/platform/mail"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/platform/telemetry"
	"github.com/AxelBroberg/kpivia/internal/platform/updatecheck"
	"github.com/AxelBroberg/kpivia/internal/privacy"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/query/cache"
	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/scim"
	"github.com/AxelBroberg/kpivia/internal/seats"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/store"
	"github.com/AxelBroberg/kpivia/internal/sharing"
	"github.com/AxelBroberg/kpivia/internal/sso"
	"github.com/AxelBroberg/kpivia/internal/webui"
	"github.com/AxelBroberg/kpivia/internal/workspace"
)

// App is a configured Kpivia server.
type App struct {
	Config    config.Config
	Logger    *slog.Logger
	Readiness *health.Registry
	// DB is the metadata database pool; nil only in tests that do not need it.
	DB *pgxpool.Pool
	// Crypto encrypts secrets stored in the database; nil only in tests
	// that do not need it.
	Crypto *crypto.Service
	// Telemetry provides tracer and meter providers for module
	// instrumentation (for example pgx tracing).
	Telemetry *telemetry.Telemetry
	// Audit records security-relevant events. Modules receive it in New:
	// an audit.Store when a database is configured, else audit.Nop.
	Audit audit.Recorder
	// DataSources manages data sources and their connection pools; nil
	// without a database.
	DataSources *sources.Service
	// Queries runs SQL against data sources; nil without a database.
	Queries *query.Engine
	// queryCache keeps query results; nil when disabled.
	queryCache *cache.Cache
	// License holds the verified license key (Community without one).
	License *license.Manager
	// LicenseAdmin uploads and replaces the license key and audits it (nil without a database).
	LicenseAdmin *licenseadmin.Service
	// Seats meters the seats the license covers (nil without a database).
	Seats *seats.Service
	// updates checks for new releases; its Run returns at once when disabled.
	updates *updatecheck.Checker
	// Catalog keeps the data source catalogue (schema sync); nil without a
	// database.
	Catalog *catalog.Service
	// Uploads loads files into uploads data sources; nil without a database.
	Uploads *uploads.Service
	// Authz checks permissions and AuthzService changes roles, groups and
	// grants; both are nil without a database (the API then allows only
	// public operations).
	Authz        *authz.Authorizer
	AuthzService *authz.Service
	// Content manages collections and saved questions; nil without a
	// database.
	Content *content.Service
	// Sharing manages public dashboard links; nil without a database.
	Sharing *sharing.Service
	// Schedule runs report subscriptions; nil without a database or
	// encryption keys.
	Schedule *schedule.Service
	// ExtractDefs manages extract definitions and Extracts keeps their
	// generations; ExtractDefs is nil without a database and Extracts is nil
	// unless KPIVIA_EXTRACTS_DIR is set and this build has DuckDB.
	ExtractDefs *extract.Service
	Extracts    *extractstore.Manager
	// Input manages governed input tables (write-back); nil without a
	// database.
	Input *input.Service
	// AI is the optional query assistant; nil unless KPIVIA_AI_ENABLED.
	AI *ai.Assistant
	// DataApp runs approval requests and webhooks of data apps; nil without a
	// database.
	DataApp *dataapp.Service
	// Jobs enqueues background jobs and, in worker processes, works them;
	// nil without a database.
	Jobs *jobs.Client
	// subject identifies the signed-in caller; see WithSubjectFunc.
	subject authz.SubjectFunc
	// jobRegistry collects workers and periodic jobs until Jobs is created.
	jobRegistry *jobs.Registry
	// Auth authenticates users and manages sessions; nil without a database.
	Auth *auth.Service
	// SSO manages OIDC identity providers and sign-in; nil without a
	// database.
	SSO *sso.Service
	// SCIM provisions people and groups for an identity provider; nil
	// without a database.
	SCIM *scim.Service
	// Workspaces manages workspaces and confines requests to them; nil
	// without a database.
	Workspaces *workspace.Service
	// Privacy supports GDPR requests; nil without a database.
	Privacy *privacy.Service
	// Governance computes usage and access review reports; nil without a
	// database.
	Governance *governance.Service
	// Branding holds the white-label settings; nil without a database.
	Branding *branding.Service
	// Semantic stores semantic models and data policies; nil without a
	// database.
	Semantic *store.Store

	server *httpserver.Server
	// auditExporter forwards the audit log to SIEM sinks; nil when none is
	// configured.
	auditExporter *audit.Exporter
	// closers release resources owned by modules when Run ends.
	closers []func() error
	// authHasher and firstUserHook customise Auth (WithPasswordHasher,
	// WithFirstUserHook).
	authHasher    *passwords.Hasher
	firstUserHook auth.FirstUserHook
	// auditMaintainer applies audit retention; nil without a database.
	auditMaintainer *audit.Maintainer
	// telemetryOpts are passed to telemetry.New when no Telemetry is supplied.
	telemetryOpts []telemetry.Option
}

// telemetryShutdownTimeout bounds the final flush of spans and metrics.
const telemetryShutdownTimeout = 10 * time.Second

// Option configures New.
type Option func(*App)

// WithDatabase supplies the metadata database pool (see
// internal/platform/database) and registers its readiness check. The caller
// owns the pool and closes it after Run returns.
func WithDatabase(pool *pgxpool.Pool) Option {
	return func(a *App) { a.DB = pool }
}

// WithAuditRecorder replaces the audit recorder, for example with a fake in
// tests. By default New uses an audit.Store on the database.
func WithAuditRecorder(r audit.Recorder) Option {
	return func(a *App) { a.Audit = r }
}

// WithSubjectFunc tells authorisation who the signed-in caller is (the
// identity module's current user). Without it nobody is signed in.
func WithSubjectFunc(f authz.SubjectFunc) Option {
	return func(a *App) { a.subject = f }
}

// WithJobs registers background job workers and periodic jobs (see
// internal/platform/jobs). Register runs during New, before the job client
// starts; modules built in New register theirs on a.jobRegistry directly.
func WithJobs(register func(*jobs.Registry)) Option {
	return func(a *App) { register(a.jobRegistry) }
}

// WithCrypto supplies the envelope encryption service (internal/crypto).
func WithCrypto(svc *crypto.Service) Option {
	return func(a *App) { a.Crypto = svc }
}

// EncryptedFields lists every database column that holds ciphertexts from
// internal/crypto, so that `kpivia keys rotate` re-wraps them all. Modules
// that store secrets append their fields here.
func EncryptedFields() []crypto.Field {
	return []crypto.Field{
		{Table: "data_sources", Column: "secrets", IDColumn: "id"},
		{Table: "user_totp", Column: "secret", IDColumn: "user_id"},
		{Table: "delivery_channels", Column: "secrets", IDColumn: "id"},
		{Table: "app_webhook_secrets", Column: "secret", IDColumn: "id"},
		{Table: "oidc_providers", Column: "client_secret", IDColumn: "id"},
		{Table: "sso_login_states", Column: "code_verifier", IDColumn: "id"},
		{Table: "license_key", Column: "token", IDColumn: "id"},
	}
}

// WithTelemetry supplies telemetry created by the caller, so that modules
// built before New (the database pool) can share its providers. The App takes
// ownership: Run, or New on failure, shuts it down.
func WithTelemetry(tel *telemetry.Telemetry) Option {
	return func(a *App) { a.Telemetry = tel }
}

// WithTelemetryOptions passes options to telemetry.New when New creates the
// telemetry itself (no WithTelemetry); tests use it to record spans and
// metrics.
func WithTelemetryOptions(opts ...telemetry.Option) Option {
	return func(a *App) { a.telemetryOpts = append(a.telemetryOpts, opts...) }
}

// New builds the application from cfg.
func New(cfg config.Config, logger *slog.Logger, opts ...Option) (*App, error) {
	a := &App{
		Config:      cfg,
		Logger:      logger,
		Readiness:   health.NewRegistry(logger, health.DefaultTimeout),
		jobRegistry: jobs.NewRegistry(),
	}
	for _, opt := range opts {
		opt(a)
	}
	if a.Telemetry == nil {
		tel, err := telemetry.New(context.Background(), cfg.Telemetry, logger, a.telemetryOpts...)
		if err != nil {
			return nil, fmt.Errorf("telemetry: %w", err)
		}
		a.Telemetry = tel
	}
	tel := a.Telemetry
	a.License = a.loadLicense(cfg, logger)
	a.updates = updatecheck.New(cfg.UpdateCheck, cfg.UpdateCheckURL, buildinfo.Get().Version, logger)
	if a.DB != nil {
		a.Readiness.Register("database", a.DB.Ping)
	}
	if a.Audit == nil {
		a.Audit = audit.Nop{}
		if a.DB != nil {
			a.Audit = audit.NewStore(a.DB)
		}
	}
	if a.subject == nil {
		a.subject = authSubject
	}
	if a.DB != nil {
		a.Authz = authz.NewAuthorizer(a.DB, a.subject, a.Audit)
		txRec, ok := a.Audit.(audit.TxRecorder)
		if !ok {
			_ = tel.Shutdown(context.Background())
			return nil, errors.New("audit recorder must support transactions (audit.TxRecorder)")
		}
		a.AuthzService = authz.NewService(a.DB, a.subject, txRec)
		a.Semantic = store.New(a.DB, semantic.ValidateOptions{}, store.WithAudit(txRec, a.auditActor))
		a.Privacy = privacy.New(a.DB, a.Audit, a.auditActor, privacy.WithRetention(a.retentionSettings()),
			privacy.WithEraser(privacy.Eraser{Name: "inputRows", Run: a.eraseInputTables}))
		a.Governance = governance.New(a.DB, a.Audit, a.auditActor)
		a.Branding = branding.New(a.DB, a.Audit, a.auditActor)
		a.LicenseAdmin = licenseadmin.New(licenseadmin.Deps{
			DB: a.DB, License: a.License, Cipher: a.cipher(), Audit: txRec, Actor: a.auditActor,
			EnvManaged: cfg.License.Key != "", InstanceID: a.instanceID, Logger: logger,
		})
		if err := a.LicenseAdmin.Load(context.Background()); err != nil {
			logger.Warn("license: loading the uploaded key failed; running as Community", "error", licenseadmin.LogText(err))
		}
		a.Seats = seats.New(seats.Deps{
			DB: a.DB, License: a.License, Audit: txRec, Logger: logger,
			InstanceID: a.instanceID,
		})
	}

	if a.DB != nil {
		svc, err := newDataSources(a)
		if err != nil {
			_ = tel.Shutdown(context.Background())
			return nil, err
		}
		a.DataSources = svc
		mb := int64(1 << 20)
		qc, err := cache.New(cache.Options{
			TTL:           cfg.QueryCache.TTL,
			MemoryBytes:   int64(cfg.QueryCache.MemoryMB) * mb,
			Dir:           cfg.QueryCache.Dir,
			DiskBytes:     int64(cfg.QueryCache.DiskMB) * mb,
			MaxEntryBytes: int64(cfg.QueryCache.MaxEntryMB) * mb,
			Logger:        logger,
		})
		if err != nil {
			_ = tel.Shutdown(context.Background())
			return nil, err
		}
		a.queryCache = qc
		a.Queries = query.New(svc, a.DB, a.Audit, a.Logger, query.Options{Cache: qc})
		a.Catalog = catalog.New(catalog.Deps{DB: a.DB, Sources: svc, Audit: a.Audit, Actor: a.actor, Logger: logger})
		catalog.Register(a.jobRegistry, a.Catalog)
		a.Uploads = uploads.New(uploads.Deps{
			DB: a.DB, Sources: svc, DataDir: cfg.DataSource.DataDir,
			MaxBytes: int64(cfg.DataSource.UploadMaxMB) << 20,
			Audit:    a.Audit, Actor: a.actor, Logger: logger, Changed: a.uploadsChanged,
		})
		uploads.Register(a.jobRegistry, a.Uploads)
		a.Content = content.New(content.Deps{
			DB: a.DB, Checker: a.Authz, Scoper: a.Authz, Grants: a.AuthzService, Audit: a.Audit, Actor: a.actor,
		})
		a.Sharing = sharing.New(sharing.Deps{
			DB: a.DB, Audit: a.Audit,
			Config: sharing.Config{Enabled: cfg.PublicLinks.Enabled, MaxLifetime: cfg.PublicLinks.MaxLifetime},
		})
	}

	if err := a.newExtracts(); err != nil {
		_ = tel.Shutdown(context.Background())
		return nil, err
	}
	if err := a.newSchedule(); err != nil {
		_ = tel.Shutdown(context.Background())
		return nil, err
	}

	if a.DB != nil {
		day := 24 * time.Hour
		a.auditMaintainer = audit.NewMaintainer(a.DB, a.Audit, audit.RetentionPolicy{
			PseudonymiseAfter: time.Duration(cfg.Audit.PseudonymiseAfterDays) * day,
			DeleteAfter:       time.Duration(cfg.Audit.RetentionDays) * day,
		}, logger)
	}
	if a.DB != nil && cfg.AuditExport.Enabled() {
		exp, err := newAuditExporter(cfg.AuditExport, a.DB, logger)
		if err != nil {
			_ = tel.Shutdown(context.Background())
			return nil, fmt.Errorf("audit export: %w", err)
		}
		a.auditExporter = exp
	}
	if a.firstUserHook == nil && a.AuthzService != nil {
		svc := a.AuthzService
		a.firstUserHook = func(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
			return svc.AssignRoleTx(ctx, tx, authz.RoleAdmin, authz.UserPrincipal(userID))
		}
	}
	authSvc, err := a.newAuth()
	if err != nil {
		_ = tel.Shutdown(context.Background())
		return nil, fmt.Errorf("auth: %w", err)
	}
	a.Auth = authSvc
	a.SCIM = a.newSCIM()
	a.Workspaces = workspace.New(a.DB, a.Audit, a.actor, a.Config.Workspaces.Enabled)
	a.Input = a.newInput()
	if a.AI, err = a.newAI(); err != nil {
		_ = tel.Shutdown(context.Background())
		return nil, err
	}
	if a.DataApp, err = a.newDataApp(); err != nil {
		_ = tel.Shutdown(context.Background())
		return nil, err
	}
	a.SSO = a.newSSO()

	// Modules register their workers above; the client comes last.
	if a.DB != nil {
		jc, err := jobs.New(a.DB, a.jobRegistry, logger, jobs.Options{
			Work: cfg.Roles.Worker, MaxWorkers: cfg.Jobs.MaxWorkers,
		})
		if err != nil {
			_ = tel.Shutdown(context.Background())
			return nil, err
		}
		a.Jobs = jc
		if a.Schedule != nil {
			a.Schedule.UseJobs(jc)
		}
		if a.ExtractDefs != nil {
			a.ExtractDefs.UseJobs(jc)
		}
		if a.Catalog != nil {
			a.Catalog.UseJobs(jc)
		}
		a.Readiness.Register("jobs", jc.Ping)
	}
	logger.Info("process roles", "roles", cfg.Roles.String())

	h, err := a.routes()
	if err != nil {
		_ = tel.Shutdown(context.Background())
		return nil, err
	}
	a.server = httpserver.New(cfg.HTTP, logger, h, tel.HTTPMiddleware())
	return a, nil
}

// auditActor identifies the signed-in caller in audit events of modules
// that only know the request context.
func (a *App) auditActor(ctx context.Context) audit.Actor {
	if sub, ok := a.subject(ctx); ok {
		return audit.Actor{Type: audit.ActorType(sub.Kind), ID: sub.UserID.String()}
	}
	return audit.Actor{Type: audit.ActorSystem}
}

// routes builds the HTTP routing table:
//
//	/healthz, /readyz, /api/v1/...  operations from api/openapi.yaml
//	/api/...                        problem+json 404 for unknown API paths
//	/scim/v2/...                    SCIM 2.0 provisioning (internal/scim)
//	/...                            single-page application
func (a *App) routes() (http.Handler, error) {
	mux := http.NewServeMux()
	var mailer mail.Sender
	if c := a.Config.SMTP; c.Enabled() {
		m, err := mail.NewSMTP(mail.Config{
			Host: c.Host, Port: c.Port, Username: c.Username, Password: c.Password,
			From: c.From, TLS: mail.TLSMode(c.TLS),
		})
		if err != nil {
			return nil, err
		}
		mailer = a.brandedMail(m)
	}
	deps := api.Deps{
		DefaultLanguage:       a.Config.DefaultLanguage,
		DocsURL:               a.Config.DocsURL,
		Updates:               a.updates,
		License:               a.License,
		Seats:                 a.Seats,
		LicenseAdmin:          a.LicenseAdmin,
		Mailer:                mailer,
		Jobs:                  a.Jobs,
		Roles:                 a.Config.Roles.String(),
		UpdateCheck:           a.Config.UpdateCheck,
		OfflineSnapshots:      a.Config.Offline.Snapshots,
		OfflineRetention:      a.Config.Offline.SnapshotRetention,
		PublicURLSet:          a.Config.PublicURL != "",
		Settings:              diagnosticSettings(a.Config),
		Logger:                a.Logger,
		Readiness:             a.Readiness,
		Auth:                  a.Auth,
		Cookies:               a.cookies(),
		DataSources:           a.DataSources,
		Queries:               a.Queries,
		Catalog:               a.Catalog,
		Uploads:               a.Uploads,
		UploadTimeout:         a.Config.DataSource.UploadTimeout,
		Principal:             a.principal,
		AuthzService:          a.AuthzService,
		Content:               a.Content,
		Sharing:               a.Sharing,
		Schedule:              a.Schedule,
		AI:                    a.AI,
		Extracts:              a.ExtractDefs,
		Input:                 a.Input,
		DataApp:               a.DataApp,
		ExtractRouter:         a.extractRouter(),
		AuditDB:               a.DB,
		Audit:                 a.Audit,
		Semantic:              a.Semantic,
		LineageBlockCertified: a.Config.Lineage.BlockCertified,
		EmbedHostOrigins:      a.Config.HTTP.EmbedFrameAncestors,
		SSO:                   a.SSO,
		SCIM:                  a.SCIM,
		Workspaces:            a.Workspaces,
		Privacy:               a.Privacy,
		Governance:            a.Governance,
		Branding:              a.Branding,
	}
	if a.Authz != nil {
		deps.Authz = a.Authz
	}
	api.Register(mux, api.NewServer(deps))
	if a.SCIM != nil {
		// SCIM has its own bearer-token authentication and media type, so it
		// sits outside the session middleware and the generated API.
		mux.Handle("/scim/v2/", scim.NewHandler(a.SCIM))
	}

	spa, err := webui.Handler(webui.Assets())
	if err != nil {
		return nil, fmt.Errorf("web ui: %w", err)
	}
	mux.Handle("/", spa)
	var h http.Handler = mux
	if !a.Config.Roles.Web {
		h = healthOnly(mux)
	}
	h = a.workspaceMiddleware(h)
	h = audit.Middleware(a.authMiddleware(authz.Middleware(telemetry.RouteMiddleware(h))))
	return httpserver.TrustedProxies(a.Config.HTTP.TrustedProxies)(h), nil
}

// healthOnly serves only the probes, for processes without the web role.
func healthOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz", "/readyz":
			next.ServeHTTP(w, r)
		default:
			problem.Error(w, r, http.StatusNotFound, "This process only runs background jobs.")
		}
	})
}

// Handler returns the fully wrapped HTTP handler; intended for tests.
func (a *App) Handler() http.Handler { return a.server.Handler() }

// Run serves the public HTTP server and, if configured, the metrics
// endpoint until ctx is cancelled or one of them fails. It then shuts both
// down gracefully and flushes telemetry.
func (a *App) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	defer func() {
		for _, c := range a.closers {
			_ = c()
		}
	}()
	servers := []func(context.Context) error{a.server.Run, a.Telemetry.ServeMetrics, a.updates.Run}
	if a.queryCache != nil {
		servers = append(servers, a.queryCache.Run)
	}
	if a.auditExporter != nil {
		servers = append(servers, a.auditExporter.Run)
	}
	if a.Auth != nil {
		servers = append(servers, a.Auth.Run)
	}
	if a.auditMaintainer != nil {
		servers = append(servers, a.auditMaintainer.Run)
	}
	if a.Input != nil && a.Config.Roles.Worker {
		servers = append(servers, a.Input.Run)
	}
	if a.DataApp != nil && a.Config.Roles.Worker {
		servers = append(servers, a.DataApp.Run)
	}
	if a.LicenseAdmin != nil {
		servers = append(servers, a.LicenseAdmin.Run)
	}
	if a.Seats != nil && a.Config.Roles.Worker {
		servers = append(servers, a.Seats.Run)
	}
	if a.Jobs != nil {
		servers = append(servers, a.Jobs.Run)
	}
	errc := make(chan error, len(servers))
	for _, run := range servers {
		go func() { errc <- run(ctx) }()
	}
	var errs []error
	for range servers {
		if err := <-errc; err != nil {
			errs = append(errs, err)
			cancel() // one server failed: stop the other
		}
	}

	if a.DataSources != nil {
		if err := a.DataSources.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close data sources: %w", err))
		}
	}

	flushCtx, cancelFlush := context.WithTimeout(context.WithoutCancel(ctx), telemetryShutdownTimeout)
	defer cancelFlush()
	if err := a.Telemetry.Shutdown(flushCtx); err != nil {
		errs = append(errs, fmt.Errorf("telemetry shutdown: %w", err))
	}
	return errors.Join(errs...)
}

// newAuditExporter creates the configured SIEM sinks.
func newAuditExporter(cfg config.AuditExport, pool *pgxpool.Pool, logger *slog.Logger) (*audit.Exporter, error) {
	var sinks []audit.Sink
	if cfg.WebhookURL != "" {
		s, err := audit.NewWebhookSink(cfg.WebhookURL, cfg.WebhookSecret)
		if err != nil {
			return nil, err
		}
		sinks = append(sinks, s)
	}
	if cfg.SyslogAddr != "" {
		s, err := audit.NewSyslogSink(cfg.SyslogAddr)
		if err != nil {
			return nil, err
		}
		sinks = append(sinks, s)
	}
	if cfg.OTLP {
		ctx := context.Background()
		exp, err := telemetry.NewLogExporter(ctx)
		if err != nil {
			return nil, err
		}
		res, err := telemetry.Resource(ctx)
		if err != nil {
			return nil, err
		}
		sinks = append(sinks, audit.NewOTLPSink(exp, res))
	}
	logger.Info("audit export enabled", "config", cfg)
	return audit.NewExporter(pool, logger, audit.ExporterOptions{
		Interval: cfg.Interval,
		Personal: cfg.Personal,
	}, sinks...), nil
}

// workspaceMiddleware confines signed-in requests to their user's workspace
// when workspaces are enabled. Holders of workspaces.manage (platform
// administrators) are not confined. It runs inside the authz middleware so
// the permission check shares its per-request cache.
func (a *App) workspaceMiddleware(next http.Handler) http.Handler {
	if a.Workspaces == nil || a.Authz == nil || !a.Workspaces.Enabled() {
		return next
	}
	return a.Workspaces.Middleware(
		func(ctx context.Context) (uuid.UUID, bool) {
			u, ok := auth.CurrentUser(ctx)
			return u.ID, ok
		},
		func(ctx context.Context) (bool, error) { return a.Authz.Has(ctx, authz.WorkspacesManage) },
	)(next)
}

// retentionSettings lists how long data lives, for the privacy inventory.
func (a *App) retentionSettings() []privacy.RetentionSetting {
	c := a.Config
	days := func(n int, forever string) string {
		if n == 0 {
			return forever
		}
		return fmt.Sprintf("%d days", n)
	}
	return []privacy.RetentionSetting{
		{Name: "Audit events are deleted after", Value: days(c.Audit.RetentionDays, "kept forever"), Setting: "KPIVIA_AUDIT_RETENTION_DAYS"},
		{Name: "Personal data of audit events is removed after", Value: days(c.Audit.PseudonymiseAfterDays, "never"), Setting: "KPIVIA_AUDIT_PSEUDONYMISE_AFTER_DAYS"},
		{Name: "Sessions end after inactivity of", Value: c.Auth.SessionIdleTimeout.String(), Setting: "KPIVIA_AUTH_SESSION_IDLE_TIMEOUT"},
		{Name: "Sessions end after at most", Value: c.Auth.SessionMaxAge.String(), Setting: "KPIVIA_AUTH_SESSION_MAX_AGE"},
		{Name: "API tokens without an expiry last", Value: c.Auth.TokenDefaultLifetime.String(), Setting: "KPIVIA_AUTH_TOKEN_DEFAULT_LIFETIME"},
	}
}

// eraseInputTables erases a person's personal columns in every input table the
// caller manages (GDPR erasure). It returns the number of rows changed.
func (a *App) eraseInputTables(ctx context.Context, person uuid.UUID) (int64, error) {
	if a.Input == nil {
		return 0, nil
	}
	tables, err := a.Input.ListTables(ctx)
	if err != nil {
		return 0, err
	}
	var rows int64
	for _, t := range tables {
		res, err := a.Input.Erase(ctx, t.ID, input.ErasureInput{PersonID: &person})
		if err != nil {
			return rows, fmt.Errorf("input table %s: %w", t.Slug, err)
		}
		rows += int64(res.Rows)
	}
	return rows, nil
}

// brandedMail applies the instance branding to every email m sends.
func (a *App) brandedMail(m mail.Sender) mail.Sender {
	if a.Branding == nil {
		return m
	}
	return branding.Mailer{Inner: m, Svc: a.Branding}
}

// instanceID returns the id of this installation, or "" when unknown.
func (a *App) instanceID(ctx context.Context) string {
	inst, err := queries.New(a.DB).GetInstance(ctx)
	if err != nil {
		return ""
	}
	return inst.InstanceID.String()
}

// cipher returns the encryption service as an interface that is nil (not a
// typed nil) when encryption is not configured.
func (a *App) cipher() licenseadmin.Cipher {
	if a.Crypto == nil {
		return nil
	}
	return a.Crypto
}

// loadLicense verifies the configured license key offline and logs the
// outcome (never the key). A key that does not verify does not stop the
// server: the installation runs as Community and GET /api/v1/license says
// why.
func (a *App) loadLicense(cfg config.Config, logger *slog.Logger) *license.Manager {
	instanceID := ""
	if a.DB != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		inst, err := queries.New(a.DB).GetInstance(ctx)
		if err != nil {
			logger.Warn("license: reading the instance id failed; an instance-bound license is not checked", "error", err)
		} else {
			instanceID = inst.InstanceID.String()
		}
	}
	// The key ring and the instance id are kept even without a key, so that
	// an administrator can upload one later (internal/licenseadmin).
	m := license.NewManager(cfg.License.Key, license.TrustedKeys(), instanceID, nil)
	if cfg.License.Key == "" {
		return m
	}
	s := m.Snapshot()
	logger.Info("license", "status", string(s.Status), "plan", string(s.Plan), "reason", s.Reason, "license_id", s.LicenseID, "expires", s.Expires)
	return m
}
