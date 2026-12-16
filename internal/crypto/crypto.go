// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package crypto

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
)

// KeySize is the size in bytes of KEKs and DEKs (AES-256).
const KeySize = 32

const (
	version1  = byte(0x01)
	nonceSize = 12
	// maxKeyIDLen bounds key IDs so that they fit the one-byte length field.
	maxKeyIDLen = 64
)

// Errors returned by Decrypt and Rewrap. They deliberately carry no detail
// about which check failed.
var (
	// ErrMalformed means the input is not a Kpivia ciphertext.
	ErrMalformed = errors.New("crypto: malformed ciphertext")
	// ErrUnknownKey means the ciphertext was encrypted under a KEK that is not
	// in the keyring.
	ErrUnknownKey = errors.New("crypto: unknown key encryption key")
	// ErrDecrypt means authentication failed: wrong key, wrong associated data
	// or tampered ciphertext.
	ErrDecrypt = errors.New("crypto: decryption failed")
)

// KEKProvider wraps and unwraps data encryption keys with key encryption
// keys. Implementations must be safe for concurrent use.
type KEKProvider interface {
	// ActiveKeyID returns the ID of the key that Wrap uses.
	ActiveKeyID() string
	// Wrap encrypts dek with the active key and returns that key's ID.
	Wrap(ctx context.Context, dek []byte) (keyID string, wrapped []byte, err error)
	// Unwrap decrypts a DEK wrapped by the key keyID. It returns
	// ErrUnknownKey if the provider does not know keyID.
	Unwrap(ctx context.Context, keyID string, wrapped []byte) ([]byte, error)
}

// Service encrypts and decrypts secrets. It is safe for concurrent use.
type Service struct {
	kek KEKProvider
}

// NewService returns a Service that wraps data keys with kek.
func NewService(kek KEKProvider) *Service {
	return &Service{kek: kek}
}

// ActiveKeyID returns the ID of the KEK used for new ciphertexts.
func (s *Service) ActiveKeyID() string { return s.kek.ActiveKeyID() }

// MaxPlaintextSize bounds what Encrypt seals: secrets are small, and the
// bound keeps the ciphertext size computation far from overflow.
const MaxPlaintextSize = 16 << 20

// Encrypt seals plaintext under a fresh data key bound to aad.
func (s *Service) Encrypt(ctx context.Context, plaintext, aad []byte) ([]byte, error) {
	if len(plaintext) > MaxPlaintextSize {
		return nil, fmt.Errorf("crypto: plaintext of %d bytes exceeds %d", len(plaintext), MaxPlaintextSize)
	}
	dek := make([]byte, KeySize)
	if _, err := rand.Read(dek); err != nil {
		return nil, fmt.Errorf("crypto: generate data key: %w", err)
	}
	defer clear(dek)

	keyID, wrapped, err := s.kek.Wrap(ctx, dek)
	if err != nil {
		return nil, fmt.Errorf("crypto: wrap data key: %w", err)
	}
	header, err := encodeHeader(keyID, wrapped)
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(dek)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(header), len(header)+nonceSize+len(plaintext)+gcm.Overhead())
	copy(out, header)
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("crypto: generate nonce: %w", err)
	}
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, plaintext, dataAAD(aad)), nil
}

// Decrypt opens a ciphertext produced by Encrypt with the same aad.
func (s *Service) Decrypt(ctx context.Context, ciphertext, aad []byte) ([]byte, error) {
	p, err := parse(ciphertext)
	if err != nil {
		return nil, err
	}
	dek, err := s.kek.Unwrap(ctx, p.keyID, p.wrapped)
	if err != nil {
		return nil, err
	}
	defer clear(dek)
	gcm, err := newGCM(dek)
	if err != nil {
		return nil, err
	}
	if len(p.body) < nonceSize+gcm.Overhead() {
		return nil, ErrMalformed
	}
	plaintext, err := gcm.Open(nil, p.body[:nonceSize], p.body[nonceSize:], dataAAD(aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}

// Rewrap re-wraps the data key of ciphertext with the active KEK, leaving the
// sealed data untouched. It returns the input and false if the ciphertext
// already uses the active key.
func (s *Service) Rewrap(ctx context.Context, ciphertext []byte) ([]byte, bool, error) {
	p, err := parse(ciphertext)
	if err != nil {
		return nil, false, err
	}
	if p.keyID == s.kek.ActiveKeyID() {
		return ciphertext, false, nil
	}
	dek, err := s.kek.Unwrap(ctx, p.keyID, p.wrapped)
	if err != nil {
		return nil, false, err
	}
	defer clear(dek)
	keyID, wrapped, err := s.kek.Wrap(ctx, dek)
	if err != nil {
		return nil, false, fmt.Errorf("crypto: wrap data key: %w", err)
	}
	header, err := encodeHeader(keyID, wrapped)
	if err != nil {
		return nil, false, err
	}
	out := make([]byte, 0, len(header)+len(p.body))
	out = append(out, header...)
	return append(out, p.body...), true, nil
}

// KeyID returns the ID of the KEK that wrapped ciphertext's data key.
func KeyID(ciphertext []byte) (string, error) {
	p, err := parse(ciphertext)
	if err != nil {
		return "", err
	}
	return p.keyID, nil
}

type parsed struct {
	keyID   string
	wrapped []byte
	body    []byte // nonce || sealed data
}

func parse(b []byte) (parsed, error) {
	if len(b) < 2 || b[0] != version1 {
		return parsed{}, ErrMalformed
	}
	n := int(b[1])
	b = b[2:]
	if n == 0 || len(b) < n+2 {
		return parsed{}, ErrMalformed
	}
	keyID := string(b[:n])
	b = b[n:]
	m := int(binary.BigEndian.Uint16(b))
	b = b[2:]
	if m == 0 || len(b) < m {
		return parsed{}, ErrMalformed
	}
	return parsed{keyID: keyID, wrapped: b[:m], body: b[m:]}, nil
}

func encodeHeader(keyID string, wrapped []byte) ([]byte, error) {
	if err := ValidateKeyID(keyID); err != nil {
		return nil, err
	}
	if len(wrapped) == 0 || len(wrapped) > 0xffff {
		return nil, fmt.Errorf("crypto: wrapped data key has invalid length %d", len(wrapped))
	}
	h := make([]byte, 0, 2+len(keyID)+2+len(wrapped))
	h = append(h, version1, byte(len(keyID))) //nolint:gosec // ValidateKeyID bounds it to 64
	h = append(h, keyID...)
	h = binary.BigEndian.AppendUint16(h, uint16(len(wrapped))) //nolint:gosec // length checked above
	return append(h, wrapped...), nil
}

func dataAAD(aad []byte) []byte {
	out := make([]byte, 0, 1+len(aad))
	out = append(out, version1)
	return append(out, aad...)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("crypto: %w", err)
	}
	return cipher.NewGCM(block)
}

// ValidateKeyID checks that id is 1 to 64 characters from [A-Za-z0-9._-].
func ValidateKeyID(id string) error {
	if id == "" || len(id) > maxKeyIDLen {
		return fmt.Errorf("crypto: key ID must be 1 to %d characters", maxKeyIDLen)
	}
	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return fmt.Errorf("crypto: key ID %q may only contain letters, digits, '.', '_' and '-'", id)
		}
	}
	return nil
}
