// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package sources manages the data sources configured in Kpivia: it stores
// their settings in the metadata database with secrets envelope-encrypted
// (internal/crypto), validates them against the connector registry, tests
// connections, audits every change and keeps one open, limit-enforcing
// datasource.Source per data source for the query engine.
package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/datasource"
	"github.com/AxelBroberg/kpivia/internal/datasource/sources/queries"
)

// Errors returned by the service.
var (
	ErrNotFound = errors.New("data source not found")
	// ErrConflict: the name is taken, or the data source changed since the
	// version the caller read.
	ErrConflict = errors.New("data source conflict")
	// ErrInvalid wraps validation errors safe to show to the caller.
	ErrInvalid = errors.New("invalid data source")
)

// Cipher encrypts secrets at rest; *crypto.Service implements it.
type Cipher interface {
	Encrypt(ctx context.Context, plaintext, aad []byte) ([]byte, error)
	Decrypt(ctx context.Context, ciphertext, aad []byte) ([]byte, error)
}

// SecretResolver reads credentials from external secret stores. A credential
// whose text starts with "secretref:" is a reference that is resolved each time
// Kpivia connects; the stored value is only the reference. *kms.SecretStores
// implements it.
type SecretResolver interface {
	Resolve(ctx context.Context, ref string) (string, error)
}

// secretRefPrefix starts a reference (see SecretResolver).
const secretRefPrefix = "secretref:"

// txRecorder is implemented by audit.Store, so changes and their audit
// events commit together.
type txRecorder interface {
	RecordTx(ctx context.Context, tx pgx.Tx, e audit.Event) error
}

// Deps are the service's collaborators.
type Deps struct {
	DB       *pgxpool.Pool
	Registry *datasource.Registry
	Cipher   Cipher
	// Secrets resolves secret references; nil means references are refused.
	Secrets SecretResolver
	Audit   audit.Recorder
	// Actor identifies who performs a change; defaults to anonymous until
	// the identity module supplies the current user.
	Actor func(ctx context.Context) audit.Actor
	// Open configures connections (egress policy, data directory).
	Open   datasource.OpenOptions
	Logger *slog.Logger
}

// Service manages data sources. It is safe for concurrent use.
type Service struct {
	deps  Deps
	q     *queries.Queries
	pools *pools
}

// New returns a service. Call Close on shutdown to close open connections.
func New(deps Deps) *Service {
	if deps.Actor == nil {
		deps.Actor = func(context.Context) audit.Actor { return audit.Actor{Type: audit.ActorAnonymous} }
	}
	if deps.Audit == nil {
		deps.Audit = audit.Nop{}
	}
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	s := &Service{deps: deps, q: queries.New(deps.DB)}
	s.pools = newPools(s.openStored)
	return s
}

// Close closes every open connection pool.
func (s *Service) Close() error { return s.pools.closeAll() }

// Source is a stored data source as shown to users: secrets are reduced to
// flags saying whether they are set.
type Source struct {
	ID          uuid.UUID
	Name        string
	Description string
	Kind        datasource.Kind
	Host        string
	Port        int
	Database    string
	Username    string
	HasPassword bool
	TLS         TLS
	// Options holds non-secret connector options; SecretOptions lists the
	// keys of secret options that are set.
	Options       map[string]string
	SecretOptions []string
	SSH           *SSH
	Limits        datasource.Limits
	Version       int
	CreatedBy     string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// TLS settings without the client key.
type TLS struct {
	Mode          datasource.TLSMode
	ServerName    string
	CACertPEM     string
	ClientCertPEM string
	HasClientKey  bool
}

// SSH tunnel settings without credentials.
type SSH struct {
	Host          string
	Port          int
	User          string
	HostKey       string
	HasPrivateKey bool
	HasPassword   bool
}

// Input creates or updates a data source. Secret fields are pointers: nil
// keeps the stored value on update, an empty string clears it.
type Input struct {
	Name        string
	Description string
	Kind        datasource.Kind // ignored on update: the kind cannot change
	Host        string
	Port        int
	Database    string
	Username    string
	Password    *string
	TLS         TLSInput
	// Options sets connector options; values of secret options are stored
	// encrypted. On update, secret options missing here are kept.
	Options map[string]string
	SSH     *SSHInput
	Limits  datasource.Limits
}

// TLSInput sets TLS options.
type TLSInput struct {
	Mode          datasource.TLSMode
	ServerName    string
	CACertPEM     string
	ClientCertPEM string
	ClientKeyPEM  *string
}

// SSHInput sets an SSH tunnel.
type SSHInput struct {
	Host          string
	Port          int
	User          string
	HostKey       string
	PrivateKeyPEM *string
	Passphrase    *string
	Password      *string
}

// secrets is the encrypted document.
type secrets struct {
	Password      string            `json:"password,omitempty"`
	TLSClientKey  string            `json:"tlsClientKey,omitempty"`
	SSHPrivateKey string            `json:"sshPrivateKey,omitempty"`
	SSHPassphrase string            `json:"sshPassphrase,omitempty"`
	SSHPassword   string            `json:"sshPassword,omitempty"`
	Options       map[string]string `json:"options,omitempty"`
}

func (s *secrets) empty() bool {
	return s.Password == "" && s.TLSClientKey == "" && s.SSHPrivateKey == "" &&
		s.SSHPassphrase == "" && s.SSHPassword == "" && len(s.Options) == 0
}

type sshJSON struct {
	Host    string `json:"host"`
	Port    int    `json:"port,omitempty"`
	User    string `json:"user"`
	HostKey string `json:"hostKey"`
}

type limitsJSON struct {
	MaxOpenConns         int   `json:"maxOpenConns,omitempty"`
	MaxIdleConns         int   `json:"maxIdleConns,omitempty"`
	ConnMaxLifetimeMs    int64 `json:"connMaxLifetimeMs,omitempty"`
	ConnectTimeoutMs     int64 `json:"connectTimeoutMs,omitempty"`
	StatementTimeoutMs   int64 `json:"statementTimeoutMs,omitempty"`
	MaxRows              int64 `json:"maxRows,omitempty"`
	MaxConcurrentQueries int   `json:"maxConcurrentQueries,omitempty"`
	QueueTimeoutMs       int64 `json:"queueTimeoutMs,omitempty"`
}

func toLimitsJSON(l datasource.Limits) limitsJSON {
	return limitsJSON{
		MaxOpenConns: l.MaxOpenConns, MaxIdleConns: l.MaxIdleConns,
		ConnMaxLifetimeMs: l.ConnMaxLifetime.Milliseconds(), ConnectTimeoutMs: l.ConnectTimeout.Milliseconds(),
		StatementTimeoutMs: l.StatementTimeout.Milliseconds(), MaxRows: l.MaxRows,
		MaxConcurrentQueries: l.MaxConcurrentQueries, QueueTimeoutMs: l.QueueTimeout.Milliseconds(),
	}
}

func (j limitsJSON) limits() datasource.Limits {
	ms := func(v int64) time.Duration { return time.Duration(v) * time.Millisecond }
	return datasource.Limits{
		MaxOpenConns: j.MaxOpenConns, MaxIdleConns: j.MaxIdleConns,
		ConnMaxLifetime: ms(j.ConnMaxLifetimeMs), ConnectTimeout: ms(j.ConnectTimeoutMs),
		StatementTimeout: ms(j.StatementTimeoutMs), MaxRows: j.MaxRows,
		MaxConcurrentQueries: j.MaxConcurrentQueries, QueueTimeout: ms(j.QueueTimeoutMs),
	}
}

// Limits operators may set per source; larger values are refused.
const (
	maxPoolSize         = 100
	maxStatementTimeout = 24 * time.Hour
	maxRowsCeiling      = 10_000_000
	maxNameLen          = 200
	maxDescriptionLen   = 2000
	maxTextFieldLen     = 1024
	maxPEMLen           = 64 << 10
)

func secretAAD(id uuid.UUID) []byte { return []byte("datasource:" + id.String() + ":secrets") }

// Kinds describes the available connectors.
func (s *Service) Kinds() []datasource.Info { return s.deps.Registry.Infos() }

// List returns every data source, ordered by name.
func (s *Service) List(ctx context.Context) ([]Source, error) {
	rows, err := s.q.ListSources(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Source, 0, len(rows))
	for _, r := range rows {
		src, err := s.view(ctx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, nil
}

// Get returns one data source.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Source, error) {
	row, err := s.q.GetSource(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Source{}, ErrNotFound
	}
	if err != nil {
		return Source{}, err
	}
	return s.view(ctx, row)
}

// Create validates and stores a new data source.
func (s *Service) Create(ctx context.Context, in Input) (Source, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Source{}, err
	}
	sec := &secrets{}
	params, err := s.params(ctx, id, in, in.Kind, sec)
	if err != nil {
		return Source{}, err
	}
	actor := s.deps.Actor(ctx)
	var row queries.DataSource
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		row, err = s.q.WithTx(tx).CreateSource(ctx, queries.CreateSourceParams{
			ID: id, Name: params.Name, Description: params.Description, Kind: params.Kind,
			Host: params.Host, Port: params.Port, DatabaseName: params.DatabaseName, Username: params.Username,
			TlsMode: params.TLSMode, TlsServerName: params.TLSServerName, TlsCaCert: params.TLSCACert,
			TlsClientCert: params.TLSClientCert, Options: params.Options, Ssh: params.SSH,
			Limits: params.Limits, Secrets: params.Secrets, CreatedBy: actor.ID,
		})
		if err != nil {
			return mapDBError(err)
		}
		return s.record(ctx, tx, "datasource.create", id, audit.Success, map[string]any{"kind": params.Kind, "name": params.Name})
	})
	if err != nil {
		return Source{}, err
	}
	return s.view(ctx, row)
}

// Update replaces the settings of a data source. version must match the
// stored version (optimistic locking).
func (s *Service) Update(ctx context.Context, id uuid.UUID, version int, in Input) (Source, error) {
	var row queries.DataSource
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetSource(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if int(cur.Version) != version {
			return fmt.Errorf("%w: the data source was changed by someone else; reload and try again", ErrConflict)
		}
		sec, err := s.decryptSecrets(ctx, id, cur.Secrets)
		if err != nil {
			return err
		}
		p, err := s.params(ctx, id, in, datasource.Kind(cur.Kind), sec)
		if err != nil {
			return err
		}
		row, err = q.UpdateSource(ctx, queries.UpdateSourceParams{
			ID: id, Version: cur.Version, Name: p.Name, Description: p.Description,
			Host: p.Host, Port: p.Port, DatabaseName: p.DatabaseName, Username: p.Username,
			TlsMode: p.TLSMode, TlsServerName: p.TLSServerName, TlsCaCert: p.TLSCACert,
			TlsClientCert: p.TLSClientCert, Options: p.Options, Ssh: p.SSH, Limits: p.Limits, Secrets: p.Secrets,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: the data source was changed by someone else; reload and try again", ErrConflict)
		}
		if err != nil {
			return mapDBError(err)
		}
		return s.record(ctx, tx, "datasource.update", id, audit.Success, map[string]any{
			"kind": cur.Kind, "name": p.Name, "changed": changedFields(cur, row),
		})
	})
	if err != nil {
		return Source{}, err
	}
	s.pools.drop(id)
	return s.view(ctx, row)
}

// Delete removes a data source and closes its connections.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).DeleteSource(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return s.record(ctx, tx, "datasource.delete", id, audit.Success, nil)
	})
	if err != nil {
		return err
	}
	s.pools.drop(id)
	return nil
}

// TestResult reports a connection test.
type TestResult struct {
	OK      bool
	Latency time.Duration
	// Error explains a failure; connection errors from drivers never
	// contain the password.
	Error string
}

// Test checks that the settings work, without storing them. With a non-nil
// id, secrets omitted from in are taken from the stored data source, so a
// form can be tested without re-entering the password.
func (s *Service) Test(ctx context.Context, id *uuid.UUID, in Input) (TestResult, error) {
	sec := &secrets{}
	kind := in.Kind
	target := uuid.Nil
	if id != nil {
		row, err := s.q.GetSource(ctx, *id)
		if errors.Is(err, pgx.ErrNoRows) {
			return TestResult{}, ErrNotFound
		}
		if err != nil {
			return TestResult{}, err
		}
		if sec, err = s.decryptSecrets(ctx, *id, row.Secrets); err != nil {
			return TestResult{}, err
		}
		kind, target = datasource.Kind(row.Kind), *id
	}
	conn, err := s.deps.Registry.Lookup(kind)
	if err != nil {
		return TestResult{}, fmt.Errorf("%w: unknown kind %q", ErrInvalid, kind)
	}
	cfg, err := s.config(conn.Info(), in, sec)
	if err != nil {
		return TestResult{}, err
	}
	if err := s.resolveRefs(ctx, &cfg); err != nil {
		return TestResult{}, err
	}
	res := s.ping(ctx, conn, cfg)
	outcome := audit.Success
	if !res.OK {
		outcome = audit.Failure
	}
	details := map[string]any{"kind": string(kind)}
	if err := s.deps.Audit.Record(ctx, s.event(ctx, "datasource.test", target, outcome, details)); err != nil {
		return TestResult{}, err
	}
	return res, nil
}

// TestStored tests the stored settings of a data source.
func (s *Service) TestStored(ctx context.Context, id uuid.UUID) (TestResult, error) {
	row, err := s.q.GetSource(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TestResult{}, ErrNotFound
	}
	if err != nil {
		return TestResult{}, err
	}
	conn, cfg, err := s.storedConfig(ctx, row)
	if err != nil {
		return TestResult{}, err
	}
	res := s.ping(ctx, conn, cfg)
	outcome := audit.Success
	if !res.OK {
		outcome = audit.Failure
	}
	if err := s.deps.Audit.Record(ctx, s.event(ctx, "datasource.test", id, outcome, map[string]any{"kind": row.Kind})); err != nil {
		return TestResult{}, err
	}
	return res, nil
}

func (s *Service) ping(ctx context.Context, conn datasource.Connector, cfg datasource.Config) TestResult {
	start := time.Now()
	src, err := datasource.Open(ctx, conn, cfg, s.deps.Open)
	if err == nil {
		err = src.Ping(ctx)
		_ = src.Close()
	}
	res := TestResult{OK: err == nil, Latency: time.Since(start)}
	if err != nil {
		res.Error = safeError(err, cfg)
	}
	return res
}

// safeError renders a connection error for the user, removing any secret
// that a driver might echo and bounding its length.
func safeError(err error, cfg datasource.Config) string {
	msg := err.Error()
	for _, secret := range []string{cfg.Password, cfg.TLS.ClientKeyPEM} {
		if len(secret) >= 4 {
			msg = strings.ReplaceAll(msg, secret, "********")
		}
	}
	if cfg.SSH != nil {
		for _, secret := range []string{cfg.SSH.Password, cfg.SSH.Passphrase, cfg.SSH.PrivateKeyPEM} {
			if len(secret) >= 4 {
				msg = strings.ReplaceAll(msg, secret, "********")
			}
		}
	}
	if len(msg) > 500 {
		msg = msg[:500] + "…"
	}
	return strings.ToValidUTF8(msg, "")
}

// Open returns the open Source for id, opening it on first use and
// reopening it after the data source changed. Call release when done.
func (s *Service) Open(ctx context.Context, id uuid.UUID) (*datasource.Source, func(), error) {
	row, err := s.q.GetSource(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return s.pools.acquire(ctx, row)
}

func (s *Service) openStored(ctx context.Context, row queries.DataSource) (*datasource.Source, error) {
	conn, cfg, err := s.storedConfig(ctx, row)
	if err != nil {
		return nil, err
	}
	return datasource.Open(ctx, conn, cfg, s.deps.Open)
}

func (s *Service) storedConfig(ctx context.Context, row queries.DataSource) (datasource.Connector, datasource.Config, error) {
	conn, err := s.deps.Registry.Lookup(datasource.Kind(row.Kind))
	if err != nil {
		return nil, datasource.Config{}, err
	}
	sec, err := s.decryptSecrets(ctx, row.ID, row.Secrets)
	if err != nil {
		return nil, datasource.Config{}, err
	}
	in, err := inputFromRow(row)
	if err != nil {
		return nil, datasource.Config{}, err
	}
	cfg, err := s.config(conn.Info(), in, sec)
	if err != nil {
		return nil, datasource.Config{}, err
	}
	if err := s.resolveRefs(ctx, &cfg); err != nil {
		return nil, datasource.Config{}, err
	}
	return conn, cfg, nil
}

// resolveRefs replaces secret references in cfg's credentials by the values
// they name. The error is safe to show: it names the problem, never a value.
func (s *Service) resolveRefs(ctx context.Context, cfg *datasource.Config) error {
	fields := []*string{&cfg.Password, &cfg.TLS.ClientKeyPEM}
	if cfg.SSH != nil {
		fields = append(fields, &cfg.SSH.Password, &cfg.SSH.Passphrase, &cfg.SSH.PrivateKeyPEM)
	}
	opts := make([]string, 0, len(cfg.Options))
	for k, v := range cfg.Options {
		if strings.HasPrefix(v, secretRefPrefix) {
			opts = append(opts, k)
		}
	}
	for _, f := range fields {
		if !strings.HasPrefix(*f, secretRefPrefix) {
			continue
		}
		v, err := s.resolveRef(ctx, *f)
		if err != nil {
			return err
		}
		*f = v
	}
	for _, k := range opts {
		v, err := s.resolveRef(ctx, cfg.Options[k])
		if err != nil {
			return err
		}
		cfg.Options[k] = v
	}
	return nil
}

func (s *Service) resolveRef(ctx context.Context, ref string) (string, error) {
	if s.deps.Secrets == nil {
		return "", fmt.Errorf("%w: secret references are not enabled (set KPIVIA_SECRET_STORES)", ErrInvalid)
	}
	v, err := s.deps.Secrets.Resolve(ctx, ref)
	if err != nil {
		return "", fmt.Errorf("%w: cannot resolve the secret reference: %w", ErrInvalid, err)
	}
	return v, nil
}

// inputFromRow rebuilds the non-secret input from a stored row.
func inputFromRow(row queries.DataSource) (Input, error) {
	in := Input{
		Name: row.Name, Description: row.Description, Kind: datasource.Kind(row.Kind),
		Host: row.Host, Port: int(row.Port), Database: row.DatabaseName, Username: row.Username,
		TLS: TLSInput{
			Mode: datasource.TLSMode(row.TlsMode), ServerName: row.TlsServerName,
			CACertPEM: row.TlsCaCert, ClientCertPEM: row.TlsClientCert,
		},
	}
	if err := json.Unmarshal(row.Options, &in.Options); err != nil {
		return Input{}, fmt.Errorf("options: %w", err)
	}
	var lj limitsJSON
	if err := json.Unmarshal(row.Limits, &lj); err != nil {
		return Input{}, fmt.Errorf("limits: %w", err)
	}
	in.Limits = lj.limits()
	if len(row.Ssh) > 0 && string(row.Ssh) != "null" {
		var sj sshJSON
		if err := json.Unmarshal(row.Ssh, &sj); err != nil {
			return Input{}, fmt.Errorf("ssh: %w", err)
		}
		in.SSH = &SSHInput{Host: sj.Host, Port: sj.Port, User: sj.User, HostKey: sj.HostKey}
	}
	return in, nil
}

// config merges input and secrets into a connector configuration. Secret
// pointers in the input override the stored secrets.
func (s *Service) config(info datasource.Info, in Input, sec *secrets) (datasource.Config, error) {
	merged := *sec
	merged.Options = map[string]string{}
	for k, v := range sec.Options {
		merged.Options[k] = v
	}
	applySecrets(&merged, info, in)
	cfg := datasource.Config{
		Host: in.Host, Port: in.Port, Database: in.Database, Username: in.Username, Password: merged.Password,
		Options: map[string]string{},
		TLS: datasource.TLSConfig{
			Mode: in.TLS.Mode, ServerName: in.TLS.ServerName, CACertPEM: in.TLS.CACertPEM,
			ClientCertPEM: in.TLS.ClientCertPEM, ClientKeyPEM: merged.TLSClientKey,
		},
		Limits: in.Limits,
	}
	for k, v := range in.Options {
		if !isSecretOption(info, k) {
			cfg.Options[k] = v
		}
	}
	for k, v := range merged.Options {
		cfg.Options[k] = v
	}
	if in.SSH != nil {
		cfg.SSH = &datasource.SSHConfig{
			Host: in.SSH.Host, Port: in.SSH.Port, User: in.SSH.User, HostKey: in.SSH.HostKey,
			PrivateKeyPEM: merged.SSHPrivateKey, Passphrase: merged.SSHPassphrase, Password: merged.SSHPassword,
		}
	}
	if err := cfg.Validate(info.Capabilities.Network); err != nil {
		msg := strings.TrimPrefix(err.Error(), datasource.ErrInvalidConfig.Error()+": ")
		return datasource.Config{}, fmt.Errorf("%w: %s", ErrInvalid, msg)
	}
	return cfg, nil
}

func applySecrets(sec *secrets, info datasource.Info, in Input) {
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	set(&sec.Password, in.Password)
	set(&sec.TLSClientKey, in.TLS.ClientKeyPEM)
	if in.SSH != nil {
		set(&sec.SSHPrivateKey, in.SSH.PrivateKeyPEM)
		set(&sec.SSHPassphrase, in.SSH.Passphrase)
		set(&sec.SSHPassword, in.SSH.Password)
	} else {
		sec.SSHPrivateKey, sec.SSHPassphrase, sec.SSHPassword = "", "", ""
	}
	if sec.Options == nil {
		sec.Options = map[string]string{}
	}
	for k, v := range in.Options {
		if isSecretOption(info, k) {
			if v == "" {
				delete(sec.Options, k)
			} else {
				sec.Options[k] = v
			}
		}
	}
	// Drop secret options the connector no longer knows.
	for k := range sec.Options {
		if !isSecretOption(info, k) {
			delete(sec.Options, k)
		}
	}
}

func isSecretOption(info datasource.Info, key string) bool {
	for _, o := range info.Options {
		if o.Key == key {
			return o.Secret
		}
	}
	return false
}

// rowParams is the validated, encoded form of an Input.
type rowParams struct {
	Name, Description, Kind, Host, DatabaseName, Username string
	Port                                                  int32
	TLSMode, TLSServerName, TLSCACert, TLSClientCert      string
	Options, SSH, Limits, Secrets                         []byte
}

// params validates in for a data source of kind and encodes it; sec holds
// the stored secrets (empty on create) and receives the new ones.
func (s *Service) params(ctx context.Context, id uuid.UUID, in Input, kind datasource.Kind, sec *secrets) (rowParams, error) {
	conn, err := s.deps.Registry.Lookup(kind)
	if err != nil {
		return rowParams{}, fmt.Errorf("%w: unknown kind %q", ErrInvalid, kind)
	}
	info := conn.Info()
	in.Name = strings.TrimSpace(in.Name)
	if err := validateInput(in); err != nil {
		return rowParams{}, err
	}
	if in.TLS.Mode == "" {
		in.TLS.Mode = datasource.TLSVerifyFull
	}
	cfg, err := s.config(info, in, sec)
	if err != nil {
		return rowParams{}, err
	}
	for k := range in.Options {
		if !hasOption(info, k) {
			return rowParams{}, fmt.Errorf("%w: unknown option %q", ErrInvalid, k)
		}
	}
	applySecrets(sec, info, in)
	p := rowParams{
		Name: in.Name, Description: in.Description, Kind: string(kind),
		Host: cfg.Host, Port: int32(cfg.Port), DatabaseName: cfg.Database, Username: cfg.Username, // #nosec G115 -- validated port
		TLSMode: string(cfg.TLS.EffectiveMode()), TLSServerName: cfg.TLS.ServerName,
		TLSCACert: cfg.TLS.CACertPEM, TLSClientCert: cfg.TLS.ClientCertPEM,
	}
	plain := map[string]string{}
	for k, v := range in.Options {
		if !isSecretOption(info, k) && v != "" {
			plain[k] = v
		}
	}
	if p.Options, err = json.Marshal(plain); err != nil {
		return rowParams{}, err
	}
	if in.SSH != nil {
		if p.SSH, err = json.Marshal(sshJSON{Host: in.SSH.Host, Port: in.SSH.Port, User: in.SSH.User, HostKey: in.SSH.HostKey}); err != nil {
			return rowParams{}, err
		}
	}
	if p.Limits, err = json.Marshal(toLimitsJSON(in.Limits)); err != nil {
		return rowParams{}, err
	}
	if !sec.empty() {
		doc, err := json.Marshal(sec) // #nosec G117 -- encrypted below, never stored or logged in plaintext
		if err != nil {
			return rowParams{}, err
		}
		if s.deps.Cipher == nil {
			return rowParams{}, errors.New("data source secrets need the encryption service (KPIVIA_ENCRYPTION_*)")
		}
		if p.Secrets, err = s.deps.Cipher.Encrypt(ctx, doc, secretAAD(id)); err != nil {
			return rowParams{}, fmt.Errorf("encrypt secrets: %w", err)
		}
	}
	return p, nil
}

func hasOption(info datasource.Info, key string) bool {
	for _, o := range info.Options {
		if o.Key == key {
			return true
		}
	}
	return false
}

func validateInput(in Input) error {
	var errs []error
	check := func(field, v string, maxLen int) {
		if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
			errs = append(errs, fmt.Errorf("%s is not valid text", field))
		} else if len(v) > maxLen {
			errs = append(errs, fmt.Errorf("%s is longer than %d bytes", field, maxLen))
		}
	}
	if in.Name == "" {
		errs = append(errs, errors.New("name is required"))
	}
	check("name", in.Name, maxNameLen)
	check("description", in.Description, maxDescriptionLen)
	check("host", in.Host, maxTextFieldLen)
	check("database", in.Database, maxTextFieldLen)
	check("username", in.Username, maxTextFieldLen)
	check("tls server name", in.TLS.ServerName, maxTextFieldLen)
	check("tls CA certificate", in.TLS.CACertPEM, maxPEMLen)
	check("tls client certificate", in.TLS.ClientCertPEM, maxPEMLen)
	for k, v := range in.Options {
		check("option "+k, v, maxTextFieldLen)
	}
	l := in.Limits
	if l.MaxOpenConns > maxPoolSize || l.MaxConcurrentQueries > maxPoolSize || l.MaxIdleConns > maxPoolSize {
		errs = append(errs, fmt.Errorf("pool limits must be at most %d", maxPoolSize))
	}
	if l.StatementTimeout > maxStatementTimeout {
		errs = append(errs, fmt.Errorf("statement timeout must be at most %s", maxStatementTimeout))
	}
	if l.MaxRows > maxRowsCeiling {
		errs = append(errs, fmt.Errorf("max rows must be at most %d", maxRowsCeiling))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

func (s *Service) decryptSecrets(ctx context.Context, id uuid.UUID, ct []byte) (*secrets, error) {
	sec := &secrets{}
	if len(ct) == 0 {
		return sec, nil
	}
	if s.deps.Cipher == nil {
		return nil, errors.New("data source secrets need the encryption service")
	}
	doc, err := s.deps.Cipher.Decrypt(ctx, ct, secretAAD(id))
	if err != nil {
		return nil, fmt.Errorf("decrypt secrets: %w", err)
	}
	if err := json.Unmarshal(doc, sec); err != nil {
		return nil, fmt.Errorf("decode secrets: %w", err)
	}
	return sec, nil
}

func (s *Service) view(ctx context.Context, row queries.DataSource) (Source, error) {
	in, err := inputFromRow(row)
	if err != nil {
		return Source{}, err
	}
	sec, err := s.decryptSecrets(ctx, row.ID, row.Secrets)
	if err != nil {
		return Source{}, err
	}
	src := Source{
		ID: row.ID, Name: row.Name, Description: row.Description, Kind: datasource.Kind(row.Kind),
		Host: row.Host, Port: int(row.Port), Database: row.DatabaseName, Username: row.Username,
		HasPassword: sec.Password != "",
		TLS: TLS{
			Mode: datasource.TLSMode(row.TlsMode), ServerName: row.TlsServerName, CACertPEM: row.TlsCaCert,
			ClientCertPEM: row.TlsClientCert, HasClientKey: sec.TLSClientKey != "",
		},
		Options: in.Options, Limits: in.Limits, Version: int(row.Version),
		CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if src.Options == nil {
		src.Options = map[string]string{}
	}
	for k := range sec.Options {
		src.SecretOptions = append(src.SecretOptions, k)
	}
	if in.SSH != nil {
		src.SSH = &SSH{
			Host: in.SSH.Host, Port: in.SSH.Port, User: in.SSH.User, HostKey: in.SSH.HostKey,
			HasPrivateKey: sec.SSHPrivateKey != "", HasPassword: sec.SSHPassword != "",
		}
	}
	return src, nil
}

func changedFields(a, b queries.DataSource) []string {
	var out []string
	add := func(name string, changed bool) {
		if changed {
			out = append(out, name)
		}
	}
	add("name", a.Name != b.Name)
	add("description", a.Description != b.Description)
	add("host", a.Host != b.Host)
	add("port", a.Port != b.Port)
	add("database", a.DatabaseName != b.DatabaseName)
	add("username", a.Username != b.Username)
	add("tls", a.TlsMode != b.TlsMode || a.TlsServerName != b.TlsServerName || a.TlsCaCert != b.TlsCaCert || a.TlsClientCert != b.TlsClientCert)
	add("options", string(a.Options) != string(b.Options))
	add("ssh", string(a.Ssh) != string(b.Ssh))
	add("limits", string(a.Limits) != string(b.Limits))
	add("secrets", string(a.Secrets) != string(b.Secrets))
	return out
}

func (s *Service) event(ctx context.Context, action string, id uuid.UUID, outcome audit.Outcome, details map[string]any) audit.Event {
	target := audit.Target{Type: "datasource"}
	if id != uuid.Nil {
		target.ID = id.String()
	}
	return audit.Event{Actor: s.deps.Actor(ctx), Action: action, Target: target, Outcome: outcome, Details: details}
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, action string, id uuid.UUID, outcome audit.Outcome, details map[string]any) error {
	e := s.event(ctx, action, id, outcome, details)
	if r, ok := s.deps.Audit.(txRecorder); ok {
		return r.RecordTx(ctx, tx, e)
	}
	return s.deps.Audit.Record(ctx, e)
}

func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.deps.DB, fn)
}

func mapDBError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("%w: a data source with this name already exists", ErrConflict)
	}
	return err
}

// Touch marks a data source's content as changed within tx (for example
// after files were uploaded into it): its version is bumped, so every
// server process reopens it.
func (s *Service) Touch(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	n, err := queries.New(tx).TouchSource(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
