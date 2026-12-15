package config

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestAuditExportDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.AuditExport
	if a.Enabled() || !a.Personal || a.Interval != 5*time.Second {
		t.Errorf("defaults: %+v", a)
	}
}

func TestAuditExportLoad(t *testing.T) {
	secret := strings.Repeat("s", 32)
	cfg, err := Load(env(map[string]string{
		"KPIVIA_AUDIT_EXPORT_WEBHOOK_URL":    "https://siem.example.com/hook?token=abc",
		"KPIVIA_AUDIT_EXPORT_WEBHOOK_SECRET": secret,
		"KPIVIA_AUDIT_EXPORT_SYSLOG_ADDR":    "tcp+tls://siem.example.com:6514",
		"KPIVIA_AUDIT_EXPORT_OTLP":           "true",
		"KPIVIA_AUDIT_EXPORT_PERSONAL":       "false",
		"KPIVIA_AUDIT_EXPORT_INTERVAL":       "1s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.AuditExport
	if !a.Enabled() || !a.OTLP || a.Personal || a.Interval != time.Second || a.WebhookSecret != secret {
		t.Errorf("loaded: %+v", a)
	}
	logged := fmt.Sprint(slog.AnyValue(a).Resolve())
	if strings.Contains(logged, "token") || strings.Contains(logged, secret) {
		t.Errorf("LogValue leaks secrets: %s", logged)
	}
}

func TestAuditExportInvalid(t *testing.T) {
	for name, tt := range map[string]struct {
		env  map[string]string
		want string
	}{
		"webhook without secret": {map[string]string{"KPIVIA_AUDIT_EXPORT_WEBHOOK_URL": "https://x.example.com"}, "AUDIT_EXPORT_WEBHOOK_SECRET"},
		"short secret": {map[string]string{
			"KPIVIA_AUDIT_EXPORT_WEBHOOK_URL": "https://x.example.com", "KPIVIA_AUDIT_EXPORT_WEBHOOK_SECRET": "short",
		}, "AUDIT_EXPORT_WEBHOOK_SECRET"},
		"webhook scheme":    {map[string]string{"KPIVIA_AUDIT_EXPORT_WEBHOOK_URL": "ftp://x", "KPIVIA_AUDIT_EXPORT_WEBHOOK_SECRET": strings.Repeat("s", 32)}, "AUDIT_EXPORT_WEBHOOK_URL"},
		"syslog scheme":     {map[string]string{"KPIVIA_AUDIT_EXPORT_SYSLOG_ADDR": "siem:514"}, "AUDIT_EXPORT_SYSLOG_ADDR"},
		"interval":          {map[string]string{"KPIVIA_AUDIT_EXPORT_INTERVAL": "1ms"}, "AUDIT_EXPORT_INTERVAL"},
		"personal not bool": {map[string]string{"KPIVIA_AUDIT_EXPORT_PERSONAL": "maybe"}, "AUDIT_EXPORT_PERSONAL"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(env(tt.env))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want mention of %s", err, tt.want)
			}
			if strings.Contains(err.Error(), "token=") {
				t.Error("error leaks URL")
			}
		})
	}
}
