// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package delivery

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource/netguard"
)

// ErrEgressDenied is returned when a target address is not reachable under
// the egress policy.
var ErrEgressDenied = errors.New("delivery: destination not allowed by egress policy")

// ErrInvalidTarget wraps problems with a target the user supplied.
var ErrInvalidTarget = errors.New("delivery: invalid target")

// privateRanges are denied unless an administrator allows them.
var privateRanges = mustPrefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "172.16.0.0/12",
	"192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "::1/128", "fc00::/7",
)

func mustPrefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// Egress is the destination policy of HTTP deliveries.
type Egress struct {
	// Allow lists private ranges that may be reached.
	Allow []netip.Prefix
	// Resolver defaults to net.DefaultResolver.
	Resolver netguard.Resolver
	// Timeout bounds one connection attempt; zero means 10s.
	Timeout time.Duration
}

// NewEgress parses the administrator's allowlist (CIDRs or IPs).
func NewEgress(allow []string) (*Egress, error) {
	p, err := netguard.ParsePrefixes(allow)
	if err != nil {
		return nil, err
	}
	return &Egress{Allow: p}, nil
}

// Permits reports whether addr may be reached.
func (e *Egress) Permits(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !(netguard.Policy{}).Permits(addr) {
		return false // metadata, link-local, multicast: never
	}
	for _, p := range privateRanges {
		if p.Contains(addr) {
			for _, a := range e.Allow {
				if a.Contains(addr) {
					return true
				}
			}
			return false
		}
	}
	return true
}

// DialContext resolves address now, refuses it unless every resolved address
// is permitted, and dials the vetted addresses.
func (e *Egress) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	var addrs []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{ip}
	} else {
		r := e.Resolver
		if r == nil {
			r = net.DefaultResolver
		}
		if addrs, err = r.LookupNetIP(ctx, "ip", host); err != nil {
			return nil, fmt.Errorf("delivery: resolve %s: %w", host, err)
		}
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("delivery: %s has no addresses", host)
	}
	for _, a := range addrs {
		if !e.Permits(a) {
			return nil, fmt.Errorf("%w: %s resolves to %s", ErrEgressDenied, host, a)
		}
	}
	timeout := e.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	d := &net.Dialer{Timeout: timeout}
	var errs []error
	for _, a := range addrs {
		c, err := d.DialContext(ctx, network, net.JoinHostPort(a.String(), port))
		if err == nil {
			return c, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(errs...)
}

// HTTPClient returns a client that follows the egress policy. It does not
// follow redirects and does not use proxy environment variables.
func (e *Egress) HTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           e.DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: timeout,
			MaxIdleConns:          10,
			IdleConnTimeout:       30 * time.Second,
			DisableKeepAlives:     false,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// ValidateURL checks a user-supplied webhook URL: https, a host, no
// credentials, no fragment. Whether the host is reachable is decided when
// connecting.
func ValidateURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("%w: not a valid URL", ErrInvalidTarget)
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("%w: the URL must use https", ErrInvalidTarget)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: the URL must not contain credentials", ErrInvalidTarget)
	}
	if u.Hostname() == "" || len(raw) > 2048 {
		return nil, fmt.Errorf("%w: not a valid URL", ErrInvalidTarget)
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !(netguard.Policy{}).Permits(ip) {
		return nil, fmt.Errorf("%w: address not allowed", ErrInvalidTarget)
	}
	return u, nil
}
