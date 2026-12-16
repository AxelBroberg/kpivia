// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package passwords hashes and checks local account passwords.
//
// Hashes use Argon2id with OWASP's recommended parameters, encoded in the
// PHC string format so that parameters can be raised later: Verify reports
// when a stored hash should be upgraded. The Policy follows NIST SP 800-63B:
// length over composition rules, no truncation, and rejection of common,
// breached or context-specific passwords.
package passwords

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Params are Argon2id cost parameters.
type Params struct {
	Memory  uint32 // KiB
	Time    uint32
	Threads uint8
	KeyLen  uint32
	SaltLen int
}

// DefaultParams follow the OWASP Password Storage Cheat Sheet (m=19 MiB,
// t=2, p=1).
var DefaultParams = Params{Memory: 19 * 1024, Time: 2, Threads: 1, KeyLen: 32, SaltLen: 16}

// ErrMismatch is returned by Verify when the password is wrong.
var ErrMismatch = errors.New("passwords: mismatch")

// Hasher hashes and verifies passwords. It bounds the number of concurrent
// hash computations, since each one holds Params.Memory of RAM: requests
// beyond the limit wait (or give up when their context ends).
type Hasher struct {
	params Params
	sem    chan struct{}
	// dummy is a well-formed hash of nothing, used by Burn.
	dummy string
}

// NewHasher returns a Hasher allowing at most concurrency parallel hashes.
func NewHasher(p Params, concurrency int) *Hasher {
	if concurrency < 1 {
		concurrency = 1
	}
	salt, key := make([]byte, p.SaltLen), make([]byte, p.KeyLen)
	_, _ = rand.Read(salt)
	_, _ = rand.Read(key)
	return &Hasher{params: p, sem: make(chan struct{}, concurrency), dummy: encode(p, salt, key)}
}

func (h *Hasher) acquire(ctx context.Context) error {
	select {
	case h.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Hasher) release() { <-h.sem }

// Hash returns the PHC-encoded Argon2id hash of password.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, h.params.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, h.params.Time, h.params.Memory, h.params.Threads, h.params.KeyLen)
	h.release()
	return encode(h.params, salt, key), nil
}

// Verify checks password against a PHC-encoded hash. It returns ErrMismatch
// for a wrong password and reports whether the hash uses weaker parameters
// than the Hasher's and should be replaced.
func (h *Hasher) Verify(ctx context.Context, encoded, password string) (rehash bool, err error) {
	p, salt, key, err := decode(encoded)
	if err != nil {
		return false, err
	}
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, uint32(len(key))) //nolint:gosec // decode bounds len(key)
	h.release()
	if subtle.ConstantTimeCompare(got, key) != 1 {
		return false, ErrMismatch
	}
	rehash = p.Memory < h.params.Memory || p.Time < h.params.Time || p.Threads < h.params.Threads || len(key) < int(h.params.KeyLen)
	return rehash, nil
}

// Burn spends the same time as a Verify that fails. Sign-in calls it for
// unknown accounts so that response times do not reveal which emails exist.
func (h *Hasher) Burn(ctx context.Context, password string) {
	if h.dummy == "" {
		return
	}
	_, _ = h.Verify(ctx, h.dummy, password)
}

func encode(p Params, salt, key []byte) string {
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.Memory, p.Time, p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

func decode(s string) (Params, []byte, []byte, error) {
	var p Params
	parts := strings.Split(s, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return p, nil, nil, errors.New("passwords: unsupported hash format")
	}
	var v int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return p, nil, nil, errors.New("passwords: unsupported argon2 version")
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return p, nil, nil, errors.New("passwords: malformed parameters")
	}
	if p.Memory < 8 || p.Memory > 4<<20 || p.Time < 1 || p.Time > 100 || p.Threads < 1 {
		return p, nil, nil, errors.New("passwords: parameters out of range")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return p, nil, nil, errors.New("passwords: malformed salt")
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) < 16 || len(key) > 128 {
		return p, nil, nil, errors.New("passwords: malformed hash")
	}
	return p, salt, key, nil
}
