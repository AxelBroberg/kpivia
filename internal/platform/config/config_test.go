// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) LookupFunc {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Default()
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
	if cfg.HTTP.Addr != "127.0.0.1:8080" {
		t.Errorf("default addr must be loopback, got %q", cfg.HTTP.Addr)
	}
	if cfg.HTTP.TLS.Enabled() {
		t.Error("TLS must be off by default")
	}
}

func TestLoadOverrides(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	key := filepath.Join(dir, "key.pem")
	for _, f := range []string{cert, key} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := Load(env(map[string]string{
		"KPIVIA_LOG_LEVEL":                "debug",
		"KPIVIA_LOG_FORMAT":               "text",
		"KPIVIA_HTTP_ADDR":                ":9000",
		"KPIVIA_HTTP_READ_TIMEOUT":        "45s",
		"KPIVIA_HTTP_SHUTDOWN_TIMEOUT":    " 1m ",
		"KPIVIA_HTTP_MAX_HEADER_BYTES":    "8192",
		"KPIVIA_TLS_CERT_FILE":            cert,
		"KPIVIA_TLS_KEY_FILE":             key,
		"KPIVIA_HTTP_IDLE_TIMEOUT":        "", // empty means unset
		"KPIVIA_DATABASE_URL":             "postgres://u:p@db/kpivia",
		"KPIVIA_DATABASE_SSLMODE":         "require",
		"KPIVIA_DATABASE_MAX_CONNS":       "25",
		"KPIVIA_DATABASE_AUTO_MIGRATE":    "true",
		"KPIVIA_DATABASE_STARTUP_TIMEOUT": "0s",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Log.Level != slog.LevelDebug || cfg.Log.Format != LogFormatText {
		t.Errorf("log = %+v", cfg.Log)
	}
	if cfg.HTTP.Addr != ":9000" || cfg.HTTP.ReadTimeout != 45*time.Second ||
		cfg.HTTP.ShutdownTimeout != time.Minute || cfg.HTTP.MaxHeaderBytes != 8192 {
		t.Errorf("http = %+v", cfg.HTTP)
	}
	if cfg.HTTP.IdleTimeout != Default().HTTP.IdleTimeout {
		t.Errorf("empty variable must keep default, got %s", cfg.HTTP.IdleTimeout)
	}
	if !cfg.HTTP.TLS.Enabled() {
		t.Error("TLS should be enabled")
	}
	if db := cfg.Database; db.URL != "postgres://u:p@db/kpivia" || db.SSLMode != "require" ||
		db.MaxConns != 25 || !db.AutoMigrate || db.StartupTimeout != 0 {
		t.Errorf("database = %+v", db)
	}
}

func TestDatabaseLogValueRedacts(t *testing.T) {
	var buf strings.Builder
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	logger.Info("cfg", "db", Database{URL: "postgres://u:hunter2@db/x", MigrateURL: "postgres://m:hunter3@db/x"})
	if strings.Contains(buf.String(), "hunter") {
		t.Errorf("log leaks credentials: %s", buf.String())
	}
}

func TestEncryptionLogValueRedacts(t *testing.T) {
	var buf strings.Builder
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	logger.Info("cfg", "enc", Encryption{Keys: "k1:c2VjcmV0LWtleS1tYXRlcmlhbA=="})
	if strings.Contains(buf.String(), "c2VjcmV0") || !strings.Contains(buf.String(), "keys_set=true") {
		t.Errorf("log leaks key material: %s", buf.String())
	}
}

func TestLoadTelemetry(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if tel := cfg.Telemetry; tel.TracesExporter != ExporterNone || tel.MetricsExporter != ExporterNone ||
		tel.MetricsAddr != "" || tel.TrustTraceContext {
		t.Errorf("telemetry must be off by default, got %+v", tel)
	}

	cfg, err = Load(env(map[string]string{
		"KPIVIA_TELEMETRY_TRACES_EXPORTER":     "otlp",
		"KPIVIA_TELEMETRY_METRICS_EXPORTER":    "otlp",
		"KPIVIA_TELEMETRY_TRUST_TRACE_CONTEXT": "true",
		"KPIVIA_METRICS_ADDR":                  ":9464",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := Telemetry{TracesExporter: ExporterOTLP, MetricsExporter: ExporterOTLP, TrustTraceContext: true, MetricsAddr: ":9464"}
	if cfg.Telemetry != want {
		t.Errorf("telemetry = %+v, want %+v", cfg.Telemetry, want)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"ai needs url and model", map[string]string{"KPIVIA_AI_ENABLED": "true"}, []string{"KPIVIA_AI_URL", "KPIVIA_AI_MODEL"}},
		{"ai timeout", map[string]string{"KPIVIA_AI_ENABLED": "true", "KPIVIA_AI_URL": "http://localhost:11434/v1", "KPIVIA_AI_MODEL": "m", "KPIVIA_AI_TIMEOUT": "0s"}, []string{"KPIVIA_AI_TIMEOUT"}},
		{"bad level", map[string]string{"KPIVIA_LOG_LEVEL": "loud"}, []string{"KPIVIA_LOG_LEVEL"}},
		{"bad format", map[string]string{"KPIVIA_LOG_FORMAT": "xml"}, []string{"KPIVIA_LOG_FORMAT"}},
		{"bad addr", map[string]string{"KPIVIA_HTTP_ADDR": "localhost"}, []string{"KPIVIA_HTTP_ADDR"}},
		{"bad port", map[string]string{"KPIVIA_HTTP_ADDR": ":99999"}, []string{"KPIVIA_HTTP_ADDR"}},
		{"bad duration", map[string]string{"KPIVIA_HTTP_READ_TIMEOUT": "30"}, []string{"KPIVIA_HTTP_READ_TIMEOUT"}},
		{"zero duration", map[string]string{"KPIVIA_HTTP_WRITE_TIMEOUT": "0s"}, []string{"KPIVIA_HTTP_WRITE_TIMEOUT"}},
		{"header > read", map[string]string{"KPIVIA_HTTP_READ_HEADER_TIMEOUT": "1m", "KPIVIA_HTTP_READ_TIMEOUT": "10s"}, []string{"KPIVIA_HTTP_READ_HEADER_TIMEOUT"}},
		{"bad int", map[string]string{"KPIVIA_HTTP_MAX_HEADER_BYTES": "lots"}, []string{"KPIVIA_HTTP_MAX_HEADER_BYTES"}},
		{"header bytes range", map[string]string{"KPIVIA_HTTP_MAX_HEADER_BYTES": "10"}, []string{"KPIVIA_HTTP_MAX_HEADER_BYTES"}},
		{"bad sslmode", map[string]string{"KPIVIA_DATABASE_SSLMODE": "on"}, []string{"KPIVIA_DATABASE_SSLMODE"}},
		{"bad bool", map[string]string{"KPIVIA_DATABASE_AUTO_MIGRATE": "maybe"}, []string{"KPIVIA_DATABASE_AUTO_MIGRATE"}},
		{"max conns", map[string]string{"KPIVIA_DATABASE_MAX_CONNS": "0"}, []string{"KPIVIA_DATABASE_MAX_CONNS"}},
		{"min > max", map[string]string{"KPIVIA_DATABASE_MAX_CONNS": "2", "KPIVIA_DATABASE_MIN_CONNS": "3"}, []string{"KPIVIA_DATABASE_MIN_CONNS"}},
		{"negative startup", map[string]string{"KPIVIA_DATABASE_STARTUP_TIMEOUT": "-1s"}, []string{"KPIVIA_DATABASE_STARTUP_TIMEOUT"}},
		{"zero connect timeout", map[string]string{"KPIVIA_DATABASE_CONNECT_TIMEOUT": "0s"}, []string{"KPIVIA_DATABASE_CONNECT_TIMEOUT"}},
		{"bad exporter", map[string]string{"KPIVIA_TELEMETRY_TRACES_EXPORTER": "jaeger"}, []string{"KPIVIA_TELEMETRY_TRACES_EXPORTER"}},
		{"bad telemetry bool", map[string]string{"KPIVIA_TELEMETRY_TRUST_TRACE_CONTEXT": "maybe"}, []string{"KPIVIA_TELEMETRY_TRUST_TRACE_CONTEXT"}},
		{"bad metrics addr", map[string]string{"KPIVIA_METRICS_ADDR": "9464"}, []string{"KPIVIA_METRICS_ADDR"}},
		{"metrics on public port", map[string]string{"KPIVIA_METRICS_ADDR": "127.0.0.1:8080"}, []string{"KPIVIA_METRICS_ADDR: must differ"}},
		{"both encryption keys", map[string]string{"KPIVIA_ENCRYPTION_KEYS": "a:x", "KPIVIA_ENCRYPTION_KEYS_FILE": "/k"}, []string{"KPIVIA_ENCRYPTION_KEYS: set only one"}},
		{"bad default language", map[string]string{"KPIVIA_DEFAULT_LANGUAGE": "klingon"}, []string{"KPIVIA_DEFAULT_LANGUAGE"}},
		{"docs url scheme", map[string]string{"KPIVIA_DOCS_URL": "ftp://docs.example.com"}, []string{"KPIVIA_DOCS_URL"}},
		{"docs url credentials", map[string]string{"KPIVIA_DOCS_URL": "https://u:p@docs.example.com"}, []string{"KPIVIA_DOCS_URL"}},
		{"update url http", map[string]string{"KPIVIA_UPDATE_CHECK_URL": "http://x.example.com"}, []string{"KPIVIA_UPDATE_CHECK_URL"}},
		{"public url scheme", map[string]string{"KPIVIA_PUBLIC_URL": "ftp://x"}, []string{"KPIVIA_PUBLIC_URL"}},
		{"public url http with secure cookies", map[string]string{"KPIVIA_PUBLIC_URL": "http://bi.example.com"}, []string{"KPIVIA_PUBLIC_URL: uses http"}},
		{"bad proxies", map[string]string{"KPIVIA_HTTP_TRUSTED_PROXIES": "10.0.0.0/8,nope"}, []string{"KPIVIA_HTTP_TRUSTED_PROXIES"}},
		{"idle > max", map[string]string{"KPIVIA_AUTH_SESSION_IDLE_TIMEOUT": "13h"}, []string{"KPIVIA_AUTH_SESSION_IDLE_TIMEOUT"}},
		{"short passwords", map[string]string{"KPIVIA_AUTH_PASSWORD_MIN_LENGTH": "6"}, []string{"KPIVIA_AUTH_PASSWORD_MIN_LENGTH"}},
		{"smtp without from", map[string]string{"KPIVIA_SMTP_HOST": "smtp.example.com"}, []string{"KPIVIA_SMTP_FROM"}},
		{"smtp tls", map[string]string{"KPIVIA_SMTP_HOST": "smtp.example.com", "KPIVIA_SMTP_FROM": "a@example.com", "KPIVIA_SMTP_TLS": "ssl"}, []string{"KPIVIA_SMTP_TLS"}},
		{"smtp password twice", map[string]string{"KPIVIA_SMTP_PASSWORD": "x", "KPIVIA_SMTP_PASSWORD_FILE": "/x"}, []string{"set only one"}},
		{"tls half", map[string]string{"KPIVIA_TLS_CERT_FILE": "/nonexistent/cert.pem"}, []string{"must be set together", "KPIVIA_TLS_CERT_FILE: cannot read"}},
		{
			"multiple errors reported together",
			map[string]string{"KPIVIA_LOG_LEVEL": "loud", "KPIVIA_HTTP_IDLE_TIMEOUT": "-1s"},
			[]string{"KPIVIA_LOG_LEVEL", "KPIVIA_HTTP_IDLE_TIMEOUT"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.env))
			if err == nil {
				t.Fatal("want error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}
}

func TestRolesAndJobs(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Roles.Web || !cfg.Roles.Worker || cfg.Jobs.MaxWorkers != 10 || cfg.Roles.String() != "web,worker" {
		t.Fatalf("defaults: %+v %+v", cfg.Roles, cfg.Jobs)
	}
	cfg, err = Load(env(map[string]string{"KPIVIA_ROLES": " Worker ", "KPIVIA_JOBS_MAX_WORKERS": "3"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Roles.Web || !cfg.Roles.Worker || cfg.Jobs.MaxWorkers != 3 {
		t.Fatalf("worker only: %+v %+v", cfg.Roles, cfg.Jobs)
	}
	for _, bad := range []map[string]string{
		{"KPIVIA_ROLES": "web,cron"},
		{"KPIVIA_ROLES": ","},
		{"KPIVIA_JOBS_MAX_WORKERS": "0"},
	} {
		if _, err := Load(env(bad)); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestDataSourceConfig(t *testing.T) {
	env := map[string]string{
		"KPIVIA_DATA_DIR":                "/var/lib/kpivia",
		"KPIVIA_DATASOURCE_EGRESS_ALLOW": "10.0.0.0/8, 192.168.1.5",
		"KPIVIA_DATASOURCE_EGRESS_DENY":  "10.9.0.0/16,",
	}
	cfg, err := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DataSource.DataDir != "/var/lib/kpivia" ||
		len(cfg.DataSource.EgressAllow) != 2 || cfg.DataSource.EgressAllow[1] != "192.168.1.5" ||
		len(cfg.DataSource.EgressDeny) != 1 {
		t.Fatalf("DataSource = %+v", cfg.DataSource)
	}
	env["KPIVIA_DATASOURCE_EGRESS_DENY"] = "not-a-cidr"
	if _, err := Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok }); err == nil {
		t.Fatal("invalid CIDR accepted")
	}
}

func TestLoadAuth(t *testing.T) {
	pw := t.TempDir() + "/smtp"
	if err := os.WriteFile(pw, []byte("hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(env(map[string]string{
		"KPIVIA_PUBLIC_URL":           "http://localhost:5173/",
		"KPIVIA_HTTP_TRUSTED_PROXIES": "10.0.0.0/8, 192.168.1.7",
		"KPIVIA_SMTP_HOST":            "smtp.example.com",
		"KPIVIA_SMTP_FROM":            "Kpivia <bi@example.com>",
		"KPIVIA_SMTP_PASSWORD_FILE":   pw,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicURL != "http://localhost:5173" || cfg.SMTP.Password != "hunter2" || len(cfg.HTTP.TrustedProxies) != 2 ||
		cfg.HTTP.TrustedProxies[1].String() != "192.168.1.7/32" {
		t.Fatalf("got %+v %+v", cfg.PublicURL, cfg.HTTP.TrustedProxies)
	}
	var buf strings.Builder
	slog.New(slog.NewTextHandler(&buf, nil)).Info("cfg", "smtp", cfg.SMTP)
	if strings.Contains(buf.String(), "hunter2") {
		t.Errorf("log leaks SMTP password: %s", buf.String())
	}
}

func TestQueryCacheConfig(t *testing.T) {
	cfg, err := Load(env(map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	if c := cfg.QueryCache; c.TTL != 5*time.Minute || c.MemoryMB != 256 || c.Dir != "" || c.MaxEntryMB != 64 {
		t.Fatalf("defaults: %+v", c)
	}
	cfg, err = Load(env(map[string]string{
		"KPIVIA_QUERY_CACHE_TTL": "0", "KPIVIA_QUERY_CACHE_DIR": "/var/cache/kpivia", "KPIVIA_QUERY_CACHE_DISK_MB": "100",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c := cfg.QueryCache; c.TTL != 0 || c.Dir != "/var/cache/kpivia" || c.DiskMB != 100 {
		t.Fatalf("set: %+v", c)
	}
	for _, bad := range []map[string]string{
		{"KPIVIA_QUERY_CACHE_TTL": "-1s"},
		{"KPIVIA_QUERY_CACHE_TTL": "25h"},
		{"KPIVIA_QUERY_CACHE_MEMORY_MB": "-1"},
		{"KPIVIA_QUERY_CACHE_MAX_ENTRY_MB": "0"},
		{"KPIVIA_QUERY_CACHE_DISK_MB": "0"},
		{"KPIVIA_QUERY_CACHE_DIR": "relative/dir"},
	} {
		if _, err := Load(env(bad)); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestUploadConfig(t *testing.T) {
	cfg, err := Load(env(map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DataSource.UploadMaxMB != 1024 || cfg.DataSource.UploadTimeout != 10*time.Minute {
		t.Fatalf("defaults: %+v", cfg.DataSource)
	}
	for _, bad := range []map[string]string{
		{"KPIVIA_UPLOAD_MAX_MB": "0"},
		{"KPIVIA_UPLOAD_MAX_MB": "200000"},
		{"KPIVIA_UPLOAD_TIMEOUT": "0s"},
	} {
		if _, err := Load(env(bad)); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestExtractsConfig(t *testing.T) {
	cfg, err := Load(env(map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	if c := cfg.Extracts; c.Dir != "" || c.QuotaMB != 10240 || c.Encryption != "required" || c.Grace != 10*time.Minute || c.RefreshTimeout != 2*time.Hour || c.MaxAge != 90*24*time.Hour || c.MaxConcurrentPerSource != 1 || c.MaxShrinkPercent != 50 {
		t.Fatalf("defaults: %+v", c)
	}
	cfg, err = Load(env(map[string]string{"KPIVIA_EXTRACTS_DIR": "/var/lib/kpivia/extracts", "KPIVIA_EXTRACTS_ENCRYPTION": "volume", "KPIVIA_EXTRACTS_QUOTA_MB": "500", "KPIVIA_EXTRACTS_MAX_EXTRACT_MB": "100"}))
	if err != nil {
		t.Fatal(err)
	}
	if c := cfg.Extracts; c.Dir != "/var/lib/kpivia/extracts" || c.Encryption != "volume" || c.QuotaMB != 500 {
		t.Fatalf("set: %+v", c)
	}
	for _, bad := range []map[string]string{
		{"KPIVIA_EXTRACTS_DIR": "relative"},
		{"KPIVIA_EXTRACTS_ENCRYPTION": "none"},
		{"KPIVIA_EXTRACTS_QUOTA_MB": "0"},
		{"KPIVIA_EXTRACTS_MAX_EXTRACT_MB": "99999"},
		{"KPIVIA_EXTRACTS_THREADS": "0"},
		{"KPIVIA_EXTRACTS_GRACE": "48h"},
		{"KPIVIA_EXTRACTS_REFRESH_TIMEOUT": "1s"},
		{"KPIVIA_EXTRACTS_MAX_AGE": "5m"},
		{"KPIVIA_EXTRACTS_MAX_CONCURRENT_PER_SOURCE": "0"},
		{"KPIVIA_EXTRACTS_MAX_SHRINK_PERCENT": "101"},
		{"KPIVIA_EXTRACTS_MAX_ROWS_PER_SECOND": "-1"},
	} {
		if _, err := Load(env(bad)); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestSSOEgressAllowConfig(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.SSO.EgressAllow) != 0 {
		t.Fatalf("default allows private ranges: %v", cfg.SSO.EgressAllow)
	}
	cfg, err = Load(env(map[string]string{"KPIVIA_SSO_EGRESS_ALLOW": "10.20.0.0/16, 10.20.0.5"}))
	if err != nil || len(cfg.SSO.EgressAllow) != 2 {
		t.Fatalf("%+v %v", cfg.SSO, err)
	}
	if _, err := Load(env(map[string]string{"KPIVIA_SSO_EGRESS_ALLOW": "internal.example.com"})); err == nil {
		t.Fatal("hostname accepted")
	}
}

func TestAIOffByDefaultAndLoads(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil || cfg.AI.Enabled {
		t.Fatalf("default: enabled=%v err=%v", cfg.AI.Enabled, err)
	}
	// Settings without the switch are accepted and do nothing.
	if _, err := Load(env(map[string]string{"KPIVIA_AI_URL": "https://x"})); err != nil {
		t.Errorf("AI_URL alone: %v", err)
	}
	cfg, err = Load(env(map[string]string{
		"KPIVIA_AI_ENABLED": "true", "KPIVIA_AI_URL": "http://ollama:11434/v1", "KPIVIA_AI_MODEL": "llama3", "KPIVIA_AI_API_KEY": "k", "KPIVIA_AI_TIMEOUT": "90s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AI.Enabled || cfg.AI.URL != "http://ollama:11434/v1" || cfg.AI.Model != "llama3" || cfg.AI.APIKey != "k" || cfg.AI.Timeout != 90*time.Second {
		t.Errorf("AI = %+v", cfg.AI)
	}
}

func TestLicenseKeyAndFile(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil || cfg.License.Key != "" {
		t.Fatalf("default: %q %v", cfg.License.Key, err)
	}
	cfg, err = Load(env(map[string]string{"KPIVIA_LICENSE_KEY": " a.b.c \n"}))
	if err != nil || cfg.License.Key != "a.b.c" {
		t.Fatalf("key: %q %v", cfg.License.Key, err)
	}
	path := filepath.Join(t.TempDir(), "license.key")
	if err := os.WriteFile(path, []byte("d.e.f\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(env(map[string]string{"KPIVIA_LICENSE_FILE": path}))
	if err != nil || cfg.License.Key != "d.e.f" {
		t.Fatalf("file: %q %v", cfg.License.Key, err)
	}
	if _, err := Load(env(map[string]string{"KPIVIA_LICENSE_KEY": "x", "KPIVIA_LICENSE_FILE": path})); err == nil {
		t.Fatal("both accepted")
	}
	if _, err := Load(env(map[string]string{"KPIVIA_LICENSE_FILE": path + ".missing"})); err == nil {
		t.Fatal("missing file accepted")
	}
}
