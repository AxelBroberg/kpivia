// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"testing"

	"github.com/AxelBroberg/kpivia/internal/content"
)

func TestOfflineAllowed(t *testing.T) {
	on := content.OfflineSettings{Enabled: true}
	onRestricted := content.OfflineSettings{Enabled: true, AllowRestricted: true}
	tests := []struct {
		name       string
		instance   bool
		set        content.OfflineSettings
		restricted bool
		want       bool
	}{
		{"off by default", true, content.OfflineSettings{}, false, false},
		{"instance switch off wins", false, on, false, false},
		{"enabled and unrestricted", true, on, false, true},
		{"restricted data excluded by default", true, on, true, false},
		{"restricted data allowed explicitly", true, onRestricted, true, true},
		{"allow restricted alone is not an opt-in", true, content.OfflineSettings{AllowRestricted: true}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := offlineAllowed(tt.instance, tt.set, tt.restricted); got != tt.want {
				t.Errorf("offlineAllowed = %v, want %v", got, tt.want)
			}
		})
	}
}
