// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package database

import (
	"net/url"
	"strings"
	"testing"
)

func TestApplySSLMode(t *testing.T) {
	tests := []struct {
		name, dsn, override, pgsslmode, want string
	}{
		{"url default", "postgres://u:p@db/kpivia", "", "", "sslmode=verify-full"},
		{"url keeps own", "postgres://u:p@db/kpivia?sslmode=disable", "", "", "sslmode=disable"},
		{"url override", "postgresql://u:p@db/kpivia?sslmode=disable", "require", "", "sslmode=require"},
		{"url PGSSLMODE", "postgres://u:p@db/kpivia", "", "prefer", "sslmode=prefer"},
		{"url own beats PGSSLMODE", "postgres://db/kpivia?sslmode=require", "", "disable", "sslmode=require"},
		{"kv default", "host=db user=u", "", "", "host=db user=u sslmode=verify-full"},
		{"kv keeps own", "host=db sslmode=disable user=u", "", "", "host=db sslmode=disable user=u"},
		{"kv override", "host=db sslmode = disable", "verify-ca", "", "host=db sslmode = disable sslmode=verify-ca"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PGSSLMODE", tt.pgsslmode)
			got, err := applySSLMode(tt.dsn, tt.override, "X")
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(tt.dsn, "postgres") {
				u, err := url.Parse(got)
				if err != nil {
					t.Fatal(err)
				}
				if u.RawQuery != tt.want {
					t.Errorf("query = %q, want %q", u.RawQuery, tt.want)
				}
				return
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestApplySSLModeBadURLHidesPassword(t *testing.T) {
	_, err := applySSLMode("postgres://u:s3cret@db:port/x", "", "KPIVIA_DATABASE_URL")
	if err == nil {
		t.Fatal("want error")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error leaks password: %v", err)
	}
}
