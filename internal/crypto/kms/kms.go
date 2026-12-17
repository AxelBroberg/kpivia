// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package kms provides key encryption key (KEK) providers backed by external
// key management services: HashiCorp Vault Transit, AWS KMS, Azure Key Vault
// and GCP Cloud KMS. The data key never leaves Kpivia unwrapped: only the
// 32-byte data key of each secret is sent to the service to be wrapped, and
// the KEK itself never leaves the service.
//
// Providers are configured by a JSON array (KPIVIA_ENCRYPTION_PROVIDERS).
// Each entry has an "id", which is stored with every ciphertext, and a
// "type". The first entry is active; later ones only unwrap. To rotate, put a
// new entry (a new ID, naming a new key, or the same key after rotating it at
// the service) first and run `kpivia keys rotate`; data keys are then
// re-wrapped without touching the sealed data.
package kms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/crypto"
)

// Entry is one configured provider. Fields not used by a type must be empty.
// Secrets are read from files, never given inline.
type Entry struct {
	ID   string `json:"id"`
	Type string `json:"type"` // vault, awskms, azurekv or gcpkms

	// Vault Transit.
	Address   string `json:"address,omitempty"`    // https://vault.example.com:8200
	Mount     string `json:"mount,omitempty"`      // transit mount path, default "transit"
	Key       string `json:"key,omitempty"`        // transit key name (also the Azure key name)
	Namespace string `json:"namespace,omitempty"`  // Vault Enterprise namespace
	TokenFile string `json:"token_file,omitempty"` // file holding the Vault token (for example written by Vault Agent)

	// AWS KMS.
	Region   string `json:"region,omitempty"`
	KeyARN   string `json:"key_arn,omitempty"` // key ID, ARN or alias
	Endpoint string `json:"endpoint,omitempty"`

	// Azure Key Vault. The key must be an RSA key that permits wrapKey and
	// unwrapKey.
	VaultURL         string `json:"vault_url,omitempty"` // https://name.vault.azure.net
	TenantID         string `json:"tenant_id,omitempty"`
	ClientID         string `json:"client_id,omitempty"`
	ClientSecretFile string `json:"client_secret_file,omitempty"` // empty: managed identity

	// GCP Cloud KMS.
	Project         string `json:"project,omitempty"`          // GCP Secret Manager project (secret stores only)
	KeyName         string `json:"key_name,omitempty"`         // projects/P/locations/L/keyRings/R/cryptoKeys/K
	CredentialsFile string `json:"credentials_file,omitempty"` // service account key; empty: metadata server
}

// Load builds the provider for the JSON array in providersJSON, followed by
// the decrypt-only local keyring if there is one. It returns ErrNoKeys-like
// errors from the crypto package when nothing is configured.
func Load(ctx context.Context, providersJSON string, ring crypto.KEKProvider) (crypto.KEKProvider, error) {
	if strings.TrimSpace(providersJSON) == "" {
		if ring == nil {
			return nil, crypto.ErrNoKeys
		}
		return ring, nil
	}
	var entries []Entry
	dec := json.NewDecoder(strings.NewReader(providersJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entries); err != nil {
		return nil, fmt.Errorf("KPIVIA_ENCRYPTION_PROVIDERS: %w", err)
	}
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.ID
	}
	if err := crypto.CheckDistinctKeyIDs(ids); err != nil {
		return nil, fmt.Errorf("KPIVIA_ENCRYPTION_PROVIDERS: %w", err)
	}
	providers := make([]crypto.KEKProvider, 0, len(entries)+1)
	for _, e := range entries {
		p, err := New(ctx, e)
		if err != nil {
			return nil, fmt.Errorf("encryption provider %q: %w", e.ID, err)
		}
		providers = append(providers, p)
	}
	if ring != nil {
		providers = append(providers, decryptOnly{ring})
	}
	return crypto.NewMulti(providers...)
}

// New builds the provider for one entry.
func New(ctx context.Context, e Entry) (crypto.KEKProvider, error) {
	if err := crypto.ValidateKeyID(e.ID); err != nil {
		return nil, err
	}
	switch e.Type {
	case "vault":
		return newVault(e)
	case "awskms":
		return newAWS(ctx, e)
	case "azurekv":
		return newAzure(e)
	case "gcpkms":
		return newGCP(e)
	default:
		return nil, fmt.Errorf("unknown type %q (want vault, awskms, azurekv or gcpkms)", e.Type)
	}
}

// decryptOnly makes the local keyring unwrap-only behind an external active
// provider: its ActiveKeyID is never used because Multi wraps with the first.
type decryptOnly struct{ crypto.KEKProvider }

// callTimeout bounds every request to a key service.
const callTimeout = 15 * time.Second

// maxResponse bounds what is read from a key service.
const maxResponse = 1 << 20

var httpClient = &http.Client{Timeout: callTimeout}

// doJSON sends body as JSON and decodes a JSON reply into out. Errors never
// include request bodies or tokens; the reply's body is not echoed either.
func doJSON(ctx context.Context, method, url string, hdr map[string]string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req) //nolint:gosec // operator-configured key service address
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, hostOf(req), errors.Unwrap(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return &StatusError{Host: hostOf(req), Status: resp.StatusCode}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func hostOf(r *http.Request) string { return r.URL.Host }

// StatusError is a non-2xx reply from a key service.
type StatusError struct {
	Host   string
	Status int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("key service %s answered HTTP %d", e.Host, e.Status)
}

// readSecretFile returns the trimmed content of path.
func readSecretFile(path string) (string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // operator-supplied path
	if err != nil {
		return "", fmt.Errorf("read secret file: %w", err)
	}
	defer clear(b)
	s := strings.TrimSpace(string(b))
	if s == "" {
		return "", fmt.Errorf("secret file %s is empty", path)
	}
	return s, nil
}

func requireHTTPS(raw, what string) error {
	if !strings.HasPrefix(raw, "https://") && !strings.HasPrefix(raw, "http://127.0.0.1") && !strings.HasPrefix(raw, "http://localhost") {
		return fmt.Errorf("%s must be an https:// URL", what)
	}
	return nil
}

// LoadConfigured builds the KEK provider from the three encryption settings:
// the inline keyring, the keyring file and the external providers. With
// providers, the keyring is optional and only decrypts.
func LoadConfigured(ctx context.Context, inlineKeys, keysFile, providersJSON string) (crypto.KEKProvider, error) {
	ring, err := crypto.LoadKeyring(inlineKeys, keysFile)
	switch {
	case err == nil:
		return Load(ctx, providersJSON, ring)
	case errors.Is(err, crypto.ErrNoKeys) && strings.TrimSpace(providersJSON) != "":
		return Load(ctx, providersJSON, nil)
	default:
		return nil, err
	}
}
