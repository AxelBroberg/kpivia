// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package kms

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/crypto"
)

// vault wraps data keys with a HashiCorp Vault (or OpenBao) Transit key. The
// ciphertext Vault returns ("vault:v3:...") names the key version, so older
// versions keep unwrapping after the key is rotated in Vault.
type vault struct {
	id, base, mount, key, namespace, tokenFile string
}

func newVault(e Entry) (*vault, error) {
	if e.Address == "" || e.Key == "" || e.TokenFile == "" {
		return nil, errors.New("vault needs address, key and token_file")
	}
	if err := requireHTTPS(e.Address, "address"); err != nil {
		return nil, err
	}
	mount := strings.Trim(e.Mount, "/")
	if mount == "" {
		mount = "transit"
	}
	return &vault{id: e.ID, base: strings.TrimRight(e.Address, "/"), mount: mount, key: e.Key, namespace: e.Namespace, tokenFile: e.TokenFile}, nil
}

func (v *vault) ActiveKeyID() string { return v.id }

func (v *vault) call(ctx context.Context, op string, body, out any) error {
	// The token is read on every call so that Vault Agent can renew it.
	token, err := readSecretFile(v.tokenFile)
	if err != nil {
		return err
	}
	hdr := map[string]string{"X-Vault-Token": token}
	if v.namespace != "" {
		hdr["X-Vault-Namespace"] = v.namespace
	}
	u := fmt.Sprintf("%s/v1/%s/%s/%s", v.base, url.PathEscape(v.mount), op, url.PathEscape(v.key))
	return doJSON(ctx, "POST", u, hdr, body, out)
}

func (v *vault) Wrap(ctx context.Context, dek []byte) (string, []byte, error) {
	var out struct {
		Data struct {
			Ciphertext string `json:"ciphertext"`
		} `json:"data"`
	}
	err := v.call(ctx, "encrypt", map[string]string{"plaintext": base64.StdEncoding.EncodeToString(dek)}, &out)
	if err != nil {
		return "", nil, err
	}
	if !strings.HasPrefix(out.Data.Ciphertext, "vault:v") {
		return "", nil, errors.New("vault returned an unexpected ciphertext")
	}
	return v.id, []byte(out.Data.Ciphertext), nil
}

func (v *vault) Unwrap(ctx context.Context, keyID string, wrapped []byte) ([]byte, error) {
	if keyID != v.id {
		return nil, crypto.ErrUnknownKey
	}
	var out struct {
		Data struct {
			Plaintext string `json:"plaintext"`
		} `json:"data"`
	}
	if err := v.call(ctx, "decrypt", map[string]string{"ciphertext": string(wrapped)}, &out); err != nil {
		return nil, err
	}
	dek, err := base64.StdEncoding.DecodeString(out.Data.Plaintext)
	if err != nil || len(dek) != crypto.KeySize {
		return nil, crypto.ErrDecrypt
	}
	return dek, nil
}
