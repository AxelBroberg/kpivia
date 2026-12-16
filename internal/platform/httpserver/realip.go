// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package httpserver

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// TrustedProxies replaces r.RemoteAddr with the client address from
// X-Forwarded-For when the request comes from one of the trusted networks.
// The header is read right to left, skipping trusted hops, so a client
// cannot spoof its address by sending its own X-Forwarded-For. With no
// trusted networks the middleware does nothing.
func TrustedProxies(trusted []netip.Prefix) Middleware {
	isTrusted := func(a netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	return func(next http.Handler) http.Handler {
		if len(trusted) == 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ip, ok := clientIP(r, isTrusted); ok {
				r2 := r.Clone(r.Context())
				r2.RemoteAddr = net.JoinHostPort(ip.String(), "0")
				r = r2
			}
			next.ServeHTTP(w, r)
		})
	}
}

func clientIP(r *http.Request, trusted func(netip.Addr) bool) (netip.Addr, bool) {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !trusted(ap.Addr().Unmap()) {
		return netip.Addr{}, false
	}
	var hops []string
	for _, h := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(h, ",")...)
	}
	last := ap.Addr().Unmap()
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		a = a.Unmap()
		last = a
		if !trusted(a) {
			return a, true
		}
	}
	return last, last != ap.Addr().Unmap()
}
