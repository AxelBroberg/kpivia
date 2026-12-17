// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package crypto

import (
	"context"
	"errors"
	"fmt"
)

// Multi is a KEKProvider that wraps with the active provider and unwraps with
// whichever provider knows the key ID. It lets a deployment keep older keys
// (for example the local keyring) as decrypt-only while a KMS holds the active
// key, which is how keys move between providers and how `kpivia keys rotate`
// re-wraps data keys onto a new key.
type Multi struct {
	active    KEKProvider
	providers []KEKProvider
}

var _ KEKProvider = (*Multi)(nil)

// NewMulti returns a Multi whose active key is that of the first provider.
// Later providers are only used to unwrap.
func NewMulti(providers ...KEKProvider) (*Multi, error) {
	if len(providers) == 0 {
		return nil, ErrNoKeys
	}
	return &Multi{active: providers[0], providers: providers}, nil
}

// ActiveKeyID implements KEKProvider.
func (m *Multi) ActiveKeyID() string { return m.active.ActiveKeyID() }

// Wrap implements KEKProvider.
func (m *Multi) Wrap(ctx context.Context, dek []byte) (string, []byte, error) {
	return m.active.Wrap(ctx, dek)
}

// Unwrap implements KEKProvider. Each provider is asked in order; those that
// do not know keyID answer ErrUnknownKey and the next is tried.
func (m *Multi) Unwrap(ctx context.Context, keyID string, wrapped []byte) ([]byte, error) {
	for _, p := range m.providers {
		dek, err := p.Unwrap(ctx, keyID, wrapped)
		if errors.Is(err, ErrUnknownKey) {
			continue
		}
		return dek, err
	}
	return nil, ErrUnknownKey
}

// CheckDistinctKeyIDs is a helper for loaders: it returns an error naming the
// first duplicated ID in ids.
func CheckDistinctKeyIDs(ids []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		if err := ValidateKeyID(id); err != nil {
			return err
		}
		if seen[id] {
			return fmt.Errorf("crypto: duplicate key ID %q", id)
		}
		seen[id] = true
	}
	return nil
}
