// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"
)

// Config is the configuration of one data source. Secret fields (Password,
// SSH credentials, TLS client key and secret Options) are decrypted only in
// memory; Config implements slog.LogValuer so it never logs them.
type Config struct {
	Host     string
	Port     int
	Database string
	Username string
	Password string
	// Options holds connector-specific settings, see Info.Options.
	Options map[string]string
	TLS     TLSConfig
	// SSH, when non-nil, tunnels connections through a bastion host.
	SSH    *SSHConfig
	Limits Limits
}

// Address returns host:port, using defaultPort when Port is zero.
func (c Config) Address(defaultPort int) string {
	port := c.Port
	if port == 0 {
		port = defaultPort
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(port))
}

// LogValue implements slog.LogValuer without secrets.
func (c Config) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("host", c.Host),
		slog.Int("port", c.Port),
		slog.String("database", c.Database),
		slog.String("username", c.Username),
		slog.String("tls_mode", string(c.TLS.Mode)),
		slog.Bool("ssh", c.SSH != nil),
	}
	return slog.GroupValue(attrs...)
}

// TLSMode selects how a connector secures its connection, mirroring
// libpq's sslmode names.
type TLSMode string

// TLS modes. The default (empty) is TLSVerifyFull.
const (
	// TLSDisable sends traffic in plaintext; only for local development.
	TLSDisable TLSMode = "disable"
	// TLSRequire encrypts without verifying the server certificate.
	TLSRequire TLSMode = "require"
	// TLSVerifyCA verifies the certificate chain but not the host name.
	TLSVerifyCA TLSMode = "verify-ca"
	// TLSVerifyFull verifies the chain and the host name (default).
	TLSVerifyFull TLSMode = "verify-full"
)

// TLSConfig configures TLS to the source.
type TLSConfig struct {
	Mode TLSMode
	// CACertPEM pins the certificate authorities trusted for this source;
	// empty means the system roots.
	CACertPEM string
	// ServerName overrides the host name used for verification and SNI.
	ServerName string
	// ClientCertPEM and ClientKeyPEM enable mutual TLS.
	ClientCertPEM string
	ClientKeyPEM  string
}

// EffectiveMode returns the mode, defaulting to TLSVerifyFull.
func (t TLSConfig) EffectiveMode() TLSMode {
	if t.Mode == "" {
		return TLSVerifyFull
	}
	return t.Mode
}

func (t TLSConfig) validate() error {
	switch t.EffectiveMode() {
	case TLSDisable, TLSRequire, TLSVerifyCA, TLSVerifyFull:
	default:
		return fmt.Errorf("tls mode %q: want disable, require, verify-ca or verify-full", t.Mode)
	}
	if (t.ClientCertPEM == "") != (t.ClientKeyPEM == "") {
		return errors.New("tls client certificate and key must be set together")
	}
	return nil
}

// Build returns the *tls.Config for host, or nil when TLS is disabled. TLS
// 1.2 is the minimum version.
func (t TLSConfig) Build(host string) (*tls.Config, error) {
	mode := t.EffectiveMode()
	if mode == TLSDisable {
		return nil, nil
	}
	if err := t.validate(); err != nil {
		return nil, err
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}
	if t.ServerName != "" {
		cfg.ServerName = t.ServerName
	}
	var roots *x509.CertPool
	if t.CACertPEM != "" {
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM([]byte(t.CACertPEM)) {
			return nil, errors.New("tls: no certificates found in CA PEM")
		}
		cfg.RootCAs = roots
	}
	if t.ClientCertPEM != "" {
		cert, err := tls.X509KeyPair([]byte(t.ClientCertPEM), []byte(t.ClientKeyPEM))
		if err != nil {
			return nil, fmt.Errorf("tls client certificate: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	switch mode {
	case TLSRequire:
		// Encryption without authentication, as in libpq's sslmode=require.
		cfg.InsecureSkipVerify = true // #nosec G402 -- explicit opt-in per data source
	case TLSVerifyCA:
		// Verify the chain ourselves, skipping only the host name check.
		cfg.InsecureSkipVerify = true // #nosec G402 -- chain verified in VerifyConnection
		cfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("tls: server sent no certificate")
			}
			opts := x509.VerifyOptions{Roots: roots, Intermediates: x509.NewCertPool()}
			for _, c := range cs.PeerCertificates[1:] {
				opts.Intermediates.AddCert(c)
			}
			_, err := cs.PeerCertificates[0].Verify(opts)
			return err
		}
	}
	return cfg, nil
}

// SSHConfig configures an SSH tunnel through a bastion host.
type SSHConfig struct {
	Host string
	Port int // default 22
	User string
	// PrivateKeyPEM (optionally protected by Passphrase) or Password
	// authenticates the user. A key is strongly preferred.
	PrivateKeyPEM string
	Passphrase    string
	Password      string
	// HostKey pins the bastion's public key in authorized_keys format
	// ("ssh-ed25519 AAAA..."). It is required: Kpivia never trusts an
	// unknown host key.
	HostKey string
}

func (s *SSHConfig) validate() error {
	var errs []error
	if s.Host == "" {
		errs = append(errs, errors.New("ssh host is required"))
	}
	if s.Port < 0 || s.Port > 65535 {
		errs = append(errs, fmt.Errorf("ssh port %d out of range", s.Port))
	}
	if s.User == "" {
		errs = append(errs, errors.New("ssh user is required"))
	}
	if s.PrivateKeyPEM == "" && s.Password == "" {
		errs = append(errs, errors.New("ssh private key or password is required"))
	}
	if s.HostKey == "" {
		errs = append(errs, errors.New("ssh host key is required"))
	}
	return errors.Join(errs...)
}

// Limits protect both Kpivia and the source database.
type Limits struct {
	// MaxOpenConns bounds the connection pool.
	MaxOpenConns int
	// MaxIdleConns bounds idle connections kept in the pool.
	MaxIdleConns int
	// ConnMaxLifetime recycles connections after this age.
	ConnMaxLifetime time.Duration
	// ConnectTimeout bounds a single connection attempt.
	ConnectTimeout time.Duration
	// StatementTimeout cancels queries running longer than this.
	StatementTimeout time.Duration
	// MaxRows truncates results after this many rows.
	MaxRows int64
	// MaxConcurrentQueries bounds queries running at once on the source;
	// further queries wait up to QueueTimeout.
	MaxConcurrentQueries int
	// QueueTimeout bounds how long a query waits for a free slot.
	QueueTimeout time.Duration
}

// DefaultLimits are applied to fields left at zero.
var DefaultLimits = Limits{
	MaxOpenConns:         10,
	MaxIdleConns:         2,
	ConnMaxLifetime:      30 * time.Minute,
	ConnectTimeout:       10 * time.Second,
	StatementTimeout:     2 * time.Minute,
	MaxRows:              100_000,
	MaxConcurrentQueries: 5,
	QueueTimeout:         30 * time.Second,
}

// WithDefaults returns l with zero fields set from DefaultLimits.
func (l Limits) WithDefaults() Limits {
	d := DefaultLimits
	if l.MaxOpenConns > 0 {
		d.MaxOpenConns = l.MaxOpenConns
	}
	if l.MaxIdleConns > 0 {
		d.MaxIdleConns = l.MaxIdleConns
	}
	if l.ConnMaxLifetime > 0 {
		d.ConnMaxLifetime = l.ConnMaxLifetime
	}
	if l.ConnectTimeout > 0 {
		d.ConnectTimeout = l.ConnectTimeout
	}
	if l.StatementTimeout > 0 {
		d.StatementTimeout = l.StatementTimeout
	}
	if l.MaxRows > 0 {
		d.MaxRows = l.MaxRows
	}
	if l.MaxConcurrentQueries > 0 {
		d.MaxConcurrentQueries = l.MaxConcurrentQueries
	}
	if l.QueueTimeout > 0 {
		d.QueueTimeout = l.QueueTimeout
	}
	d.MaxIdleConns = min(d.MaxIdleConns, d.MaxOpenConns)
	d.MaxConcurrentQueries = min(d.MaxConcurrentQueries, d.MaxOpenConns)
	return d
}

func (l Limits) validate() error {
	var errs []error
	if l.MaxOpenConns < 0 || l.MaxIdleConns < 0 || l.MaxConcurrentQueries < 0 || l.MaxRows < 0 {
		errs = append(errs, errors.New("limits must not be negative"))
	}
	if l.ConnMaxLifetime < 0 || l.ConnectTimeout < 0 || l.StatementTimeout < 0 || l.QueueTimeout < 0 {
		errs = append(errs, errors.New("durations must not be negative"))
	}
	return errors.Join(errs...)
}

// Validate checks the connector-independent parts of the configuration.
// network says whether the connector reaches a server (Capabilities.Network).
func (c Config) Validate(network bool) error {
	var errs []error
	if network {
		if c.Host == "" {
			errs = append(errs, errors.New("host is required"))
		}
		if c.Port < 0 || c.Port > 65535 {
			errs = append(errs, fmt.Errorf("port %d out of range", c.Port))
		}
	}
	if err := c.TLS.validate(); err != nil {
		errs = append(errs, err)
	}
	if c.SSH != nil {
		if !network {
			errs = append(errs, errors.New("ssh tunnels need a network connector"))
		} else if err := c.SSH.validate(); err != nil {
			errs = append(errs, err)
		}
	}
	if err := c.Limits.validate(); err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return nil
}
