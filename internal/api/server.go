// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package api implements the HTTP API described by api/openapi.yaml.
//
// The spec is the source of truth: add or change an operation there, run
// `make generate`, then implement the new method of gen.StrictServerInterface
// on Server in a file named after the operation's tag (health.go, meta.go,
// ...). Handlers stay thin: they translate between generated types and the
// domain packages under internal/.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/ai"
	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/authz"
	"github.com/AxelBroberg/kpivia/internal/branding"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/dataapp"
	"github.com/AxelBroberg/kpivia/internal/datasource/catalog"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources"
	"github.com/AxelBroberg/kpivia/internal/datasource/uploads"
	"github.com/AxelBroberg/kpivia/internal/extract"
	"github.com/AxelBroberg/kpivia/internal/extract/route"
	"github.com/AxelBroberg/kpivia/internal/governance"
	"github.com/AxelBroberg/kpivia/internal/input"
	"github.com/AxelBroberg/kpivia/internal/licenseadmin"
	"github.com/AxelBroberg/kpivia/internal/platform/health"
	"github.com/AxelBroberg/kpivia/internal/platform/jobs"
	"github.com/AxelBroberg/kpivia/internal/platform/license"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/platform/mail"
	"github.com/AxelBroberg/kpivia/internal/platform/problem"
	"github.com/AxelBroberg/kpivia/internal/platform/updatecheck"
	"github.com/AxelBroberg/kpivia/internal/privacy"
	"github.com/AxelBroberg/kpivia/internal/query"
	"github.com/AxelBroberg/kpivia/internal/schedule"
	"github.com/AxelBroberg/kpivia/internal/scim"
	"github.com/AxelBroberg/kpivia/internal/seats"
	"github.com/AxelBroberg/kpivia/internal/semantic/store"
	"github.com/AxelBroberg/kpivia/internal/sharing"
	"github.com/AxelBroberg/kpivia/internal/sso"
	"github.com/AxelBroberg/kpivia/internal/workspace"
)

// Deps are the collaborators the API handlers need.
type Deps struct {
	// DefaultLanguage is the instance's default UI language, shown to the
	// web app before sign-in; empty follows the browser.
	DefaultLanguage string
	// DocsURL is the base URL of the user guide for in-app help links;
	// empty hides them.
	DocsURL string
	// Updates reports whether a newer release exists; nil when the check is
	// unavailable.
	Updates *updatecheck.Checker
	// Mailer sends email; nil when SMTP is not configured.
	Mailer mail.Sender
	// Jobs is the background job client; nil without a database.
	Jobs *jobs.Client
	// Roles describes what this process does, such as "web,worker".
	Roles string
	// OfflineSnapshots is the instance switch for encrypted offline dashboard
	// snapshots (ADR-0036); OfflineRetention is how long a device keeps one.
	OfflineSnapshots bool
	OfflineRetention time.Duration
	// UpdateCheck is true when the daily release check is on.
	UpdateCheck bool
	// PublicURLSet is true when KPIVIA_PUBLIC_URL is configured.
	PublicURLSet bool
	// Settings are the non-secret settings shown in the diagnostics bundle.
	Settings map[string]string
	// Schedule manages report subscriptions and delivery channels; nil
	// without a database or encryption keys.
	Schedule *schedule.Service
	// AI is the optional query assistant; nil when it is disabled.
	AI *ai.Assistant
	// Extracts manages extract definitions; nil without a database.
	Extracts *extract.Service
	// Input manages governed input tables and their rows; nil without a
	// database.
	Input *input.Service
	// DataApp runs approval requests and webhooks of data apps; nil without
	// a database.
	DataApp *dataapp.Service
	// ExtractRouter answers semantic queries from extracts when a data
	// source or model is in extract or auto mode; nil runs everything live.
	ExtractRouter *route.Router
	Logger        *slog.Logger
	Readiness     *health.Registry
	// DataSources manages data sources; nil when the server runs without a
	// metadata database (data source operations then return 503).
	DataSources *sources.Service
	// Catalog keeps the data source catalogue; nil without a database.
	Catalog *catalog.Service
	// Uploads loads files into uploads data sources; nil without a database.
	Uploads *uploads.Service
	// UploadTimeout bounds how long an upload may take to arrive.
	UploadTimeout time.Duration
	// Queries runs SQL against data sources; nil without a database.
	Queries *query.Engine
	// Principal identifies the caller of a query; defaults to anonymous.
	Principal func(ctx context.Context) query.Principal
	// License holds the verified license key; nil runs as Community.
	License *license.Manager
	// LicenseAdmin uploads and replaces the license key; nil disables the admin license endpoints.
	LicenseAdmin *licenseadmin.Service
	// Seats meters the seats the license covers; nil disables the seat endpoints.
	Seats *seats.Service
	// Authz checks the permission every operation declares; nil denies
	// everything except public operations.
	Authz authz.Checker
	// Auth handles sign-in, sessions and users; nil disables those operations.
	Auth *auth.Service
	// Cookies configures the session cookie.
	Cookies auth.Cookies
	// AuthzService manages roles and groups; nil without a database.
	AuthzService *authz.Service
	// Content manages collections and saved questions; nil without a
	// database (those operations then return 503).
	Content *content.Service
	// Sharing manages public dashboard links; nil without a database.
	Sharing *sharing.Service
	// Privacy supports GDPR requests; nil without a database.
	Privacy *privacy.Service
	// Governance computes usage and access review reports; nil without a
	// database.
	Governance *governance.Service
	// Branding holds the white-label settings; nil without a database.
	Branding *branding.Service
	// Audit records security-relevant actions of handlers that have no
	// service of their own; nil without a database.
	Audit audit.Recorder
	// AuditDB reads the audit log; nil without a database.
	AuditDB *pgxpool.Pool
	// SSO manages OIDC identity providers and signs people in with them; nil
	// disables single sign-on.
	SSO *sso.Service
	// SCIM administers SCIM provisioning; nil without a database.
	SCIM *scim.Service
	// Workspaces manages workspaces; nil without a database.
	Workspaces *workspace.Service
	// Semantic stores semantic models and data policies; nil disables
	// those operations.
	Semantic *store.Store
	// LineageBlockCertified refuses breaking changes to certified models
	// (KPIVIA_LINEAGE_BLOCK_CERTIFIED).
	LineageBlockCertified bool
	// EmbedHostOrigins are the origins that may frame the embed routes
	// (KPIVIA_EMBED_FRAME_ANCESTORS). Without any, embedding is off.
	EmbedHostOrigins []string
}

// Server implements gen.StrictServerInterface.
type Server struct {
	deps           Deps
	directoryLimit directoryLimiter
	// aiLimit bounds questions per person (same bucket as the directory).
	aiLimit directoryLimiter
}

var _ gen.StrictServerInterface = (*Server)(nil)

// NewServer returns the API implementation.
func NewServer(deps Deps) *Server {
	return &Server{deps: deps}
}

// Register mounts every operation of the spec on mux, plus a catch-all for
// unknown /api/ paths that returns a problem+json 404 instead of the SPA.
func Register(mux *http.ServeMux, s *Server) {
	strict := gen.NewStrictHandlerWithOptions(s, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  requestError,
		ResponseErrorHandlerFunc: responseError,
	})
	gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: requestError,
		Middlewares:      []gen.MiddlewareFunc{authorize(s.deps.Authz, s.deps.License), uploadDeadline(s.deps.UploadTimeout)},
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		problem.Error(w, r, http.StatusNotFound, "No API operation matches this path.")
	})
}

// requestError handles malformed requests (bad parameters or bodies). The
// error text is generated from the spec and is safe to return.
func requestError(w http.ResponseWriter, r *http.Request, err error) {
	problem.Error(w, r, http.StatusBadRequest, err.Error())
}

// responseError handles errors returned by handlers. Authorisation errors
// become 401 or 403; other details are logged, not returned, so that
// internal information does not leak to clients.
func responseError(w http.ResponseWriter, r *http.Request, err error) {
	if p, ok := authProblem(err); ok {
		writeAuthProblem(w, r, p)
		return
	}
	if p, ok := licenseProblem(err); ok {
		problem.Write(w, r, p)
		return
	}
	if p, ok := ssoProblem(err); ok {
		problem.Write(w, r, p)
		return
	}
	if p, ok := scimProblem(err); ok {
		problem.Write(w, r, p)
		return
	}
	if p, ok := semanticProblem(err); ok {
		problem.Write(w, r, p)
		return
	}
	switch {
	case errors.Is(err, authz.ErrUnauthenticated):
		problem.Error(w, r, http.StatusUnauthorized, "Sign in to use this operation.")
		return
	case errors.Is(err, authz.ErrInsufficientPrivilege):
		d := problem.New(http.StatusForbidden, "This account, group or role holds permissions that you do not hold. Only an administrator, or someone who holds all of them, can change it.")
		d.Code = "insufficient_privilege"
		problem.Write(w, r, d)
		return
	case errors.Is(err, authz.ErrDenied):
		problem.Error(w, r, http.StatusForbidden, "You do not have permission for this operation.")
		return
	// Domain errors carry messages written for clients (no internals).
	case errors.Is(err, authz.ErrInvalid), errors.Is(err, errMissingBody):
		problem.Error(w, r, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, authz.ErrNotFound):
		problem.Error(w, r, http.StatusNotFound, err.Error())
		return
	case errors.Is(err, authz.ErrConflict), errors.Is(err, authz.ErrLastAdmin):
		problem.Error(w, r, http.StatusConflict, err.Error())
		return
	case errors.Is(err, seats.ErrNoLicense):
		problem.Error(w, r, http.StatusConflict, "There is no license key, so there is nothing to report.")
		return
	case errors.Is(err, errUnavailable):
		problem.Error(w, r, http.StatusServiceUnavailable, "This feature needs the metadata database.")
		return
	}
	if he, ok := asHTTPError(err); ok {
		problem.Error(w, r, he.status, he.detail)
		return
	}
	logging.FromContext(r.Context()).ErrorContext(r.Context(), "api handler failed", slog.Any("error", err))
	problem.Error(w, r, http.StatusInternalServerError, "")
}
