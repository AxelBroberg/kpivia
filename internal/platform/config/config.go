// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package config loads Kpivia's runtime configuration from environment
// variables prefixed with KPIVIA_.
//
// Configuration is environment-only (twelve-factor) so that the same binary
// runs unchanged in containers, systemd units and development shells. Every
// setting has a secure default; Load validates the result and reports all
// problems at once.
//
// To add a setting: add a field to the relevant section struct (or a new
// section), read it in Load with the parser helpers, validate it in
// Config.Validate, and document it in the table below and in the README.
//
//	Variable                          Default           Description
//	KPIVIA_LOG_LEVEL                  info              debug, info, warn or error
//	KPIVIA_LOG_FORMAT                 json              json or text
//	KPIVIA_HTTP_ADDR                  127.0.0.1:8080    listen address (host:port)
//	KPIVIA_HTTP_READ_HEADER_TIMEOUT   5s                max time to read request headers
//	KPIVIA_HTTP_READ_TIMEOUT          30s               max time to read a full request
//	KPIVIA_HTTP_WRITE_TIMEOUT         60s               max time to write a response
//	KPIVIA_HTTP_IDLE_TIMEOUT          120s              keep-alive idle timeout
//	KPIVIA_HTTP_SHUTDOWN_TIMEOUT      20s               graceful shutdown deadline
//	KPIVIA_HTTP_MAX_HEADER_BYTES      65536             max request header size
//	KPIVIA_TLS_CERT_FILE              (unset)           PEM certificate; enables TLS with KEY_FILE
//	KPIVIA_TLS_KEY_FILE               (unset)           PEM private key
//	KPIVIA_DATABASE_URL               (unset)           PostgreSQL DSN (URL or key=value); required by serve and migrate
//	KPIVIA_DATABASE_MIGRATE_URL       (unset)           optional DSN of a separate migration role; defaults to DATABASE_URL
//	KPIVIA_DATABASE_SSLMODE           (unset)           overrides sslmode; else the DSN's, else PGSSLMODE, else verify-full
//	KPIVIA_DATABASE_MAX_CONNS         10                maximum pool size
//	KPIVIA_DATABASE_MIN_CONNS         0                 connections kept open when idle
//	KPIVIA_DATABASE_MAX_CONN_LIFETIME 1h                connections are recycled after this age
//	KPIVIA_DATABASE_MAX_CONN_IDLE_TIME 30m              idle connections are closed after this time
//	KPIVIA_DATABASE_STATEMENT_TIMEOUT 30s               server-side statement_timeout for pool connections (0 disables)
//	KPIVIA_DATABASE_CONNECT_TIMEOUT   5s                timeout of a single connection attempt
//	KPIVIA_DATABASE_STARTUP_TIMEOUT   30s               how long serve retries the initial connection (0: one attempt)
//	KPIVIA_DATABASE_AUTO_MIGRATE      false             apply pending migrations when serve starts
//	KPIVIA_TELEMETRY_TRACES_EXPORTER  none              none or otlp; otlp sends spans to OTEL_EXPORTER_OTLP_*
//	KPIVIA_TELEMETRY_METRICS_EXPORTER none              none or otlp; otlp pushes metrics to OTEL_EXPORTER_OTLP_*
//	KPIVIA_TELEMETRY_TRUST_TRACE_CONTEXT false          continue incoming W3C traceparent instead of starting a new trace
//	KPIVIA_METRICS_ADDR               (unset)           Prometheus /metrics listen address (host:port); unset disables it
//	KPIVIA_ENCRYPTION_KEYS            (unset)           key encryption keyring "id:base64key,..." (first is active); serve requires it or _FILE
//	KPIVIA_PUBLIC_URL                 (unset)           external base URL (https://bi.example.com) used in emailed links, OIDC and passkeys
//	KPIVIA_DEFAULT_LANGUAGE           (unset)           default UI language for people who have not chosen one: en, sv, de, fr, nl, nl-BE, fr-BE or de-BE; unset follows the browser
//	KPIVIA_DOCS_URL                   https://kpivia.com/docs/user-guide/  base URL of the user guide that in-app help links point to (pages are <url>/<page>, Swedish under <url>/sv/); "off" hides the help links. Only a link: the server and browser fetch nothing from it
//	KPIVIA_UPDATE_CHECK               true              once a day, ask GitHub for the latest Kpivia release and show admins a notice when a newer one exists; sends one unauthenticated GET and no instance data; false disables it (air-gapped or privacy setups)
//	KPIVIA_UPDATE_CHECK_URL           https://api.github.com/repos/AxelBroberg/kpivia/releases/latest  GitHub-compatible "latest release" endpoint, for mirrors
//	KPIVIA_OFFLINE_SNAPSHOTS         false             allow admins to enable encrypted offline snapshots per dashboard (ADR-0036); false hides the feature and nothing is stored on devices
//	KPIVIA_OFFLINE_SNAPSHOT_RETENTION 24h              how long a device may keep an offline snapshot, at most 168h (7 days)
//	KPIVIA_HTTP_TRUSTED_PROXIES       (unset)           comma-separated CIDRs whose X-Forwarded-For is trusted for the client IP
//	KPIVIA_EMBED_FRAME_ANCESTORS      (unset)           origins that may frame /embed/ routes: https://tenant.sharepoint.com, presets teams and office; unset: nothing may frame Kpivia
//	KPIVIA_EMBED_MICROSOFT_AUDIENCES  (unset)           accepted audiences of Entra ID tokens for the Microsoft 365 embed exchange (api://bi.example.com/<client-id>, <client-id>); unset disables it
//	KPIVIA_EMBED_MICROSOFT_SCOPE      access_as_user    delegated scope an Entra ID token must carry for the embed exchange
//	KPIVIA_PUBLIC_LINKS_ENABLED       false             let people with the share permission create public dashboard links; false also stops existing links
//	KPIVIA_PUBLIC_LINKS_MAX_LIFETIME  720h              longest a public link may stay valid (1h to 8760h); every link expires
//	KPIVIA_AUTH_SESSION_IDLE_TIMEOUT  30m               sign out after this much inactivity
//	KPIVIA_AUTH_SESSION_MAX_AGE       12h               sign out this long after sign-in, regardless of activity
//	KPIVIA_AUTH_COOKIE_SECURE         true              send cookies only over HTTPS (false only for local http development)
//	KPIVIA_AUTH_PASSWORD_MIN_LENGTH   12                minimum password length in characters (8 to 64)
//	KPIVIA_AUTH_HIBP                  false             check new passwords against Have I Been Pwned (k-anonymity; sends a 5-character hash prefix)
//	KPIVIA_AUTH_BREACHED_PASSWORDS_FILE (unset)         local Pwned Passwords SHA-1 file (sorted) checked offline
//	KPIVIA_AUTH_LOCKOUT_THRESHOLD     5                 failed sign-ins before an account is temporarily locked (backoff doubles)
//	KPIVIA_AUTH_TOKEN_DEFAULT_LIFETIME 2160h            lifetime of API tokens created without an expiry (90 days)
//	KPIVIA_AUTH_TOKEN_MAX_LIFETIME    8760h             longest allowed API token lifetime (365 days)
//	KPIVIA_SMTP_HOST                  (unset)           SMTP server for invites and password resets; unset disables email
//	KPIVIA_SMTP_PORT                  587               SMTP port
//	KPIVIA_SMTP_TLS                   starttls          starttls, tls (implicit, port 465) or none
//	KPIVIA_SMTP_USERNAME              (unset)           SMTP user
//	KPIVIA_SMTP_PASSWORD              (unset)           SMTP password (or _FILE)
//	KPIVIA_SMTP_PASSWORD_FILE         (unset)           file containing the SMTP password
//	KPIVIA_SMTP_FROM                  (unset)           sender address, e.g. "Kpivia <bi@example.com>"; required with SMTP_HOST
//	KPIVIA_ENCRYPTION_PROVIDERS       (unset)           JSON array of external KEK providers (vault, awskms, azurekv, gcpkms; first is active); the keyring above then only decrypts
//	KPIVIA_ENCRYPTION_KEYS_FILE       (unset)           file with one "id:base64key" per line (first is active); alternative to ENCRYPTION_KEYS
//	KPIVIA_DATA_DIR                   (unset)           directory for file-based data sources (SQLite, uploads); unset disables them
//	KPIVIA_DATASOURCE_EGRESS_ALLOW    (unset)           comma-separated CIDRs data sources may reach; unset allows all but the denied
//	KPIVIA_SECRET_STORES              (unset)           JSON array of external secret stores that data source credentials may reference as secretref:<store>:<name>[#field]
//	KPIVIA_DATASOURCE_EGRESS_DENY     (unset)           comma-separated CIDRs data sources may not reach (link-local and metadata always denied)
//	KPIVIA_DELIVERY_EGRESS_ALLOW      (unset)           comma-separated CIDRs/IPs that Slack, Teams and webhook deliveries may reach although private (loopback, private and link-local ranges are denied; metadata always)
//	KPIVIA_SSO_EGRESS_ALLOW           (unset)           comma-separated CIDRs/IPs that single sign-on (OIDC discovery, keys, tokens, SAML metadata) may reach although private, e.g. an internal Keycloak (loopback, private and link-local ranges are denied; metadata always)
//	KPIVIA_DELIVERY_MAX_ATTACHMENT_MB 10                largest report attachment (1 to 100); larger results are sent as a link
//	KPIVIA_AI_ENABLED                 false             turn on the AI query assistant; sends questions and field names (never data rows) to the provider below, and needs AI_URL and AI_MODEL
//	KPIVIA_AI_URL                     (unset)           base URL of an OpenAI-compatible API (Ollama http://ollama:11434/v1, vLLM, OpenAI https://api.openai.com/v1); plain http only for localhost and private addresses
//	KPIVIA_AI_MODEL                   (unset)           model name sent to the provider
//	KPIVIA_AI_API_KEY                 (unset)           bearer token for the provider (or KPIVIA_AI_API_KEY_FILE); unset for self-hosted models
//	KPIVIA_AI_SHARE_DATA              false             also let the assistant explain results and summarise dashboards, which sends up to 50 rows per table that the person may already see to the provider
//	KPIVIA_AI_TIMEOUT                 60s               how long to wait for the provider
//	KPIVIA_LINEAGE_BLOCK_CERTIFIED    false             refuse breaking changes to certified semantic models (saving fails with 409 until the certification is removed)
//	KPIVIA_SCHEDULE_SEND_AS_OWNER     false             allow admins to enable "send as owner" on report subscriptions (data for recipients without an account is queried with the owner's access)
//	KPIVIA_SCHEDULE_ALLOWED_EMAIL_DOMAINS (unset)       comma-separated domains that report emails may go to when the address has no Kpivia account (e.g. example.com); unset allows any address
//	KPIVIA_QUERY_CACHE_TTL            5m                how long query results are reused (0 disables the result cache; at most 24h)
//	KPIVIA_QUERY_CACHE_MEMORY_MB      256               in-memory result cache size per process (0 disables the memory tier)
//	KPIVIA_QUERY_CACHE_DIR            (unset)           directory for the Parquet result cache tier; unset disables it
//	KPIVIA_QUERY_CACHE_DISK_MB        2048              size limit of the Parquet tier
//	KPIVIA_QUERY_CACHE_MAX_ENTRY_MB   64                largest single result that is cached (1 to 1024)
//	KPIVIA_EXTRACTS_DIR               (unset)           directory for extract generation files (DuckDB); unset disables extracts
//	KPIVIA_EXTRACTS_QUOTA_MB          10240             size limit of all extract generations together
//	KPIVIA_EXTRACTS_MAX_EXTRACT_MB    2048              size limit of one extract (its serving and building generations together)
//	KPIVIA_EXTRACTS_MEMORY_LIMIT_MB   1024              DuckDB memory limit per extract build or read
//	KPIVIA_EXTRACTS_THREADS           4                 DuckDB threads per extract build or read
//	KPIVIA_EXTRACTS_MIN_FREE_MB       1024              free disk space that must remain after a refresh
//	KPIVIA_EXTRACTS_GRACE             10m               how long a retired generation stays readable before it is destroyed
//	KPIVIA_EXTRACTS_ENCRYPTION        required          required (native, OpenSSL), mbedtls (native, built-in crypto) or volume (admin accepts volume-level encryption)
//	KPIVIA_EXTRACTS_EXTENSION_DIR     (unset)           directory of bundled DuckDB extensions (httpfs); the container image sets it
//	KPIVIA_EXTRACTS_MAX_AGE           2160h             retires a generation older than this even if refreshes fail (0 = never)
//	KPIVIA_EXTRACTS_REFRESH_TIMEOUT   2h                bounds one refresh of one extract (also the source statement timeout for it)
//	KPIVIA_EXTRACTS_MAX_CONCURRENT_PER_SOURCE 1         refreshes reading one data source at the same time
//	KPIVIA_EXTRACTS_MAX_ROWS_PER_SECOND 0               throttle for reading from a source; 0 is unlimited
//	KPIVIA_EXTRACTS_MAX_SHRINK_PERCENT 50               fail a refresh whose rows dropped by more than this against the serving generation (100 disables)
//	KPIVIA_UPLOAD_MAX_MB              1024              largest file accepted for upload into an uploads data source (1 to 102400)
//	KPIVIA_UPLOAD_TIMEOUT             10m               how long a client may take to send one upload
//	KPIVIA_AUDIT_EXPORT_WEBHOOK_URL   (unset)           HTTPS URL that receives audit events as signed JSON batches
//	KPIVIA_AUDIT_EXPORT_WEBHOOK_SECRET (unset)          HMAC-SHA256 signing secret, at least 32 characters; required with the URL
//	KPIVIA_AUDIT_EXPORT_SYSLOG_ADDR   (unset)           syslog receiver: tcp+tls://host:port, tcp://host:port or udp://host:port
//	KPIVIA_AUDIT_EXPORT_OTLP          false             send audit events as OTLP logs to OTEL_EXPORTER_OTLP_{LOGS_}*
//	KPIVIA_AUDIT_EXPORT_PERSONAL      true              include actor names, client IPs and user agents in exports
//	KPIVIA_AUDIT_EXPORT_INTERVAL      5s                how often exporters poll for new audit events
//	KPIVIA_WORKSPACES_ENABLED         false             divide the instance into workspaces whose users and content are isolated by row-level security
//	KPIVIA_AUDIT_RETENTION_DAYS       365               delete audit events older than this (0 keeps them forever; minimum 30)
//	KPIVIA_AUDIT_PSEUDONYMISE_AFTER_DAYS 180            remove personal data from older audit events (0 never)
//	KPIVIA_LICENSE_KEY                (unset)           commercial license key (a signed token, verified offline; nothing is sent anywhere); unset runs Community. Set only one of this and LICENSE_FILE
//	KPIVIA_LICENSE_FILE               (unset)           file containing the license key
//	KPIVIA_ROLES                      web,worker        what this process does: web (HTTP API and UI), worker (background jobs), or both
//	KPIVIA_JOBS_MAX_WORKERS           10                background jobs this process works at once
//
// Exporter details (endpoint, protocol, headers, TLS, sampler, resource
// attributes) use the standard OTEL_* variables; see
// docs/operations/observability.md.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Prefix is prepended to every environment variable name.
const Prefix = "KPIVIA_"

// SupportedLanguages are the UI languages the web app ships (keep in sync
// with web/src/i18n/locales/registry.ts).
var SupportedLanguages = []string{"en", "sv", "de", "fr", "nl", "nl-BE", "fr-BE", "de-BE"}

// Config is the complete runtime configuration.
type Config struct {
	Log         Log
	HTTP        HTTP
	Database    Database
	Telemetry   Telemetry
	Encryption  Encryption
	AuditExport AuditExport
	// PublicURL is the externally visible base URL, without a trailing
	// slash. Empty: links in emails cannot be generated.
	PublicURL string
	// DefaultLanguage is the UI language for people who have not chosen
	// one (a value of SupportedLanguages); empty follows the browser.
	DefaultLanguage string
	// DocsURL is the base URL of the user guide that in-app help links
	// point to, without a trailing slash; empty hides the help links.
	DocsURL string
	// UpdateCheck turns the daily check for new releases on or off.
	UpdateCheck bool
	// UpdateCheckURL is the "latest release" endpoint the check reads.
	UpdateCheckURL string
	Auth           Auth
	SMTP           SMTP
	Audit          Audit
	Workspaces     Workspaces
	Roles          Roles
	Jobs           Jobs
	DataSource     DataSource
	Delivery       Delivery
	SSO            SSO
	Schedule       Schedule
	Lineage        Lineage
	Embed          Embed
	PublicLinks    PublicLinks
	QueryCache     QueryCache
	Extracts       Extracts
	Offline        Offline
	AI             AI
	License        License
}

// License holds the commercial license key (internal/platform/license). Both
// fields empty means the Community edition. The key is verified offline by
// the license package; config only carries it.
type License struct {
	// Key is the license token, read from KPIVIA_LICENSE_KEY or from the file
	// named by KPIVIA_LICENSE_FILE. It is a credential: never log it.
	Key string
}

// PublicLinks configures links that show one dashboard to anyone who holds
// them (ADR-0037). Off by default.
type PublicLinks struct {
	// Enabled lets people with the share permission create public links.
	// When false no link can be created and every existing one stops working.
	Enabled bool
	// MaxLifetime is the longest a link may stay valid; every link expires.
	MaxLifetime time.Duration
}

// Embed configures Microsoft 365 embedding (ADR-0022). Framing is set by
// HTTP.EmbedFrameAncestors.
type Embed struct {
	// MicrosoftAudiences are the token audiences (application ID URI and
	// client ID of the Entra app registration that exposes Kpivia's API)
	// accepted by the token exchange. Empty disables the exchange.
	MicrosoftAudiences []string
	// MicrosoftScope is the delegated scope an Entra token must carry.
	MicrosoftScope string
}

// AI configures the optional AI query assistant (internal/ai, ADR-0030). It
// is off by default; nothing is sent anywhere until Enabled is set.
type AI struct {
	Enabled bool
	// URL is the base URL of an OpenAI-compatible chat API.
	URL    string
	Model  string
	APIKey string
	// ShareData lets the assistant send rows of results the person may see
	// to the provider, to explain them (default off).
	ShareData bool
	// Timeout bounds one request to the provider.
	Timeout time.Duration
}

// Lineage configures lineage and impact analysis (internal/lineage).
type Lineage struct {
	// BlockCertified refuses breaking changes to certified models. Off by
	// default: changes go through and the owners of affected content are told.
	BlockCertified bool
}

// Schedule configures scheduled reports and alerts (internal/schedule).
type Schedule struct {
	// SendAsOwner permits subscriptions that query as their owner for
	// recipients without an account. Off by default.
	SendAsOwner bool
	// AllowedEmailDomains restricts email recipients that have no account
	// to these domains (lower case, no @). Empty allows any address.
	AllowedEmailDomains []string
}

// SSO configures single sign-on egress (internal/sso).
type SSO struct {
	// EgressAllow lists CIDR prefixes or IPs that identity provider traffic
	// (OIDC discovery, key sets, token and userinfo endpoints, SAML
	// metadata) may reach even though they are private, for an identity
	// provider on the internal network. Without it loopback, private and
	// link-local ranges are denied.
	EgressAllow []string
}

// Delivery configures report and alert delivery (internal/delivery).
type Delivery struct {
	// EgressAllow lists CIDR prefixes or IPs that HTTP deliveries (Slack,
	// Teams, webhooks) may reach even though they are private. Without it
	// loopback, private and link-local ranges are denied.
	EgressAllow []string
	// MaxAttachmentMB bounds one attachment.
	MaxAttachmentMB int
}

// QueryCache configures the query result cache (internal/query/cache).
type QueryCache struct {
	// TTL is how long a result is reused; 0 disables the cache.
	TTL time.Duration
	// MemoryMB bounds the in-memory tier; 0 disables it.
	MemoryMB int
	// Dir holds the Parquet tier; empty disables it.
	Dir string
	// DiskMB bounds the Parquet tier.
	DiskMB int
	// MaxEntryMB is the largest result kept.
	MaxEntryMB int
}

// Offline configures offline dashboard snapshots (ADR-0036).
type Offline struct {
	// Snapshots lets admins enable offline snapshots per dashboard.
	Snapshots bool
	// SnapshotRetention is how long a device may keep a snapshot.
	SnapshotRetention time.Duration
}

// MaxOfflineRetention is the longest a snapshot may stay on a device.
const MaxOfflineRetention = 7 * 24 * time.Hour

// Extracts configures extract storage (internal/extract/store, ADR-0010).
type Extracts struct {
	// Dir holds one DuckDB file per extract generation; empty disables
	// extracts.
	Dir string
	// QuotaMB bounds all generations together; MaxExtractMB bounds one extract
	// (serving and building generations together).
	QuotaMB, MaxExtractMB int
	// MemoryLimitMB, Threads limit each DuckDB instance that builds or reads.
	MemoryLimitMB, Threads int
	// MinFreeMB is the free disk space that must remain after a refresh.
	MinFreeMB int
	// Grace is how long a retired generation stays readable for queries that
	// still use it.
	Grace time.Duration
	// Encryption is "required" (DuckDB native encryption with OpenSSL),
	// "mbedtls" (native encryption with the built-in mbedTLS, which DuckDB
	// does not consider side-channel hardened) or "volume" (no file
	// encryption; the administrator accepts volume-level encryption and
	// erasure by deletion only).
	Encryption string
	// ExtensionDir holds the bundled DuckDB extensions (httpfs, for
	// Encryption "required"). Empty uses DuckDB's default location.
	ExtensionDir string
	// RefreshTimeout bounds one refresh of one extract.
	RefreshTimeout time.Duration
	// MaxAge retires a generation older than this; 0 disables the limit.
	MaxAge time.Duration
	// MaxConcurrentPerSource bounds simultaneous refreshes reading one data
	// source.
	MaxConcurrentPerSource int
	// MaxRowsPerSecond throttles reading from a source; 0 is unlimited.
	MaxRowsPerSecond int
	// MaxShrinkPercent fails a refresh whose row count dropped by more than
	// this much against the serving generation (a guard against a broken
	// source or filter replacing good data with a nearly empty copy); 100
	// disables the check.
	MaxShrinkPercent int
}

// Roles selects what a process does, so that API and background work can
// scale separately. Every process can enqueue jobs.
type Roles struct {
	// Web serves the HTTP API and UI; without it only /healthz and /readyz
	// are served.
	Web bool
	// Worker works background jobs.
	Worker bool
}

// String renders the roles as in KPIVIA_ROLES.
func (r Roles) String() string {
	var parts []string
	if r.Web {
		parts = append(parts, "web")
	}
	if r.Worker {
		parts = append(parts, "worker")
	}
	return strings.Join(parts, ",")
}

// ParseRoles parses a comma-separated list of roles.
func ParseRoles(s string) (Roles, error) {
	var r Roles
	for part := range strings.SplitSeq(s, ",") {
		switch strings.TrimSpace(strings.ToLower(part)) {
		case "web":
			r.Web = true
		case "worker":
			r.Worker = true
		case "":
		default:
			return Roles{}, fmt.Errorf("unknown role %q (want web, worker)", strings.TrimSpace(part))
		}
	}
	if !r.Web && !r.Worker {
		return Roles{}, errors.New("at least one of web, worker is required")
	}
	return r, nil
}

// Jobs configures background job processing (internal/platform/jobs).
type Jobs struct {
	// MaxWorkers bounds the jobs a worker process works at once.
	MaxWorkers int
}

// DataSource configures connections to customer data sources.
type DataSource struct {
	// DataDir holds files of file-based data sources; empty disables them.
	DataDir string
	// EgressAllow, when non-empty, lists the only CIDR prefixes (or IPs)
	// data sources may connect to. EgressDeny lists further forbidden ones.
	// Link-local and cloud metadata addresses are always forbidden.
	EgressAllow []string
	EgressDeny  []string
	// SecretStores is a JSON array of external secret stores (Vault KV, AWS
	// Secrets Manager, Azure Key Vault, GCP Secret Manager) from which data
	// source credentials written as secretref:<store>:<name>[#field] are read
	// at connect time; see internal/crypto/kms. It holds addresses and file
	// paths, no secrets.
	SecretStores string
	// UploadMaxMB bounds an uploaded file.
	UploadMaxMB int
	// UploadTimeout bounds how long one upload request may take to send.
	UploadTimeout time.Duration
}

// Workspaces configures optional multi-tenancy (internal/workspace).
type Workspaces struct {
	// Enabled confines each signed-in user to their workspace with row-level
	// security and allows workspaces to be managed.
	Enabled bool
}

// Audit configures retention of the audit log.
type Audit struct {
	// RetentionDays deletes older events; 0 keeps them forever.
	RetentionDays int
	// PseudonymiseAfterDays removes personal data from older events; 0
	// never does.
	PseudonymiseAfterDays int
}

// Auth configures authentication and sessions (internal/auth).
type Auth struct {
	SessionIdleTimeout    time.Duration
	SessionMaxAge         time.Duration
	CookieSecure          bool
	PasswordMinLength     int
	HIBP                  bool
	BreachedPasswordsFile string
	LockoutThreshold      int
	TokenDefaultLifetime  time.Duration
	TokenMaxLifetime      time.Duration
}

// SMTP configures outgoing email. Password is a secret: never log it.
type SMTP struct {
	Host     string
	Port     int
	TLS      string
	Username string
	Password string
	From     string
}

// Enabled reports whether email delivery is configured.
func (s SMTP) Enabled() bool { return s.Host != "" }

// LogValue implements slog.LogValuer without exposing the password.
func (s SMTP) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("host", s.Host),
		slog.Int("port", s.Port),
		slog.String("tls", s.TLS),
		slog.Bool("password_set", s.Password != ""),
	)
}

// Encryption configures the key encryption keys (KEKs) of internal/crypto.
// Keys holds key material: never log it (LogValue redacts it). The keyring
// syntax is checked by crypto.LoadKeyring, so that errors never echo keys.
type Encryption struct {
	Keys     string
	KeysFile string
	// Providers is a JSON array of external KEK providers (Vault Transit,
	// AWS KMS, Azure Key Vault, GCP KMS); see internal/crypto/kms. It holds
	// no secrets, only file paths and addresses.
	Providers string
}

// LogValue implements slog.LogValuer without exposing key material.
func (e Encryption) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("keys_set", e.Keys != ""),
		slog.String("keys_file", e.KeysFile),
		slog.Bool("providers_set", e.Providers != ""),
	)
}

// AuditExport configures forwarding of the audit log to SIEM systems. All
// sinks are off by default. WebhookURL and WebhookSecret are secrets: never
// log them (LogValue redacts them).
type AuditExport struct {
	WebhookURL    string
	WebhookSecret string
	SyslogAddr    string
	OTLP          bool
	// Personal includes personal data (actor name, client IP, user agent),
	// which SIEM correlation usually needs.
	Personal bool
	Interval time.Duration
}

// Enabled reports whether any sink is configured.
func (a AuditExport) Enabled() bool { return a.WebhookURL != "" || a.SyslogAddr != "" || a.OTLP }

// LogValue implements slog.LogValuer without exposing the webhook URL or
// secret.
func (a AuditExport) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("webhook", a.WebhookURL != ""),
		slog.Bool("syslog", a.SyslogAddr != ""),
		slog.Bool("otlp", a.OTLP),
		slog.Bool("personal", a.Personal),
		slog.Duration("interval", a.Interval),
	)
}

// Log configures structured logging.
type Log struct {
	Level  slog.Level
	Format LogFormat
}

// LogFormat selects the log encoding.
type LogFormat string

// Supported log formats.
const (
	LogFormatJSON LogFormat = "json"
	LogFormatText LogFormat = "text"
)

// HTTP configures the HTTP server.
type HTTP struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
	MaxHeaderBytes    int
	TLS               TLS
	// TrustedProxies are networks whose X-Forwarded-For header is believed
	// when determining the client IP (for audit, rate limits, sessions).
	TrustedProxies []netip.Prefix
	// EmbedFrameAncestors are the origins that may frame the embed routes
	// (/embed/...), after presets are expanded. Empty means nothing may
	// frame them. Every other route is never frameable.
	EmbedFrameAncestors []string
}

// TLS configures in-process TLS termination. When both files are empty the
// server speaks plain HTTP and TLS is expected to be terminated by a reverse
// proxy.
type TLS struct {
	CertFile string
	KeyFile  string
}

// Enabled reports whether the server terminates TLS itself.
func (t TLS) Enabled() bool { return t.CertFile != "" || t.KeyFile != "" }

// Database configures the PostgreSQL metadata store. URL and MigrateURL
// contain credentials: never log them (LogValue redacts them).
type Database struct {
	URL        string
	MigrateURL string
	// SSLMode overrides the DSN's sslmode when set; see internal/platform/database.
	SSLMode          string
	MaxConns         int
	MinConns         int
	MaxConnLifetime  time.Duration
	MaxConnIdleTime  time.Duration
	StatementTimeout time.Duration
	ConnectTimeout   time.Duration
	StartupTimeout   time.Duration
	AutoMigrate      bool
}

// LogValue implements slog.LogValuer without exposing the DSNs.
func (d Database) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("url_set", d.URL != ""),
		slog.Bool("migrate_url_set", d.MigrateURL != ""),
		slog.String("sslmode", d.SSLMode),
		slog.Int("max_conns", d.MaxConns),
		slog.Duration("statement_timeout", d.StatementTimeout),
		slog.Bool("auto_migrate", d.AutoMigrate),
	)
}

// Telemetry configures OpenTelemetry traces and metrics. Nothing leaves the
// host unless an exporter is enabled explicitly.
type Telemetry struct {
	TracesExporter  Exporter
	MetricsExporter Exporter
	// TrustTraceContext continues traces started by the caller (W3C
	// traceparent). Off by default: the server is assumed to face untrusted
	// clients, so incoming trace context is only linked, not adopted.
	TrustTraceContext bool
	// MetricsAddr is the listen address of the Prometheus /metrics endpoint.
	// Empty disables it. It is never served on the public HTTP address.
	MetricsAddr string
}

// Exporter selects where a telemetry signal is sent.
type Exporter string

// Supported exporters.
const (
	ExporterNone Exporter = "none"
	ExporterOTLP Exporter = "otlp"
)

// DefaultDocsURL is the published user guide; self-hosted or offline
// installations point KPIVIA_DOCS_URL at their own copy.
const DefaultDocsURL = "https://kpivia.com/docs/user-guide"

// DefaultUpdateCheckURL is where the update check looks for the latest release.
const DefaultUpdateCheckURL = "https://api.github.com/repos/AxelBroberg/kpivia/releases/latest"

// Default returns the configuration used when no variables are set.
func Default() Config {
	return Config{
		DocsURL:        DefaultDocsURL,
		UpdateCheck:    true,
		UpdateCheckURL: DefaultUpdateCheckURL,
		Log: Log{
			Level:  slog.LevelInfo,
			Format: LogFormatJSON,
		},
		Embed:       Embed{MicrosoftScope: "access_as_user"},
		PublicLinks: PublicLinks{MaxLifetime: 30 * 24 * time.Hour},
		HTTP: HTTP{
			// Loopback by default: exposing the server is an explicit choice.
			// Container images set KPIVIA_HTTP_ADDR=:8080.
			Addr:              "127.0.0.1:8080",
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       120 * time.Second,
			ShutdownTimeout:   20 * time.Second,
			MaxHeaderBytes:    64 << 10,
		},
		Database: Database{
			MaxConns:         10,
			MinConns:         0,
			MaxConnLifetime:  time.Hour,
			MaxConnIdleTime:  30 * time.Minute,
			StatementTimeout: 30 * time.Second,
			ConnectTimeout:   5 * time.Second,
			StartupTimeout:   30 * time.Second,
		},
		Telemetry: Telemetry{
			TracesExporter:  ExporterNone,
			MetricsExporter: ExporterNone,
		},
		AuditExport: AuditExport{
			Personal: true,
			Interval: 5 * time.Second,
		},
		Auth: Auth{
			// OWASP ASVS L2 (3.3.2): re-authenticate after 30 minutes idle or 12 hours.
			SessionIdleTimeout: 30 * time.Minute,
			SessionMaxAge:      12 * time.Hour,
			CookieSecure:       true,
			PasswordMinLength:  12,
			LockoutThreshold:   5,
			// API tokens always expire; see internal/auth.
			TokenDefaultLifetime: 90 * 24 * time.Hour,
			TokenMaxLifetime:     365 * 24 * time.Hour,
		},
		SMTP:     SMTP{Port: 587, TLS: "starttls"},
		Delivery: Delivery{MaxAttachmentMB: 10},
		QueryCache: QueryCache{
			TTL:        5 * time.Minute,
			MemoryMB:   256,
			DiskMB:     2048,
			MaxEntryMB: 64,
		},
		Offline: Offline{SnapshotRetention: 24 * time.Hour},
		AI:      AI{Timeout: 60 * time.Second},
		Extracts: Extracts{
			QuotaMB:        10240,
			MaxExtractMB:   2048,
			MemoryLimitMB:  1024,
			Threads:        4,
			MinFreeMB:      1024,
			Grace:          10 * time.Minute,
			Encryption:     "required",
			RefreshTimeout: 2 * time.Hour, MaxAge: 90 * 24 * time.Hour, MaxConcurrentPerSource: 1, MaxShrinkPercent: 50,
		},
		DataSource: DataSource{
			UploadMaxMB:   1024,
			UploadTimeout: 10 * time.Minute,
		},
		Audit: Audit{
			RetentionDays:         365,
			PseudonymiseAfterDays: 180,
		},
		Roles: Roles{Web: true, Worker: true},
		Jobs:  Jobs{MaxWorkers: 10},
	}
}

// LookupFunc looks up an environment variable, like os.LookupEnv.
type LookupFunc func(key string) (string, bool)

// FromEnv loads the configuration from the process environment.
func FromEnv() (Config, error) {
	return Load(os.LookupEnv)
}

// Load builds a Config from defaults overridden by variables returned by
// lookup, then validates it. The returned error lists every invalid setting.
func Load(lookup LookupFunc) (Config, error) {
	cfg := Default()
	p := parser{lookup: lookup}

	p.logLevel("LOG_LEVEL", &cfg.Log.Level)
	p.string("LOG_FORMAT", (*string)(&cfg.Log.Format))

	p.string("HTTP_ADDR", &cfg.HTTP.Addr)
	p.duration("HTTP_READ_HEADER_TIMEOUT", &cfg.HTTP.ReadHeaderTimeout)
	p.duration("HTTP_READ_TIMEOUT", &cfg.HTTP.ReadTimeout)
	p.duration("HTTP_WRITE_TIMEOUT", &cfg.HTTP.WriteTimeout)
	p.duration("HTTP_IDLE_TIMEOUT", &cfg.HTTP.IdleTimeout)
	p.duration("HTTP_SHUTDOWN_TIMEOUT", &cfg.HTTP.ShutdownTimeout)
	p.int("HTTP_MAX_HEADER_BYTES", &cfg.HTTP.MaxHeaderBytes)
	p.string("TLS_CERT_FILE", &cfg.HTTP.TLS.CertFile)
	p.string("TLS_KEY_FILE", &cfg.HTTP.TLS.KeyFile)

	p.string("DATABASE_URL", &cfg.Database.URL)
	p.string("DATABASE_MIGRATE_URL", &cfg.Database.MigrateURL)
	p.string("DATABASE_SSLMODE", &cfg.Database.SSLMode)
	p.int("DATABASE_MAX_CONNS", &cfg.Database.MaxConns)
	p.int("DATABASE_MIN_CONNS", &cfg.Database.MinConns)
	p.duration("DATABASE_MAX_CONN_LIFETIME", &cfg.Database.MaxConnLifetime)
	p.duration("DATABASE_MAX_CONN_IDLE_TIME", &cfg.Database.MaxConnIdleTime)
	p.duration("DATABASE_STATEMENT_TIMEOUT", &cfg.Database.StatementTimeout)
	p.duration("DATABASE_CONNECT_TIMEOUT", &cfg.Database.ConnectTimeout)
	p.duration("DATABASE_STARTUP_TIMEOUT", &cfg.Database.StartupTimeout)
	p.bool("DATABASE_AUTO_MIGRATE", &cfg.Database.AutoMigrate)
	p.string("TELEMETRY_TRACES_EXPORTER", (*string)(&cfg.Telemetry.TracesExporter))
	p.string("TELEMETRY_METRICS_EXPORTER", (*string)(&cfg.Telemetry.MetricsExporter))
	p.bool("TELEMETRY_TRUST_TRACE_CONTEXT", &cfg.Telemetry.TrustTraceContext)
	p.string("METRICS_ADDR", &cfg.Telemetry.MetricsAddr)
	p.string("PUBLIC_URL", &cfg.PublicURL)
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	p.string("DEFAULT_LANGUAGE", &cfg.DefaultLanguage)
	p.bool("OFFLINE_SNAPSHOTS", &cfg.Offline.Snapshots)
	p.duration("OFFLINE_SNAPSHOT_RETENTION", &cfg.Offline.SnapshotRetention)
	p.bool("UPDATE_CHECK", &cfg.UpdateCheck)
	p.string("UPDATE_CHECK_URL", &cfg.UpdateCheckURL)
	p.string("DOCS_URL", &cfg.DocsURL)
	cfg.DocsURL = strings.TrimRight(cfg.DocsURL, "/")
	if strings.EqualFold(cfg.DocsURL, "off") {
		cfg.DocsURL = ""
	}
	p.prefixes("HTTP_TRUSTED_PROXIES", &cfg.HTTP.TrustedProxies)
	p.list("EMBED_FRAME_ANCESTORS", &cfg.HTTP.EmbedFrameAncestors)
	cfg.HTTP.EmbedFrameAncestors = ExpandFrameAncestorPresets(cfg.HTTP.EmbedFrameAncestors)
	p.list("EMBED_MICROSOFT_AUDIENCES", &cfg.Embed.MicrosoftAudiences)
	p.string("EMBED_MICROSOFT_SCOPE", &cfg.Embed.MicrosoftScope)
	p.bool("PUBLIC_LINKS_ENABLED", &cfg.PublicLinks.Enabled)
	p.duration("PUBLIC_LINKS_MAX_LIFETIME", &cfg.PublicLinks.MaxLifetime)
	p.duration("AUTH_SESSION_IDLE_TIMEOUT", &cfg.Auth.SessionIdleTimeout)
	p.duration("AUTH_SESSION_MAX_AGE", &cfg.Auth.SessionMaxAge)
	p.bool("AUTH_COOKIE_SECURE", &cfg.Auth.CookieSecure)
	p.int("AUTH_PASSWORD_MIN_LENGTH", &cfg.Auth.PasswordMinLength)
	p.bool("AUTH_HIBP", &cfg.Auth.HIBP)
	p.string("AUTH_BREACHED_PASSWORDS_FILE", &cfg.Auth.BreachedPasswordsFile)
	p.int("AUTH_LOCKOUT_THRESHOLD", &cfg.Auth.LockoutThreshold)
	p.duration("AUTH_TOKEN_DEFAULT_LIFETIME", &cfg.Auth.TokenDefaultLifetime)
	p.duration("AUTH_TOKEN_MAX_LIFETIME", &cfg.Auth.TokenMaxLifetime)
	p.string("SMTP_HOST", &cfg.SMTP.Host)
	p.int("SMTP_PORT", &cfg.SMTP.Port)
	p.string("SMTP_TLS", &cfg.SMTP.TLS)
	p.string("SMTP_USERNAME", &cfg.SMTP.Username)
	p.secret("SMTP_PASSWORD", &cfg.SMTP.Password)
	p.string("SMTP_FROM", &cfg.SMTP.From)
	p.string("ENCRYPTION_KEYS", &cfg.Encryption.Keys)
	p.string("ENCRYPTION_KEYS_FILE", &cfg.Encryption.KeysFile)
	p.string("ENCRYPTION_PROVIDERS", &cfg.Encryption.Providers)
	p.string("DATA_DIR", &cfg.DataSource.DataDir)
	p.list("DATASOURCE_EGRESS_ALLOW", &cfg.DataSource.EgressAllow)
	p.list("DATASOURCE_EGRESS_DENY", &cfg.DataSource.EgressDeny)
	p.string("SECRET_STORES", &cfg.DataSource.SecretStores)
	p.bool("SCHEDULE_SEND_AS_OWNER", &cfg.Schedule.SendAsOwner)
	p.list("SCHEDULE_ALLOWED_EMAIL_DOMAINS", &cfg.Schedule.AllowedEmailDomains)
	for i, d := range cfg.Schedule.AllowedEmailDomains {
		cfg.Schedule.AllowedEmailDomains[i] = strings.ToLower(strings.TrimPrefix(d, "@"))
	}
	p.bool("LINEAGE_BLOCK_CERTIFIED", &cfg.Lineage.BlockCertified)
	p.bool("AI_ENABLED", &cfg.AI.Enabled)
	p.string("AI_URL", &cfg.AI.URL)
	p.string("AI_MODEL", &cfg.AI.Model)
	p.secret("AI_API_KEY", &cfg.AI.APIKey)
	p.bool("AI_SHARE_DATA", &cfg.AI.ShareData)
	p.duration("AI_TIMEOUT", &cfg.AI.Timeout)
	p.list("DELIVERY_EGRESS_ALLOW", &cfg.Delivery.EgressAllow)
	p.list("SSO_EGRESS_ALLOW", &cfg.SSO.EgressAllow)
	p.int("DELIVERY_MAX_ATTACHMENT_MB", &cfg.Delivery.MaxAttachmentMB)
	p.duration("QUERY_CACHE_TTL", &cfg.QueryCache.TTL)
	p.int("QUERY_CACHE_MEMORY_MB", &cfg.QueryCache.MemoryMB)
	p.string("QUERY_CACHE_DIR", &cfg.QueryCache.Dir)
	p.int("QUERY_CACHE_DISK_MB", &cfg.QueryCache.DiskMB)
	p.int("QUERY_CACHE_MAX_ENTRY_MB", &cfg.QueryCache.MaxEntryMB)
	p.string("EXTRACTS_DIR", &cfg.Extracts.Dir)
	p.int("EXTRACTS_QUOTA_MB", &cfg.Extracts.QuotaMB)
	p.int("EXTRACTS_MAX_EXTRACT_MB", &cfg.Extracts.MaxExtractMB)
	p.int("EXTRACTS_MEMORY_LIMIT_MB", &cfg.Extracts.MemoryLimitMB)
	p.int("EXTRACTS_THREADS", &cfg.Extracts.Threads)
	p.int("EXTRACTS_MIN_FREE_MB", &cfg.Extracts.MinFreeMB)
	p.duration("EXTRACTS_GRACE", &cfg.Extracts.Grace)
	p.string("EXTRACTS_ENCRYPTION", &cfg.Extracts.Encryption)
	p.string("EXTRACTS_EXTENSION_DIR", &cfg.Extracts.ExtensionDir)
	p.duration("EXTRACTS_REFRESH_TIMEOUT", &cfg.Extracts.RefreshTimeout)
	p.duration("EXTRACTS_MAX_AGE", &cfg.Extracts.MaxAge)
	p.int("EXTRACTS_MAX_CONCURRENT_PER_SOURCE", &cfg.Extracts.MaxConcurrentPerSource)
	p.int("EXTRACTS_MAX_ROWS_PER_SECOND", &cfg.Extracts.MaxRowsPerSecond)
	p.int("EXTRACTS_MAX_SHRINK_PERCENT", &cfg.Extracts.MaxShrinkPercent)
	p.int("UPLOAD_MAX_MB", &cfg.DataSource.UploadMaxMB)
	p.duration("UPLOAD_TIMEOUT", &cfg.DataSource.UploadTimeout)

	p.string("AUDIT_EXPORT_WEBHOOK_URL", &cfg.AuditExport.WebhookURL)
	p.string("AUDIT_EXPORT_WEBHOOK_SECRET", &cfg.AuditExport.WebhookSecret)
	p.string("AUDIT_EXPORT_SYSLOG_ADDR", &cfg.AuditExport.SyslogAddr)
	p.bool("AUDIT_EXPORT_OTLP", &cfg.AuditExport.OTLP)
	p.bool("AUDIT_EXPORT_PERSONAL", &cfg.AuditExport.Personal)
	p.duration("AUDIT_EXPORT_INTERVAL", &cfg.AuditExport.Interval)
	p.bool("WORKSPACES_ENABLED", &cfg.Workspaces.Enabled)
	p.int("AUDIT_RETENTION_DAYS", &cfg.Audit.RetentionDays)
	p.int("AUDIT_PSEUDONYMISE_AFTER_DAYS", &cfg.Audit.PseudonymiseAfterDays)
	if v, ok := p.get("ROLES"); ok {
		r, err := ParseRoles(v)
		if err != nil {
			p.fail("ROLES", err)
		} else {
			cfg.Roles = r
		}
	}
	p.int("JOBS_MAX_WORKERS", &cfg.Jobs.MaxWorkers)
	p.licenseKey(&cfg.License.Key)

	if err := errors.Join(p.err, cfg.Validate()); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

// Validate checks semantic constraints that parsing cannot express.
func (c Config) Validate() error {
	var errs []error
	add := func(name, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s%s: %s", Prefix, name, fmt.Sprintf(format, args...)))
	}

	for _, l := range []struct {
		name  string
		items []string
	}{{"DATASOURCE_EGRESS_ALLOW", c.DataSource.EgressAllow}, {"DATASOURCE_EGRESS_DENY", c.DataSource.EgressDeny}, {"DELIVERY_EGRESS_ALLOW", c.Delivery.EgressAllow}, {"SSO_EGRESS_ALLOW", c.SSO.EgressAllow}} {
		for _, item := range l.items {
			if _, err := netip.ParsePrefix(item); err == nil {
				continue
			}
			if _, err := netip.ParseAddr(item); err != nil {
				add(l.name, "%q is neither a CIDR prefix nor an IP address", item)
			}
		}
	}

	if c.Delivery.MaxAttachmentMB < 1 || c.Delivery.MaxAttachmentMB > 100 {
		add("DELIVERY_MAX_ATTACHMENT_MB", "must be between 1 and 100, got %d", c.Delivery.MaxAttachmentMB)
	}
	if c.QueryCache.TTL < 0 || c.QueryCache.TTL > 24*time.Hour {
		add("QUERY_CACHE_TTL", "must be between 0 and 24h, got %s", c.QueryCache.TTL)
	}
	if c.QueryCache.MemoryMB < 0 || c.QueryCache.MemoryMB > 1<<20 {
		add("QUERY_CACHE_MEMORY_MB", "must be between 0 and %d, got %d", 1<<20, c.QueryCache.MemoryMB)
	}
	if c.QueryCache.DiskMB < 1 || c.QueryCache.DiskMB > 1<<24 {
		add("QUERY_CACHE_DISK_MB", "must be between 1 and %d, got %d", 1<<24, c.QueryCache.DiskMB)
	}
	if c.QueryCache.MaxEntryMB < 1 || c.QueryCache.MaxEntryMB > 1024 {
		add("QUERY_CACHE_MAX_ENTRY_MB", "must be between 1 and 1024, got %d", c.QueryCache.MaxEntryMB)
	}
	if c.QueryCache.Dir != "" && !filepath.IsAbs(c.QueryCache.Dir) {
		add("QUERY_CACHE_DIR", "must be an absolute path")
	}
	if c.Extracts.Dir != "" && !filepath.IsAbs(c.Extracts.Dir) {
		add("EXTRACTS_DIR", "must be an absolute path")
	}
	if c.AI.Enabled {
		// The URL's scheme and host rules are checked by internal/ai when the
		// provider is created, which stops the server from starting.
		if c.AI.URL == "" {
			add("AI_URL", "is required when AI_ENABLED is true")
		}
		if c.AI.Model == "" {
			add("AI_MODEL", "is required when AI_ENABLED is true")
		}
		if c.AI.Timeout < time.Second || c.AI.Timeout > 10*time.Minute {
			add("AI_TIMEOUT", "must be between 1s and 10m, got %s", c.AI.Timeout)
		}
	}
	if c.Extracts.QuotaMB < 1 || c.Extracts.QuotaMB > 1<<24 {
		add("EXTRACTS_QUOTA_MB", "must be between 1 and %d, got %d", 1<<24, c.Extracts.QuotaMB)
	}
	if c.Extracts.MaxExtractMB < 1 || c.Extracts.MaxExtractMB > c.Extracts.QuotaMB {
		add("EXTRACTS_MAX_EXTRACT_MB", "must be between 1 and EXTRACTS_QUOTA_MB, got %d", c.Extracts.MaxExtractMB)
	}
	if c.Extracts.MemoryLimitMB < 64 || c.Extracts.MemoryLimitMB > 1<<20 {
		add("EXTRACTS_MEMORY_LIMIT_MB", "must be between 64 and %d, got %d", 1<<20, c.Extracts.MemoryLimitMB)
	}
	if c.Extracts.Threads < 1 || c.Extracts.Threads > 256 {
		add("EXTRACTS_THREADS", "must be between 1 and 256, got %d", c.Extracts.Threads)
	}
	if c.Extracts.MinFreeMB < 0 || c.Extracts.MinFreeMB > 1<<24 {
		add("EXTRACTS_MIN_FREE_MB", "must be between 0 and %d, got %d", 1<<24, c.Extracts.MinFreeMB)
	}
	if c.Extracts.Grace < 0 || c.Extracts.Grace > 24*time.Hour {
		add("EXTRACTS_GRACE", "must be between 0 and 24h, got %s", c.Extracts.Grace)
	}
	if c.Extracts.ExtensionDir != "" && !filepath.IsAbs(c.Extracts.ExtensionDir) {
		add("EXTRACTS_EXTENSION_DIR", "must be an absolute path")
	}
	if c.Extracts.MaxAge < 0 || (c.Extracts.MaxAge > 0 && c.Extracts.MaxAge < time.Hour) {
		add("EXTRACTS_MAX_AGE", "must be 0 or at least 1h, got %s", c.Extracts.MaxAge)
	}
	if c.Extracts.RefreshTimeout < time.Minute || c.Extracts.RefreshTimeout > 24*time.Hour {
		add("EXTRACTS_REFRESH_TIMEOUT", "must be between 1m and 24h, got %s", c.Extracts.RefreshTimeout)
	}
	if c.Extracts.MaxConcurrentPerSource < 1 || c.Extracts.MaxConcurrentPerSource > 16 {
		add("EXTRACTS_MAX_CONCURRENT_PER_SOURCE", "must be between 1 and 16, got %d", c.Extracts.MaxConcurrentPerSource)
	}
	if c.Extracts.MaxRowsPerSecond < 0 {
		add("EXTRACTS_MAX_ROWS_PER_SECOND", "must not be negative, got %d", c.Extracts.MaxRowsPerSecond)
	}
	if c.Extracts.MaxShrinkPercent < 0 || c.Extracts.MaxShrinkPercent > 100 {
		add("EXTRACTS_MAX_SHRINK_PERCENT", "must be between 0 and 100, got %d", c.Extracts.MaxShrinkPercent)
	}
	switch c.Extracts.Encryption {
	case "required", "mbedtls", "volume":
	default:
		add("EXTRACTS_ENCRYPTION", "must be required, mbedtls or volume, got %q", c.Extracts.Encryption)
	}
	if c.DataSource.UploadMaxMB < 1 || c.DataSource.UploadMaxMB > 102400 {
		add("UPLOAD_MAX_MB", "must be between 1 and 102400, got %d", c.DataSource.UploadMaxMB)
	}
	if c.DataSource.UploadTimeout < time.Second || c.DataSource.UploadTimeout > 24*time.Hour {
		add("UPLOAD_TIMEOUT", "must be between 1s and 24h, got %s", c.DataSource.UploadTimeout)
	}

	switch c.Log.Format {
	case LogFormatJSON, LogFormatText:
	default:
		add("LOG_FORMAT", "must be %q or %q, got %q", LogFormatJSON, LogFormatText, c.Log.Format)
	}

	if err := validateAddr(c.HTTP.Addr); err != nil {
		add("HTTP_ADDR", "%v", err)
	}

	positive := []struct {
		name string
		d    time.Duration
	}{
		{"HTTP_READ_HEADER_TIMEOUT", c.HTTP.ReadHeaderTimeout},
		{"HTTP_READ_TIMEOUT", c.HTTP.ReadTimeout},
		{"HTTP_WRITE_TIMEOUT", c.HTTP.WriteTimeout},
		{"HTTP_IDLE_TIMEOUT", c.HTTP.IdleTimeout},
		{"HTTP_SHUTDOWN_TIMEOUT", c.HTTP.ShutdownTimeout},
	}
	for _, t := range positive {
		if t.d <= 0 {
			add(t.name, "must be positive, got %s", t.d)
		}
	}
	if c.HTTP.ReadTimeout > 0 && c.HTTP.ReadHeaderTimeout > c.HTTP.ReadTimeout {
		add("HTTP_READ_HEADER_TIMEOUT", "must not exceed HTTP_READ_TIMEOUT")
	}
	if c.Jobs.MaxWorkers < 1 || c.Jobs.MaxWorkers > 1000 {
		add("JOBS_MAX_WORKERS", "must be between 1 and 1000, got %d", c.Jobs.MaxWorkers)
	}
	if !c.Roles.Web && !c.Roles.Worker {
		add("ROLES", "at least one of web, worker is required")
	}
	if c.HTTP.MaxHeaderBytes < 4<<10 || c.HTTP.MaxHeaderBytes > 1<<20 {
		add("HTTP_MAX_HEADER_BYTES", "must be between 4096 and 1048576, got %d", c.HTTP.MaxHeaderBytes)
	}

	if tls := c.HTTP.TLS; tls.Enabled() {
		if tls.CertFile == "" || tls.KeyFile == "" {
			add("TLS_CERT_FILE", "TLS_CERT_FILE and TLS_KEY_FILE must be set together")
		}
		for _, f := range []struct{ name, path string }{
			{"TLS_CERT_FILE", tls.CertFile},
			{"TLS_KEY_FILE", tls.KeyFile},
		} {
			if f.path == "" {
				continue
			}
			if _, err := os.Stat(f.path); err != nil {
				add(f.name, "cannot read file: %v", err)
			}
		}
	}

	for _, e := range []struct {
		name string
		v    Exporter
	}{
		{"TELEMETRY_TRACES_EXPORTER", c.Telemetry.TracesExporter},
		{"TELEMETRY_METRICS_EXPORTER", c.Telemetry.MetricsExporter},
	} {
		switch e.v {
		case ExporterNone, ExporterOTLP:
		default:
			add(e.name, "must be %q or %q, got %q", ExporterNone, ExporterOTLP, e.v)
		}
	}
	if addr := c.Telemetry.MetricsAddr; addr != "" {
		if err := validateAddr(addr); err != nil {
			add("METRICS_ADDR", "%v", err)
		} else if addr == c.HTTP.Addr {
			add("METRICS_ADDR", "must differ from HTTP_ADDR: metrics are not served on the public port")
		}
	}

	if l := c.DefaultLanguage; l != "" && !slices.Contains(SupportedLanguages, l) {
		add("DEFAULT_LANGUAGE", "must be one of %s, got %q", strings.Join(SupportedLanguages, ", "), l)
	}
	if d := c.DocsURL; d != "" {
		if u, err := url.Parse(d); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			add("DOCS_URL", "must be an http(s) URL without credentials, query or fragment, or \"off\"")
		}
	}
	if r := c.Offline.SnapshotRetention; r < time.Minute || r > MaxOfflineRetention {
		add("OFFLINE_SNAPSHOT_RETENTION", "must be between 1m and 168h")
	}
	if d := c.UpdateCheckURL; d != "" {
		if u, err := url.Parse(d); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			add("UPDATE_CHECK_URL", "must be an https URL without credentials, query or fragment")
		}
	}
	if err := CheckFrameAncestors(c.HTTP.EmbedFrameAncestors); err != nil {
		add("EMBED_FRAME_ANCESTORS", "%v", err)
	}
	if l := c.PublicLinks.MaxLifetime; l < time.Hour || l > 365*24*time.Hour {
		add("PUBLIC_LINKS_MAX_LIFETIME", "must be between 1h and 8760h, got %s", l)
	}
	if len(c.Embed.MicrosoftAudiences) > 10 {
		add("EMBED_MICROSOFT_AUDIENCES", "at most 10 audiences")
	}
	for _, a := range c.Embed.MicrosoftAudiences {
		if a == "" || len(a) > 256 || strings.ContainsAny(a, " \t\r\n\"'") {
			add("EMBED_MICROSOFT_AUDIENCES", "invalid audience %q: use the application ID URI (api://bi.example.com/<client-id>) or the client ID", a)
		}
	}
	if sc := c.Embed.MicrosoftScope; sc == "" || len(sc) > 100 || strings.ContainsAny(sc, " \t\r\n,\"'") {
		add("EMBED_MICROSOFT_SCOPE", "must be one scope name without spaces, such as access_as_user")
	}
	if len(c.Embed.MicrosoftAudiences) > 0 && len(c.HTTP.EmbedFrameAncestors) == 0 {
		add("EMBED_MICROSOFT_AUDIENCES", "needs EMBED_FRAME_ANCESTORS: without allowed hosts nothing can use the embed exchange")
	}
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		switch {
		case err != nil:
			add("PUBLIC_URL", "invalid URL")
		case u.Scheme != "https" && u.Scheme != "http", u.Host == "", u.User != nil, u.RawQuery != "", u.Fragment != "":
			add("PUBLIC_URL", "must be an http(s) URL without credentials, query or fragment, like https://bi.example.com")
		case u.Scheme == "http" && c.Auth.CookieSecure && !isLoopback(u.Hostname()):
			add("PUBLIC_URL", "uses http while AUTH_COOKIE_SECURE is true: browsers would drop the session cookie; use https")
		}
	}
	if a := c.Auth; a.SessionIdleTimeout <= 0 || a.SessionMaxAge <= 0 || a.SessionIdleTimeout > a.SessionMaxAge {
		add("AUTH_SESSION_IDLE_TIMEOUT", "idle timeout and max age must be positive, and idle timeout must not exceed max age")
	}
	if n := c.Auth.PasswordMinLength; n < 8 || n > 64 {
		add("AUTH_PASSWORD_MIN_LENGTH", "must be between 8 and 64, got %d", n)
	}
	if n := c.Auth.LockoutThreshold; n < 3 || n > 100 {
		add("AUTH_LOCKOUT_THRESHOLD", "must be between 3 and 100, got %d", n)
	}
	if a := c.Auth; a.TokenMaxLifetime < time.Hour || a.TokenDefaultLifetime < time.Hour || a.TokenDefaultLifetime > a.TokenMaxLifetime {
		add("AUTH_TOKEN_DEFAULT_LIFETIME", "API token lifetimes must be at least 1h, and the default must not exceed KPIVIA_AUTH_TOKEN_MAX_LIFETIME")
	}
	if c.SMTP.Enabled() {
		switch c.SMTP.TLS {
		case "starttls", "tls", "none":
		default:
			add("SMTP_TLS", "must be starttls, tls or none, got %q", c.SMTP.TLS)
		}
		if c.SMTP.Port < 1 || c.SMTP.Port > 65535 {
			add("SMTP_PORT", "invalid port %d", c.SMTP.Port)
		}
		if c.SMTP.From == "" {
			add("SMTP_FROM", "is required when SMTP_HOST is set")
		} else if _, err := mail.ParseAddress(c.SMTP.From); err != nil {
			add("SMTP_FROM", "invalid address")
		}
	}

	if c.Encryption.Keys != "" && c.Encryption.KeysFile != "" {
		add("ENCRYPTION_KEYS", "set only one of ENCRYPTION_KEYS and ENCRYPTION_KEYS_FILE")
	}

	errs = append(errs, c.Database.validate(), c.AuditExport.validate(), c.Audit.validate())
	return errors.Join(errs...)
}

// validate checks the database section. The URL itself is not required here
// (commands that need the database check for it) and is only syntax-checked
// by the database package, so that errors never echo credentials.
func (d Database) validate() error {
	var errs []error
	add := func(name, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s%s: %s", Prefix, name, fmt.Sprintf(format, args...)))
	}
	switch d.SSLMode {
	case "", "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		add("DATABASE_SSLMODE", "must be one of disable, allow, prefer, require, verify-ca or verify-full, got %q", d.SSLMode)
	}
	if d.MaxConns < 1 || d.MaxConns > 1000 {
		add("DATABASE_MAX_CONNS", "must be between 1 and 1000, got %d", d.MaxConns)
	}
	if d.MinConns < 0 || d.MinConns > d.MaxConns {
		add("DATABASE_MIN_CONNS", "must be between 0 and DATABASE_MAX_CONNS, got %d", d.MinConns)
	}
	for _, t := range []struct {
		name string
		d    time.Duration
	}{
		{"DATABASE_MAX_CONN_LIFETIME", d.MaxConnLifetime},
		{"DATABASE_MAX_CONN_IDLE_TIME", d.MaxConnIdleTime},
		{"DATABASE_CONNECT_TIMEOUT", d.ConnectTimeout},
	} {
		if t.d <= 0 {
			add(t.name, "must be positive, got %s", t.d)
		}
	}
	for _, t := range []struct {
		name string
		d    time.Duration
	}{
		{"DATABASE_STATEMENT_TIMEOUT", d.StatementTimeout},
		{"DATABASE_STARTUP_TIMEOUT", d.StartupTimeout},
	} {
		if t.d < 0 {
			add(t.name, "must not be negative, got %s", t.d)
		}
	}
	return errors.Join(errs...)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// validateAddr checks that addr is a host:port listen address.
func validateAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("must be host:port: %w", err)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		return fmt.Errorf("invalid port %q", port)
	}
	return nil
}

// parser reads prefixed variables and accumulates parse errors.
type parser struct {
	lookup LookupFunc
	err    error
}

func (p *parser) get(name string) (string, bool) {
	v, ok := p.lookup(Prefix + name)
	if !ok {
		return "", false
	}
	v = strings.TrimSpace(v)
	return v, v != ""
}

func (p *parser) fail(name string, err error) {
	p.err = errors.Join(p.err, fmt.Errorf("%s%s: %w", Prefix, name, err))
}

func (p *parser) string(name string, dst *string) {
	if v, ok := p.get(name); ok {
		*dst = v
	}
}

// list parses a comma-separated list, dropping empty items.
func (p *parser) list(name string, dst *[]string) {
	v, ok := p.get(name)
	if !ok {
		return
	}
	var out []string
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	*dst = out
}

// secret reads NAME, or the contents of the file named by NAME_FILE (one
// trailing newline removed). Setting both is an error. Values are never
// included in errors.
func (p *parser) secret(name string, dst *string) {
	v, ok := p.get(name)
	path, fok := p.get(name + "_FILE")
	switch {
	case ok && fok:
		p.fail(name, errors.New("set only one of "+Prefix+name+" and "+Prefix+name+"_FILE"))
	case ok:
		*dst = v
	case fok:
		b, err := os.ReadFile(path) //nolint:gosec // operator-supplied path
		if err != nil {
			p.fail(name+"_FILE", fmt.Errorf("cannot read file: %w", err))
			return
		}
		*dst = strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	}
}

// licenseKey reads KPIVIA_LICENSE_KEY or the file named by KPIVIA_LICENSE_FILE
// (not LICENSE_KEY_FILE, to match the documented name).
func (p *parser) licenseKey(dst *string) {
	v, ok := p.get("LICENSE_KEY")
	path, fok := p.get("LICENSE_FILE")
	switch {
	case ok && fok:
		p.fail("LICENSE_KEY", errors.New("set only one of "+Prefix+"LICENSE_KEY and "+Prefix+"LICENSE_FILE"))
	case ok:
		*dst = strings.TrimSpace(v)
	case fok:
		b, err := os.ReadFile(path) //nolint:gosec // operator-supplied path
		if err != nil {
			p.fail("LICENSE_FILE", fmt.Errorf("cannot read file: %w", err))
			return
		}
		*dst = strings.TrimSpace(string(b))
	}
}

// prefixes reads a comma-separated list of CIDRs or single IP addresses.
func (p *parser) prefixes(name string, dst *[]netip.Prefix) {
	v, ok := p.get(name)
	if !ok {
		return
	}
	var out []netip.Prefix
	for _, f := range strings.Split(v, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if pfx, err := netip.ParsePrefix(f); err == nil {
			out = append(out, pfx.Masked())
			continue
		}
		ip, err := netip.ParseAddr(f)
		if err != nil {
			p.fail(name, fmt.Errorf("invalid CIDR or IP %q", f))
			return
		}
		out = append(out, netip.PrefixFrom(ip, ip.BitLen()))
	}
	*dst = out
}

func (p *parser) duration(name string, dst *time.Duration) {
	v, ok := p.get(name)
	if !ok {
		return
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		p.fail(name, fmt.Errorf("invalid duration %q (use Go syntax such as 30s or 2m)", v))
		return
	}
	*dst = d
}

func (p *parser) int(name string, dst *int) {
	v, ok := p.get(name)
	if !ok {
		return
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		p.fail(name, fmt.Errorf("invalid integer %q", v))
		return
	}
	*dst = n
}

func (p *parser) bool(name string, dst *bool) {
	v, ok := p.get(name)
	if !ok {
		return
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		p.fail(name, fmt.Errorf("invalid boolean %q (use true or false)", v))
		return
	}
	*dst = b
}

func (p *parser) logLevel(name string, dst *slog.Level) {
	v, ok := p.get(name)
	if !ok {
		return
	}
	var l slog.Level
	if err := l.UnmarshalText([]byte(v)); err != nil {
		p.fail(name, fmt.Errorf("invalid level %q (use debug, info, warn or error)", v))
		return
	}
	*dst = l
}

// validate checks the audit export section. The sinks re-check their
// addresses when they are created; errors never echo the webhook URL.
func (a AuditExport) validate() error {
	var errs []error
	add := func(name, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s%s: %s", Prefix, name, fmt.Sprintf(format, args...)))
	}
	if a.WebhookURL != "" {
		if !strings.HasPrefix(a.WebhookURL, "https://") && !strings.HasPrefix(a.WebhookURL, "http://") {
			add("AUDIT_EXPORT_WEBHOOK_URL", "must be an https URL")
		}
		if len(a.WebhookSecret) < 32 {
			add("AUDIT_EXPORT_WEBHOOK_SECRET", "must be set to at least 32 characters when AUDIT_EXPORT_WEBHOOK_URL is set")
		}
	}
	if a.SyslogAddr != "" {
		ok := false
		for _, scheme := range []string{"tcp+tls://", "tls://", "tcp://", "udp://"} {
			ok = ok || strings.HasPrefix(a.SyslogAddr, scheme)
		}
		if !ok {
			add("AUDIT_EXPORT_SYSLOG_ADDR", "must start with tcp+tls://, tcp:// or udp://")
		}
	}
	if a.Interval < 100*time.Millisecond || a.Interval > time.Hour {
		add("AUDIT_EXPORT_INTERVAL", "must be between 100ms and 1h, got %s", a.Interval)
	}
	return errors.Join(errs...)
}

// validate checks the audit retention settings.
func (a Audit) validate() error {
	var errs []error
	if a.RetentionDays != 0 && (a.RetentionDays < 30 || a.RetentionDays > 36500) {
		errs = append(errs, fmt.Errorf("%sAUDIT_RETENTION_DAYS: must be 0 (keep forever) or between 30 and 36500, got %d", Prefix, a.RetentionDays))
	}
	if a.PseudonymiseAfterDays < 0 || a.PseudonymiseAfterDays > 36500 {
		errs = append(errs, fmt.Errorf("%sAUDIT_PSEUDONYMISE_AFTER_DAYS: must be between 0 (never) and 36500, got %d", Prefix, a.PseudonymiseAfterDays))
	}
	return errors.Join(errs...)
}
