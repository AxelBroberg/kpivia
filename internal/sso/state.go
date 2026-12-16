// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package sso

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
)

// newSecret returns 32 random bytes, base64url-encoded: used for the state
// and the nonce of a login.
func newSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashState is what is stored of a state value: a database leak must not
// reveal pending logins.
func hashState(state string) []byte {
	h := sha256.Sum256([]byte(state))
	return h[:]
}

// sameState compares the state of the callback URL with the one in the
// browser's cookie in constant time. Both must be non-empty.
func sameState(cookie, query string) bool {
	if cookie == "" || query == "" || len(query) > 128 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie), []byte(query)) == 1
}

// sameNonce compares the ID token's nonce with the stored one.
func sameNonce(token, stored string) bool {
	if token == "" || stored == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(stored)) == 1
}
