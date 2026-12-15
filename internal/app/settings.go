package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

// settings lists the effective instance settings that admins may see
// (GET /api/v1/settings). Only values that are safe to show appear: no
// secrets, connection strings or key material. A configured secret shows as
// "set". Add a setting here when it is useful to someone running the
// instance and cannot leak anything.
func settings(c config.Config) []api.Setting {
	var out []api.Setting
	add := func(section, key, value string) {
		out = append(out, api.Setting{Section: section, Key: key, Value: value})
	}
	dur := func(d time.Duration) string { return d.String() }
	flag := func(b bool) string { return strconv.FormatBool(b) }
	secret := func(v string) string {
		if v == "" {
			return ""
		}
		return "set"
	}

	add("instance", "KPIVIA_PUBLIC_URL", c.PublicURL)
	add("instance", "KPIVIA_ROLES", c.Roles.String())
	add("instance", "KPIVIA_LOG_LEVEL", c.Log.Level.String())
	add("instance", "KPIVIA_JOBS_MAX_WORKERS", strconv.Itoa(c.Jobs.MaxWorkers))

	add("security", "KPIVIA_AUTH_SESSION_IDLE_TIMEOUT", dur(c.Auth.SessionIdleTimeout))
	add("security", "KPIVIA_AUTH_SESSION_MAX_AGE", dur(c.Auth.SessionMaxAge))
	add("security", "KPIVIA_AUTH_COOKIE_SECURE", flag(c.Auth.CookieSecure))
	add("security", "KPIVIA_AUTH_PASSWORD_MIN_LENGTH", strconv.Itoa(c.Auth.PasswordMinLength))
	add("security", "KPIVIA_AUTH_HIBP", flag(c.Auth.HIBP))
	add("security", "KPIVIA_AUTH_LOCKOUT_THRESHOLD", strconv.Itoa(c.Auth.LockoutThreshold))
	add("security", "KPIVIA_TLS_CERT_FILE", secret(c.HTTP.TLS.CertFile))
	add("security", "KPIVIA_HTTP_TRUSTED_PROXIES", strconv.Itoa(len(c.HTTP.TrustedProxies))+" configured")

	add("audit", "KPIVIA_AUDIT_RETENTION_DAYS", strconv.Itoa(c.Audit.RetentionDays))
	add("audit", "KPIVIA_AUDIT_PSEUDONYMISE_AFTER_DAYS", strconv.Itoa(c.Audit.PseudonymiseAfterDays))
	add("audit", "KPIVIA_AUDIT_EXPORT_WEBHOOK_URL", secret(c.AuditExport.WebhookURL))
	add("audit", "KPIVIA_AUDIT_EXPORT_SYSLOG_ADDR", secret(c.AuditExport.SyslogAddr))
	add("audit", "KPIVIA_AUDIT_EXPORT_OTLP", flag(c.AuditExport.OTLP))

	add("data", "KPIVIA_QUERY_CACHE_TTL", dur(c.QueryCache.TTL))
	add("data", "KPIVIA_QUERY_CACHE_MEMORY_MB", strconv.Itoa(c.QueryCache.MemoryMB))
	add("data", "KPIVIA_QUERY_CACHE_DISK_MB", strconv.Itoa(c.QueryCache.DiskMB))
	add("data", "KPIVIA_UPLOAD_MAX_MB", strconv.Itoa(c.DataSource.UploadMaxMB))
	add("data", "KPIVIA_DATASOURCE_EGRESS_ALLOW", strings.Join(c.DataSource.EgressAllow, ", "))
	add("data", "KPIVIA_DATASOURCE_EGRESS_DENY", strings.Join(c.DataSource.EgressDeny, ", "))

	add("delivery", "KPIVIA_SMTP_HOST", c.SMTP.Host)
	add("delivery", "KPIVIA_SMTP_FROM", c.SMTP.From)
	add("delivery", "KPIVIA_SMTP_PASSWORD", secret(c.SMTP.Password))
	add("delivery", "KPIVIA_DELIVERY_EGRESS_ALLOW", strings.Join(c.Delivery.EgressAllow, ", "))
	add("delivery", "KPIVIA_DELIVERY_MAX_ATTACHMENT_MB", strconv.Itoa(c.Delivery.MaxAttachmentMB))
	return out
}
