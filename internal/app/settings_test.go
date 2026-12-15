package app

import (
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

func TestSettingsShowNoSecrets(t *testing.T) {
	t.Parallel()
	c := config.Default()
	c.SMTP.Password = "hunter2-smtp"
	c.SMTP.Host = "mail.example.com"
	c.AuditExport.WebhookURL = "https://siem.example.com/hook?token=abc123"
	c.AuditExport.WebhookSecret = "whsec_topsecret"
	c.AuditExport.SyslogAddr = "syslog.internal:514"
	c.Database.URL = "postgres://user:dbpass@db/kpivia"
	c.Encryption.Keys = "key-material-xyz"
	c.HTTP.TLS.CertFile = "/etc/kpivia/tls.crt"

	got := settings(c)
	if len(got) == 0 {
		t.Fatal("no settings")
	}
	seen := map[string]string{}
	for _, s := range got {
		seen[s.Key] = s.Value
		for _, secret := range []string{"hunter2-smtp", "abc123", "whsec_topsecret", "dbpass", "key-material-xyz", "syslog.internal", "/etc/kpivia"} {
			if strings.Contains(s.Value, secret) {
				t.Errorf("%s leaks %q: %q", s.Key, secret, s.Value)
			}
		}
	}
	if seen["KPIVIA_SMTP_PASSWORD"] != "set" || seen["KPIVIA_AUDIT_EXPORT_WEBHOOK_URL"] != "set" {
		t.Errorf("configured secrets should show as set: %v", seen)
	}
	if seen["KPIVIA_SMTP_HOST"] != "mail.example.com" {
		t.Errorf("host: %q", seen["KPIVIA_SMTP_HOST"])
	}
}
