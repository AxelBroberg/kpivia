// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// newToken returns a random 256-bit token, base64url without padding, and
// its SHA-256 for storage.
func newToken() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails (crypto/rand panics instead)
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, hashToken(t)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

// csrfToken derives the CSRF token of a session from its token, so it need
// not be stored: an attacker who cannot read the cookie cannot compute it.
func csrfToken(sessionToken string) string {
	h := sha256.Sum256([]byte("kpivia-csrf-v1:" + sessionToken))
	return base64.RawURLEncoding.EncodeToString(h[:])
}
