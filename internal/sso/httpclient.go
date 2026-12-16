// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/datasource/netguard"
)

const (
	// maxResponseBytes bounds every response from an identity provider
	// (discovery documents, key sets, token responses).
	maxResponseBytes = 1 << 20
	requestTimeout   = 15 * time.Second
	maxRedirects     = 3
)

var errResponseTooLarge = errors.New("sso: identity provider response too large")

// checkURL accepts https URLs, and http URLs only for loopback hosts, so
// that tests and CI can use a local container. It never echoes the URL.
func checkURL(u *url.URL) error {
	if u == nil || u.Host == "" || u.User != nil || u.Hostname() == "" {
		return errors.New("not an absolute URL without credentials")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopbackHost(u.Hostname()) {
			return nil
		}
		return errors.New("must use https (http is allowed only for localhost)")
	default:
		return errors.New("must use https")
	}
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// guardTransport refuses non-https requests (except to loopback) before
// they leave, including the endpoints named in a discovery document, and
// limits response sizes.
type guardTransport struct {
	base http.RoundTripper
}

func (t guardTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := checkURL(req.URL); err != nil {
		return nil, fmt.Errorf("sso: blocked request: %w", err)
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.ContentLength > maxResponseBytes {
		_ = resp.Body.Close()
		return nil, errResponseTooLarge
	}
	resp.Body = &limitedBody{rc: resp.Body, left: maxResponseBytes}
	return resp, nil
}

// limitedBody fails, instead of silently truncating, past its limit.
type limitedBody struct {
	rc   io.ReadCloser
	left int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		var one [1]byte
		if n, _ := b.rc.Read(one[:]); n > 0 {
			return 0, errResponseTooLarge
		}
		return 0, io.EOF
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.rc.Read(p)
	b.left -= int64(n)
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }

// EgressPolicy is the destination policy of identity provider traffic
// (OIDC discovery, key sets, token and userinfo endpoints, SAML metadata):
// loopback, private, link-local and metadata addresses are refused, except
// the ranges an operator allows with KPIVIA_SSO_EGRESS_ALLOW for an
// identity provider on the internal network. Link-local and metadata
// addresses are refused even then.
func EgressPolicy(allow []netip.Prefix) netguard.Policy {
	return netguard.Policy{DenyPrivate: true, PrivateAllow: allow}
}

// newHTTPClient returns the client for all identity provider traffic: it
// dials only addresses the egress policy permits (see EgressPolicy;
// no link-local or cloud metadata addresses ever, DNS answers pinned between check and connect), uses
// no proxy from the environment, has hard timeouts and follows few redirects.
func newHTTPClient(allow []netip.Prefix) *http.Client {
	d := &netguard.Dialer{Timeout: 5 * time.Second, Policy: EgressPolicy(allow)}
	tr := &http.Transport{
		DialContext:            d.DialContext,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  10 * time.Second,
		MaxIdleConns:           10,
		IdleConnTimeout:        30 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	}
	return &http.Client{
		Transport: guardTransport{base: tr},
		Timeout:   requestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("sso: too many redirects")
			}
			return checkURL(req.URL)
		},
	}
}
