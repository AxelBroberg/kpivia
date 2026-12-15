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
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// Prefix is prepended to every environment variable name.
const Prefix = "KPIVIA_"

// Config is the complete runtime configuration.
type Config struct {
	Log  Log
	HTTP HTTP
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

// Default returns the configuration used when no variables are set.
func Default() Config {
	return Config{
		Log: Log{
			Level:  slog.LevelInfo,
			Format: LogFormatJSON,
		},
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

	switch c.Log.Format {
	case LogFormatJSON, LogFormatText:
	default:
		add("LOG_FORMAT", "must be %q or %q, got %q", LogFormatJSON, LogFormatText, c.Log.Format)
	}

	if _, port, err := net.SplitHostPort(c.HTTP.Addr); err != nil {
		add("HTTP_ADDR", "must be host:port: %v", err)
	} else if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		add("HTTP_ADDR", "invalid port %q", port)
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

	return errors.Join(errs...)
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
