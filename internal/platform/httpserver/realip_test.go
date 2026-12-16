// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestTrustedProxies(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct {
		remote, xff, want string
	}{
		{"10.0.0.1:1234", "203.0.113.7", "203.0.113.7:0"},
		{"10.0.0.1:1234", "198.51.100.1, 203.0.113.7", "203.0.113.7:0"}, // client-supplied first hop ignored
		{"10.0.0.1:1234", "203.0.113.7, 10.0.0.2", "203.0.113.7:0"},     // chain of trusted proxies
		{"203.0.113.9:1234", "198.51.100.1", "203.0.113.9:1234"},        // untrusted peer: header ignored
		{"10.0.0.1:1234", "", "10.0.0.1:1234"},                          // no header
		{"10.0.0.1:1234", "garbage", "10.0.0.1:1234"},                   // unparsable
		{"[::ffff:10.0.0.1]:1234", "2001:db8::1", "[2001:db8::1]:0"},
	}
	for _, tt := range tests {
		var got string
		h := TrustedProxies(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }))
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tt.remote
		if tt.xff != "" {
			r.Header.Set("X-Forwarded-For", tt.xff)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != tt.want {
			t.Errorf("remote %s xff %q: got %s, want %s", tt.remote, tt.xff, got, tt.want)
		}
	}
}
