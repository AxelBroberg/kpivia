// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package netguard enforces Kpivia's egress policy for data source
// connections: it resolves the destination itself, rejects addresses the
// policy denies (by default link-local ranges, which include cloud metadata
// endpoints) and then dials the vetted IP address, so a DNS answer cannot
// change between the check and the connection (DNS rebinding).
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"
)

// ErrDenied is returned when the policy forbids every address of the
// destination. It wraps the address so operators can adjust the policy.
var ErrDenied = errors.New("egress denied by policy")

// AlwaysDenied are ranges no data source may reach, regardless of
// configuration: unspecified, link-local (cloud metadata services such as
// 169.254.169.254 live here), multicast and well-known metadata addresses
// outside link-local.
var AlwaysDenied = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("255.255.255.255/32"),
	netip.MustParsePrefix("100.100.100.200/32"), // Alibaba Cloud metadata
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
	netip.MustParsePrefix("fd00:ec2::254/128"), // AWS IMDS over IPv6
}

// PrivateRanges are loopback, private (RFC 1918), carrier-grade NAT, unique
// local and similar ranges: reachable only when a policy that sets
// DenyPrivate lists them in PrivateAllow.
var PrivateRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("fc00::/7"),
}

// Policy decides which destination addresses are reachable. The zero value
// allows everything except AlwaysDenied.
type Policy struct {
	// DenyPrivate also denies PrivateRanges, except the addresses in
	// PrivateAllow. AlwaysDenied stays denied whatever PrivateAllow says.
	DenyPrivate  bool
	PrivateAllow []netip.Prefix

	// Allow, when non-empty, is the exhaustive list of reachable ranges.
	Allow []netip.Prefix
	// Deny lists further unreachable ranges (in addition to AlwaysDenied).
	Deny []netip.Prefix
}

// Permits reports whether addr may be reached.
func (p Policy) Permits(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, d := range AlwaysDenied {
		if d.Contains(addr) {
			return false
		}
	}
	for _, d := range p.Deny {
		if d.Contains(addr) {
			return false
		}
	}
	if p.DenyPrivate && !slices.ContainsFunc(p.PrivateAllow, func(a netip.Prefix) bool { return a.Contains(addr) }) &&
		slices.ContainsFunc(PrivateRanges, func(a netip.Prefix) bool { return a.Contains(addr) }) {
		return false
	}
	if len(p.Allow) == 0 {
		return true
	}
	for _, a := range p.Allow {
		if a.Contains(addr) {
			return true
		}
	}
	return false
}

// ParsePrefixes parses a list of CIDR prefixes or bare IP addresses.
func ParsePrefixes(list []string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(list))
	for _, s := range list {
		if s == "" {
			continue
		}
		if p, err := netip.ParsePrefix(s); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(s)
		if err != nil {
			return nil, fmt.Errorf("%q is neither a CIDR prefix nor an IP address", s)
		}
		out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
	}
	return out, nil
}

// Resolver looks up host addresses; *net.Resolver implements it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Dialer dials TCP connections allowed by a Policy.
type Dialer struct {
	Policy Policy
	// Resolver defaults to net.DefaultResolver.
	Resolver Resolver
	// Timeout bounds each connection attempt; zero means 10s.
	Timeout time.Duration
	// dial is replaceable in tests.
	dial func(ctx context.Context, network, address string) (net.Conn, error)
}

// DialContext resolves address, refuses it if any resolved IP is denied
// (a name pointing at both a public and a metadata address is suspicious),
// and dials the permitted IPs in order.
func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	switch network {
	case "tcp", "tcp4", "tcp6":
	default:
		return nil, fmt.Errorf("netguard: network %q not supported", network)
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addrs, err := d.resolve(ctx, network, host)
	if err != nil {
		return nil, err
	}
	for _, a := range addrs {
		if !d.Policy.Permits(a) {
			return nil, fmt.Errorf("%w: %s resolves to %s", ErrDenied, host, a)
		}
	}
	dial := d.dial
	if dial == nil {
		timeout := d.Timeout
		if timeout == 0 {
			timeout = 10 * time.Second
		}
		nd := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
		dial = nd.DialContext
	}
	var errs []error
	for _, a := range addrs {
		c, err := dial(ctx, network, net.JoinHostPort(a.String(), port))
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

func (d *Dialer) resolve(ctx context.Context, network, host string) ([]netip.Addr, error) {
	if a, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{a.Unmap()}, nil
	}
	r := d.Resolver
	if r == nil {
		r = net.DefaultResolver
	}
	ipnet := "ip"
	switch network {
	case "tcp4":
		ipnet = "ip4"
	case "tcp6":
		ipnet = "ip6"
	}
	addrs, err := r.LookupNetIP(ctx, ipnet, host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("netguard: no addresses for %s", host)
	}
	for i := range addrs {
		addrs[i] = addrs[i].Unmap()
	}
	return addrs, nil
}
