// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package crypto encrypts secrets that Kpivia stores in its metadata
// database (data source credentials, OIDC client secrets, TOTP seeds, SMTP
// passwords) with AES-256-GCM envelope encryption.
//
// Every call to Encrypt generates a fresh 256-bit data encryption key (DEK),
// seals the plaintext with it and wraps the DEK with a key encryption key
// (KEK) supplied by a KEKProvider. The ciphertext carries the KEK's ID and the
// wrapped DEK, so that:
//
//   - KEKs can be rotated without downtime: add a new key in front of the
//     keyring, restart, then run `kpivia keys rotate`, which re-wraps the DEK
//     of every stored value (Rewrap) without decrypting the data itself;
//   - old KEKs remain usable for decryption until rotation has finished, after
//     which they can be removed from the keyring.
//
// Callers pass associated data (AAD) that binds a ciphertext to its context,
// for example "datasource:<id>:password". A value copied to another row or
// column then fails to decrypt. The AAD is not stored.
//
// Ciphertext layout (version 1):
//
//	0x01 | len(keyID) u8 | keyID | len(wrappedDEK) u16 | wrappedDEK | nonce(12) | sealed data
//
// The wrapped DEK is AES-256-GCM(KEK, DEK) with nonce prepended and the key
// ID as associated data; the sealed data is AES-256-GCM(DEK, plaintext) with
// associated data 0x01 || AAD.
//
// The only KEK provider so far is Keyring (keys from the environment or a
// file). HashiCorp Vault Transit and cloud KMS providers implement the same
// KEKProvider interface.
package crypto
