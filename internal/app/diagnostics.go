// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"strconv"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

// diagnosticSettings lists the settings that go into the diagnostics bundle
// (GET /api/v1/admin/diagnostics). It is an allow-list of booleans and enums:
// never add hosts, URLs, paths, addresses or anything credential-like.
func diagnosticSettings(c config.Config) map[string]string {
	b := strconv.FormatBool
	return map[string]string{
		"log_level":             c.Log.Level.String(),
		"log_format":            string(c.Log.Format),
		"roles":                 c.Roles.String(),
		"database_auto_migrate": b(c.Database.AutoMigrate),
		"public_url_set":        b(c.PublicURL != ""),
		"default_language":      c.DefaultLanguage,
		"update_check":          b(c.UpdateCheck),
		"smtp_configured":       b(c.SMTP.Enabled()),
		"smtp_tls":              c.SMTP.TLS,
		"auth_cookie_secure":    b(c.Auth.CookieSecure),
		"traces_exporter":       string(c.Telemetry.TracesExporter),
		"metrics_exporter":      string(c.Telemetry.MetricsExporter),
		"metrics_endpoint":      b(c.Telemetry.MetricsAddr != ""),
		"ai_enabled":            b(c.AI.Enabled),
		"audit_export_personal": b(c.AuditExport.Personal),
	}
}
