// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"strings"
)

// Recovery codes: 10 per user, each 80 bits of entropy (16 characters of
// Crockford Base32 shown in groups of four). Only the SHA-256 of the
// normalised code is stored; a fast hash is sufficient because the codes are
// random and not guessable.
const (
	recoveryCodeCount = 10
	recoveryCodeBytes = 10
)

// crockford is Crockford's Base32 alphabet (no I, L, O, U).
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// newRecoveryCode returns a random code formatted as "XXXX-XXXX-XXXX-XXXX".
func newRecoveryCode() (string, error) {
	b := make([]byte, recoveryCodeBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	// 10 bytes = 80 bits = 16 groups of 5 bits.
	var sb strings.Builder
	var acc uint32
	var bits uint
	n := 0
	for _, v := range b {
		acc = acc<<8 | uint32(v)
		bits += 8
		for bits >= 5 {
			bits -= 5
			sb.WriteByte(crockford[(acc>>bits)&31])
			n++
			if n%4 == 0 && n < 16 {
				sb.WriteByte('-')
			}
		}
	}
	return sb.String(), nil
}

// normaliseRecoveryCode upper-cases a code, drops separators and maps the
// letters Crockford treats as look-alikes (O, I, L) to digits.
func normaliseRecoveryCode(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch r {
		case ' ', '-', '\t', '\n', '\r':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// recoveryHash is what is stored for a code.
func recoveryHash(code string) []byte {
	h := sha256.Sum256([]byte(normaliseRecoveryCode(code)))
	return h[:]
}

// looksLikeRecoveryCode reports whether s is plausibly a recovery code, so
// that obvious garbage does not reach the database.
func looksLikeRecoveryCode(s string) bool {
	n := normaliseRecoveryCode(s)
	if len(n) != 16 {
		return false
	}
	for _, r := range n {
		if !strings.ContainsRune(crockford, r) {
			return false
		}
	}
	return true
}
