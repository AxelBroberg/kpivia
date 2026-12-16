// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package netguard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
)

func TestPolicyPermits(t *testing.T) {
	deny, err := ParsePrefixes([]string{"10.9.0.0/16", "192.0.2.7"})
	if err != nil {
		t.Fatal(err)
	}
	allow, err := ParsePrefixes([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		policy Policy
		addr   string
		want   bool
	}{
		{"public", Policy{}, "203.0.113.5", true},
		{"loopback", Policy{}, "127.0.0.1", true},
		{"private", Policy{}, "10.1.2.3", true},
		{"metadata", Policy{}, "169.254.169.254", false},
		{"metadata mapped", Policy{}, "::ffff:169.254.169.254", false},
		{"alibaba metadata", Policy{}, "100.100.100.200", false},
		{"aws v6 metadata", Policy{}, "fd00:ec2::254", false},
		{"link-local v6", Policy{}, "fe80::1", false},
		{"unspecified", Policy{}, "0.0.0.0", false},
		{"configured deny", Policy{Deny: deny}, "10.9.1.1", false},
		{"configured deny single", Policy{Deny: deny}, "192.0.2.7", false},
		{"allow list hit", Policy{Allow: allow}, "10.1.1.1", true},
		{"allow list miss", Policy{Allow: allow}, "203.0.113.5", false},
		{"deny beats allow", Policy{Allow: allow, Deny: deny}, "10.9.0.1", false},
		{"allow cannot open metadata", Policy{Allow: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}}, "169.254.169.254", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.policy.Permits(netip.MustParseAddr(tt.addr)); got != tt.want {
				t.Errorf("Permits(%s) = %v, want %v", tt.addr, got, tt.want)
			}
		})
	}
}

func TestParsePrefixesRejectsGarbage(t *testing.T) {
	if _, err := ParsePrefixes([]string{"not-an-ip"}); err == nil {
		t.Fatal("want error")
	}
}

type fakeResolver map[string][]netip.Addr

func (f fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	return f[host], nil
}

func TestDialerChecksEveryResolvedAddress(t *testing.T) {
	var dialled []string
	d := &Dialer{
		Resolver: fakeResolver{
			"db.example":     {netip.MustParseAddr("203.0.113.5")},
			"rebind.example": {netip.MustParseAddr("203.0.113.5"), netip.MustParseAddr("169.254.169.254")},
		},
		dial: func(_ context.Context, _, address string) (net.Conn, error) {
			dialled = append(dialled, address)
			c1, c2 := net.Pipe()
			_ = c2.Close()
			return c1, nil
		},
	}
	ctx := context.Background()
	c, err := d.DialContext(ctx, "tcp", "db.example:5432")
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	if len(dialled) != 1 || dialled[0] != "203.0.113.5:5432" {
		t.Fatalf("dialled %v; want the vetted IP", dialled)
	}
	if _, err := d.DialContext(ctx, "tcp", "rebind.example:5432"); !errors.Is(err, ErrDenied) {
		t.Fatalf("err = %v, want ErrDenied", err)
	}
	if _, err := d.DialContext(ctx, "tcp", "169.254.169.254:80"); !errors.Is(err, ErrDenied) {
		t.Fatalf("err = %v, want ErrDenied", err)
	}
	if _, err := d.DialContext(ctx, "udp", "203.0.113.5:53"); err == nil {
		t.Fatal("udp must be refused")
	}
	if len(dialled) != 1 {
		t.Fatalf("denied destinations were dialled: %v", dialled)
	}
}

func TestPolicyDenyPrivate(t *testing.T) {
	p := Policy{DenyPrivate: true, PrivateAllow: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16"), netip.MustParsePrefix("169.254.0.0/16")}}
	for addr, want := range map[string]bool{
		"10.1.2.3": true, "10.2.0.1": false, "127.0.0.1": false, "::1": false, "192.168.0.1": false,
		"169.254.169.254": false, // AlwaysDenied beats the allow list
		"8.8.8.8":         true,
	} {
		if got := p.Permits(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Permits(%s) = %v, want %v", addr, got, want)
		}
	}
	if !(Policy{}).Permits(netip.MustParseAddr("127.0.0.1")) {
		t.Error("zero policy must stay permissive for data sources")
	}
}
