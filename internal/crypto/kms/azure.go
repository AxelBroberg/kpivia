// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package kms

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/crypto"
)

const (
	azureAPIVersion = "7.4"
	azureWrapAlg    = "RSA-OAEP-256"
)

// azureKV wraps data keys with an RSA key in Azure Key Vault (wrapKey and
// unwrapKey). The wrapped value is stored together with the key version that
// wrapped it, so older versions keep unwrapping after the key is rotated.
// Authentication is a client secret, or the managed identity of the host when
// client_secret_file is empty.
type azureKV struct {
	id, vault, key string
	tokens         *tokenCache
	// loginBase and metadataBase are overridden in tests.
}

func newAzure(e Entry) (*azureKV, error) {
	if e.VaultURL == "" || e.Key == "" {
		return nil, errors.New("azurekv needs vault_url and key")
	}
	if err := requireHTTPS(e.VaultURL, "vault_url"); err != nil {
		return nil, err
	}
	tokens, err := azureTokens(e)
	if err != nil {
		return nil, err
	}
	return &azureKV{id: e.ID, vault: strings.TrimRight(e.VaultURL, "/"), key: e.Key, tokens: tokens}, nil
}

// azureTokens returns the token source for Key Vault: a client secret when
// client_secret_file is set, otherwise the host's managed identity.
func azureTokens(e Entry) (*tokenCache, error) {
	login := "https://login.microsoftonline.com"
	imds := "http://169.254.169.254"
	if e.Endpoint != "" {
		login, imds = e.Endpoint, e.Endpoint
	}
	var fetch func(context.Context) (string, time.Duration, error)
	if e.ClientSecretFile != "" {
		if e.TenantID == "" || e.ClientID == "" {
			return nil, errors.New("azurekv with client_secret_file needs tenant_id and client_id")
		}
		fetch = func(ctx context.Context) (string, time.Duration, error) {
			secret, err := readSecretFile(e.ClientSecretFile)
			if err != nil {
				return "", 0, err
			}
			form := url.Values{"grant_type": {"client_credentials"}, "client_id": {e.ClientID}, "client_secret": {secret}, "scope": {"https://vault.azure.net/.default"}}
			return postToken(ctx, login+"/"+url.PathEscape(e.TenantID)+"/oauth2/v2.0/token", form, nil)
		}
	} else {
		fetch = func(ctx context.Context) (string, time.Duration, error) {
			q := url.Values{"api-version": {"2018-02-01"}, "resource": {"https://vault.azure.net"}}
			if e.ClientID != "" {
				q.Set("client_id", e.ClientID)
			}
			return getToken(ctx, imds+"/metadata/identity/oauth2/token?"+q.Encode(), map[string]string{"Metadata": "true"})
		}
	}
	return &tokenCache{fetch: fetch}, nil
}

func (a *azureKV) ActiveKeyID() string { return a.id }

func (a *azureKV) call(ctx context.Context, path string, body, out any) error {
	tok, err := a.tokens.get(ctx)
	if err != nil {
		return err
	}
	return doJSON(ctx, "POST", a.vault+path+"?api-version="+azureAPIVersion, map[string]string{"Authorization": "Bearer " + tok}, body, out)
}

func (a *azureKV) Wrap(ctx context.Context, dek []byte) (string, []byte, error) {
	var out struct {
		Kid   string `json:"kid"`
		Value string `json:"value"`
	}
	err := a.call(ctx, "/keys/"+url.PathEscape(a.key)+"/wrapkey", map[string]string{"alg": azureWrapAlg, "value": base64.RawURLEncoding.EncodeToString(dek)}, &out)
	if err != nil {
		return "", nil, err
	}
	version := out.Kid[strings.LastIndex(out.Kid, "/")+1:]
	val, err := base64.RawURLEncoding.DecodeString(out.Value)
	if err != nil || version == "" || len(val) == 0 || strings.ContainsRune(version, 0) {
		return "", nil, errors.New("azure key vault returned an unexpected reply")
	}
	return a.id, append(append([]byte(version), 0), val...), nil
}

func (a *azureKV) Unwrap(ctx context.Context, keyID string, wrapped []byte) ([]byte, error) {
	if keyID != a.id {
		return nil, crypto.ErrUnknownKey
	}
	version, val, ok := bytes.Cut(wrapped, []byte{0})
	if !ok || len(version) == 0 || len(val) == 0 {
		return nil, crypto.ErrMalformed
	}
	var out struct {
		Value string `json:"value"`
	}
	path := "/keys/" + url.PathEscape(a.key) + "/" + url.PathEscape(string(version)) + "/unwrapkey"
	if err := a.call(ctx, path, map[string]string{"alg": azureWrapAlg, "value": base64.RawURLEncoding.EncodeToString(val)}, &out); err != nil {
		return nil, fmt.Errorf("azure key vault unwrap: %w", err)
	}
	dek, err := base64.RawURLEncoding.DecodeString(out.Value)
	if err != nil || len(dek) != crypto.KeySize {
		return nil, crypto.ErrDecrypt
	}
	return dek, nil
}
