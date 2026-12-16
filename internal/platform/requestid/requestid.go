// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package requestid stores and retrieves per-request correlation IDs.
//
// The HTTP server assigns an ID to every request (see httpserver.RequestID);
// logs, problem responses and, later, audit events carry it so that one user
// action can be traced across components.
package requestid

import (
	"context"
	"crypto/rand"
	"encoding/hex"
)

// Header is the HTTP header that carries the request ID.
const Header = "X-Request-ID"

// maxLen bounds IDs accepted from clients or proxies.
const maxLen = 128

type ctxKey struct{}

// NewContext returns a copy of ctx that carries id.
func NewContext(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the request ID stored in ctx, or "" if there is none.
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// New returns a random 128-bit ID encoded as 32 lowercase hex characters.
func New() string {
	var b [16]byte
	// crypto/rand.Read never returns an error (Go 1.24+); it crashes the
	// program irrecoverably if the OS randomness source fails.
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Valid reports whether id is safe to accept from an incoming request: 1 to
// 128 characters from [A-Za-z0-9._-]. Anything else is replaced, which
// prevents log injection through the header.
func Valid(id string) bool {
	if id == "" || len(id) > maxLen {
		return false
	}
	for i := range len(id) {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}
