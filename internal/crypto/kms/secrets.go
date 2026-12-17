// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package kms

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// RefPrefix starts a secret reference: "secretref:<store-id>:<name>[#field]".
// Where a data source credential would be typed, a reference makes Kpivia read
// the value from the named secret store each time it connects, so the
// credential is never stored in Kpivia and rotates at the store.
const RefPrefix = "secretref:"

// IsRef reports whether v is a secret reference.
func IsRef(v string) bool { return strings.HasPrefix(v, RefPrefix) }

// ErrSecretNotFound is returned when the reference names no configured store.
var ErrSecretNotFound = errors.New("secret reference names an unknown secret store")

// secretCacheTTL bounds how long a read secret is reused, so that a busy
// source does not call the store on every query yet a rotation takes effect
// within a minute.
const secretCacheTTL = time.Minute

type secretReader interface {
	read(ctx context.Context, name string) (string, error)
}

// SecretStores resolves secret references against the configured stores. It is
// safe for concurrent use.
type SecretStores struct {
	readers map[string]secretReader
	mu      sync.Mutex
	cache   map[string]cachedSecret
}

type cachedSecret struct {
	value   string
	expires time.Time
}

// LoadSecretStores builds the stores from a JSON array of entries (see Entry;
// the vault entry's mount is the KV version 2 mount, default "secret", and
// gcpkms needs project). An empty string yields stores with no entries, which
// refuse every reference.
func LoadSecretStores(ctx context.Context, storesJSON string) (*SecretStores, error) {
	s := &SecretStores{readers: map[string]secretReader{}, cache: map[string]cachedSecret{}}
	if strings.TrimSpace(storesJSON) == "" {
		return s, nil
	}
	var entries []Entry
	dec := json.NewDecoder(strings.NewReader(storesJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entries); err != nil {
		return nil, fmt.Errorf("KPIVIA_SECRET_STORES: %w", err)
	}
	for _, e := range entries {
		if err := validateStoreID(e.ID); err != nil {
			return nil, fmt.Errorf("KPIVIA_SECRET_STORES: %w", err)
		}
		if _, dup := s.readers[e.ID]; dup {
			return nil, fmt.Errorf("KPIVIA_SECRET_STORES: duplicate ID %q", e.ID)
		}
		r, err := newSecretReader(ctx, e)
		if err != nil {
			return nil, fmt.Errorf("secret store %q: %w", e.ID, err)
		}
		s.readers[e.ID] = r
	}
	return s, nil
}

func validateStoreID(id string) error {
	if id == "" || len(id) > 64 || strings.ContainsAny(id, ": #/\x00") {
		return errors.New("ID must be 1 to 64 characters without ':', '#', '/' or spaces")
	}
	return nil
}

// Resolve returns the secret a reference names. Errors never include the
// secret or the store's reply.
func (s *SecretStores) Resolve(ctx context.Context, ref string) (string, error) {
	rest, ok := strings.CutPrefix(ref, RefPrefix)
	if !ok {
		return "", errors.New("not a secret reference")
	}
	id, nameField, ok := strings.Cut(rest, ":")
	if !ok || nameField == "" {
		return "", errors.New("secret reference must look like secretref:<store>:<name>[#field]")
	}
	name, field, _ := strings.Cut(nameField, "#")
	if name == "" {
		return "", errors.New("secret reference has an empty name")
	}
	r, ok := s.readers[id]
	if !ok {
		return "", ErrSecretNotFound
	}
	s.mu.Lock()
	c, hit := s.cache[ref]
	s.mu.Unlock()
	if hit && time.Now().Before(c.expires) {
		return c.value, nil
	}
	raw, err := r.read(ctx, name)
	if err != nil {
		return "", fmt.Errorf("read secret from store %q: %w", id, err)
	}
	if _, structured := r.(*vaultKV); structured && field == "" {
		// A KV secret is a map; without #field it must have exactly one key.
		field = singleKey(raw)
		if field == "" {
			return "", fmt.Errorf("secret from store %q has several keys: name one with #field", id)
		}
	}
	val, err := pickField(raw, field)
	if err != nil {
		return "", fmt.Errorf("secret from store %q: %w", id, err)
	}
	s.mu.Lock()
	if len(s.cache) > 1024 {
		clear(s.cache)
	}
	s.cache[ref] = cachedSecret{value: val, expires: time.Now().Add(secretCacheTTL)}
	s.mu.Unlock()
	return val, nil
}

// singleKey returns the only key of the JSON object raw, or "".
func singleKey(raw string) string {
	var obj map[string]any
	if json.Unmarshal([]byte(raw), &obj) != nil || len(obj) != 1 {
		return ""
	}
	for k := range obj {
		return k
	}
	return ""
}

// pickField returns raw, or the string member field of the JSON object raw.
func pickField(raw, field string) (string, error) {
	if field == "" {
		if raw == "" {
			return "", errors.New("secret is empty")
		}
		return raw, nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return "", errors.New("secret is not a JSON object, so #field cannot be used")
	}
	v, ok := obj[field].(string)
	if !ok || v == "" {
		return "", fmt.Errorf("secret has no text field %q", field)
	}
	return v, nil
}

func newSecretReader(ctx context.Context, e Entry) (secretReader, error) {
	switch e.Type {
	case "vault":
		if e.Address == "" || e.TokenFile == "" {
			return nil, errors.New("vault needs address and token_file")
		}
		if err := requireHTTPS(e.Address, "address"); err != nil {
			return nil, err
		}
		mount := strings.Trim(e.Mount, "/")
		if mount == "" {
			mount = "secret"
		}
		return &vaultKV{base: strings.TrimRight(e.Address, "/"), mount: mount, namespace: e.Namespace, tokenFile: e.TokenFile}, nil
	case "awskms":
		var opts []func(*config.LoadOptions) error
		if e.Region != "" {
			opts = append(opts, config.WithRegion(e.Region))
		}
		cfg, err := config.LoadDefaultConfig(ctx, opts...)
		if err != nil {
			return nil, fmt.Errorf("load AWS configuration: %w", err)
		}
		if cfg.Region == "" {
			return nil, errors.New("awskms needs region (or AWS_REGION)")
		}
		if e.Endpoint != "" {
			if err := requireHTTPS(e.Endpoint, "endpoint"); err != nil {
				return nil, err
			}
		}
		return &awsSecrets{client: secretsmanager.NewFromConfig(cfg, func(o *secretsmanager.Options) {
			if e.Endpoint != "" {
				o.BaseEndpoint = aws.String(e.Endpoint)
			}
		})}, nil
	case "azurekv":
		if e.VaultURL == "" {
			return nil, errors.New("azurekv needs vault_url")
		}
		if err := requireHTTPS(e.VaultURL, "vault_url"); err != nil {
			return nil, err
		}
		tokens, err := azureTokens(e)
		if err != nil {
			return nil, err
		}
		return &azureSecrets{vault: strings.TrimRight(e.VaultURL, "/"), tokens: tokens}, nil
	case "gcpkms":
		if e.Project == "" {
			return nil, errors.New("gcpkms secret stores need project")
		}
		tokens, server, err := gcpTokens(e, "https://secretmanager.googleapis.com")
		if err != nil {
			return nil, err
		}
		return &gcpSecrets{project: e.Project, server: server, tokens: tokens}, nil
	default:
		return nil, fmt.Errorf("unknown type %q (want vault, awskms, azurekv or gcpkms)", e.Type)
	}
}

// vaultKV reads HashiCorp Vault / OpenBao KV version 2 secrets. The name is
// the path below the mount; without #field the secret must have one key.
type vaultKV struct{ base, mount, namespace, tokenFile string }

func (v *vaultKV) read(ctx context.Context, name string) (string, error) {
	token, err := readSecretFile(v.tokenFile)
	if err != nil {
		return "", err
	}
	hdr := map[string]string{"X-Vault-Token": token}
	if v.namespace != "" {
		hdr["X-Vault-Namespace"] = v.namespace
	}
	var out struct {
		Data struct {
			Data map[string]any `json:"data"`
		} `json:"data"`
	}
	segs := strings.Split(strings.Trim(name, "/"), "/")
	for i := range segs {
		segs[i] = url.PathEscape(segs[i])
	}
	if err := doJSON(ctx, "GET", v.base+"/v1/"+url.PathEscape(v.mount)+"/data/"+strings.Join(segs, "/"), hdr, nil, &out); err != nil {
		return "", err
	}
	// Re-encode so that #field and the single-key rule share pickField.
	if len(out.Data.Data) == 0 {
		return "", errors.New("secret has no data")
	}
	b, err := json.Marshal(out.Data.Data)
	return string(b), err
}

type awsSecrets struct{ client *secretsmanager.Client }

func (a *awsSecrets) read(ctx context.Context, name string) (string, error) {
	out, err := a.client.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: &name})
	if err != nil {
		return "", fmt.Errorf("aws secrets manager: %w", err)
	}
	if out.SecretString == nil {
		return "", errors.New("secret is binary; only text secrets are supported")
	}
	return *out.SecretString, nil
}

type azureSecrets struct {
	vault  string
	tokens *tokenCache
}

func (a *azureSecrets) read(ctx context.Context, name string) (string, error) {
	tok, err := a.tokens.get(ctx)
	if err != nil {
		return "", err
	}
	var out struct {
		Value string `json:"value"`
	}
	err = doJSON(ctx, "GET", a.vault+"/secrets/"+url.PathEscape(name)+"?api-version="+azureAPIVersion, map[string]string{"Authorization": "Bearer " + tok}, nil, &out)
	return out.Value, err
}

type gcpSecrets struct {
	project, server string
	tokens          *tokenCache
}

func (g *gcpSecrets) read(ctx context.Context, name string) (string, error) {
	tok, err := g.tokens.get(ctx)
	if err != nil {
		return "", err
	}
	var out struct {
		Payload struct {
			Data string `json:"data"`
		} `json:"payload"`
	}
	u := g.server + "/v1/projects/" + url.PathEscape(g.project) + "/secrets/" + url.PathEscape(name) + "/versions/latest:access"
	if err := doJSON(ctx, "GET", u, map[string]string{"Authorization": "Bearer " + tok}, nil, &out); err != nil {
		return "", err
	}
	b, err := base64.StdEncoding.DecodeString(out.Payload.Data)
	if err != nil {
		return "", errors.New("gcp secret manager returned an unexpected reply")
	}
	return string(b), nil
}
