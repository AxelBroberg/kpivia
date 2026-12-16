// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package crypto

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Keyring is a KEKProvider backed by AES-256 keys held in memory, loaded
// from KPIVIA_ENCRYPTION_KEYS or KPIVIA_ENCRYPTION_KEYS_FILE.
//
// The keyring text lists entries "id:base64key" separated by commas or new
// lines; blank lines and lines starting with '#' are ignored. The first entry
// is the active key used for new ciphertexts; the others only decrypt. Keys
// are 32 random bytes in standard or URL-safe base64, as printed by
// `kpivia keys generate`.
type Keyring struct {
	active string
	aeads  map[string]cipher.AEAD
}

var _ KEKProvider = (*Keyring)(nil)

// ErrNoKeys is returned when no encryption keys are configured.
var ErrNoKeys = errors.New("no encryption keys configured: set KPIVIA_ENCRYPTION_KEYS or KPIVIA_ENCRYPTION_KEYS_FILE (generate a key with `kpivia keys generate`)")

// LoadKeyring builds a keyring from the inline keys or, if empty, from the
// file at path. It returns ErrNoKeys if both are empty.
func LoadKeyring(inline, path string) (*Keyring, error) {
	switch {
	case inline != "" && path != "":
		return nil, errors.New("set only one of KPIVIA_ENCRYPTION_KEYS and KPIVIA_ENCRYPTION_KEYS_FILE")
	case inline != "":
		return ParseKeyring(inline)
	case path != "":
		b, err := os.ReadFile(path) //nolint:gosec // operator-supplied path
		if err != nil {
			return nil, fmt.Errorf("read encryption keys file: %w", err)
		}
		defer clear(b)
		return ParseKeyring(string(b))
	default:
		return nil, ErrNoKeys
	}
}

// ParseKeyring parses keyring text (see Keyring). Error messages never
// include key material.
func ParseKeyring(text string) (*Keyring, error) {
	k := &Keyring{aeads: map[string]cipher.AEAD{}}
	fields := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' })
	for i, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" || strings.HasPrefix(f, "#") {
			continue
		}
		id, enc, ok := strings.Cut(f, ":")
		if !ok {
			return nil, fmt.Errorf("encryption key entry %d: expected id:base64key", i+1)
		}
		id = strings.TrimSpace(id)
		if err := ValidateKeyID(id); err != nil {
			return nil, fmt.Errorf("encryption key entry %d: %w", i+1, err)
		}
		if _, dup := k.aeads[id]; dup {
			return nil, fmt.Errorf("encryption key entry %d: duplicate key ID %q", i+1, id)
		}
		key, err := decodeKey(strings.TrimSpace(enc))
		if err != nil {
			return nil, fmt.Errorf("encryption key %q: %w", id, err)
		}
		aead, err := newGCM(key)
		clear(key)
		if err != nil {
			return nil, err
		}
		k.aeads[id] = aead
		if k.active == "" {
			k.active = id
		}
	}
	if k.active == "" {
		return nil, ErrNoKeys
	}
	return k, nil
}

func decodeKey(s string) ([]byte, error) {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			if len(b) != KeySize {
				clear(b)
				return nil, fmt.Errorf("must decode to %d bytes, got %d", KeySize, len(b))
			}
			return b, nil
		}
	}
	return nil, errors.New("not valid base64")
}

// ActiveKeyID implements KEKProvider.
func (k *Keyring) ActiveKeyID() string { return k.active }

// KeyIDs returns the IDs in the keyring, active first.
func (k *Keyring) KeyIDs() []string {
	ids := []string{k.active}
	for id := range k.aeads {
		if id != k.active {
			ids = append(ids, id)
		}
	}
	return ids
}

// Wrap implements KEKProvider.
func (k *Keyring) Wrap(_ context.Context, dek []byte) (string, []byte, error) {
	aead := k.aeads[k.active]
	nonce := make([]byte, nonceSize, nonceSize+len(dek)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return "", nil, err
	}
	return k.active, aead.Seal(nonce, nonce, dek, wrapAAD(k.active)), nil
}

// Unwrap implements KEKProvider.
func (k *Keyring) Unwrap(_ context.Context, keyID string, wrapped []byte) ([]byte, error) {
	aead, ok := k.aeads[keyID]
	if !ok {
		return nil, ErrUnknownKey
	}
	if len(wrapped) < nonceSize+aead.Overhead() {
		return nil, ErrMalformed
	}
	dek, err := aead.Open(nil, wrapped[:nonceSize], wrapped[nonceSize:], wrapAAD(keyID))
	if err != nil {
		return nil, ErrDecrypt
	}
	return dek, nil
}

func wrapAAD(keyID string) []byte { return []byte("kpivia-dek-v1:" + keyID) }

// GenerateKeyEntry returns a new keyring entry "id:base64key" with a random
// key. An empty id defaults to "k" followed by the current UTC time.
func GenerateKeyEntry(id string) (string, error) {
	if id == "" {
		id = "k" + time.Now().UTC().Format("20060102T150405Z")
	}
	if err := ValidateKeyID(id); err != nil {
		return "", err
	}
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	defer clear(key)
	return id + ":" + base64.StdEncoding.EncodeToString(key), nil
}
