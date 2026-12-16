// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

func TestDiagnosticSettingsHoldNoSecrets(t *testing.T) {
	c := config.Default()
	c.PublicURL = "https://bi.secret-host.example"
	c.SMTP.Host = "smtp.secret-host.example"
	c.SMTP.Password = "hunter2"
	c.SMTP.Username = "user-secret"
	c.Database.URL = "postgres://u:pw-secret@db-secret-host/kpivia"
	c.Telemetry.MetricsAddr = "10.9.8.7:9090"
	var all strings.Builder
	for k, v := range diagnosticSettings(c) {
		all.WriteString(k + "=" + v + "\n")
	}
	for _, leak := range []string{"secret", "hunter2", "10.9.8.7", "postgres://"} {
		if strings.Contains(all.String(), leak) {
			t.Fatalf("diagnostics leak %q:\n%s", leak, all.String())
		}
	}
}
