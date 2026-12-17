// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package kms

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/AxelBroberg/kpivia/internal/crypto"
)

const (
	gcpScope     = "https://www.googleapis.com/auth/cloudkms"
	gcpTokenURL  = "https://oauth2.googleapis.com/token" //nolint:gosec // public endpoint, not a credential
	gcpMetadata  = "http://metadata.google.internal"
	gcpAPIServer = "https://cloudkms.googleapis.com"
)

// gcpKMS wraps data keys with a GCP Cloud KMS symmetric key. Decryption works
// with every key version, so automatic rotation needs no action here.
// Authentication is a service account key file, or the metadata server of the
// host (workload identity) when credentials_file is empty.
type gcpKMS struct {
	id, name, server string
	tokens           *tokenCache
}

func newGCP(e Entry) (*gcpKMS, error) {
	if !strings.HasPrefix(e.KeyName, "projects/") || !strings.Contains(e.KeyName, "/cryptoKeys/") {
		return nil, errors.New("gcpkms needs key_name like projects/P/locations/L/keyRings/R/cryptoKeys/K")
	}
	tokens, server, err := gcpTokens(e, gcpAPIServer)
	if err != nil {
		return nil, err
	}
	return &gcpKMS{id: e.ID, name: e.KeyName, server: server, tokens: tokens}, nil
}

// gcpTokens returns the token source for Google APIs (a service account key
// file, otherwise the metadata server) and the API server to call.
func gcpTokens(e Entry, defaultServer string) (*tokenCache, string, error) {
	server, tokenURL, metadata := defaultServer, gcpTokenURL, gcpMetadata
	if e.Endpoint != "" {
		if err := requireHTTPS(e.Endpoint, "endpoint"); err != nil {
			return nil, "", err
		}
		server, tokenURL, metadata = e.Endpoint, e.Endpoint+"/token", e.Endpoint
	}
	if e.CredentialsFile == "" {
		return &tokenCache{fetch: func(ctx context.Context) (string, time.Duration, error) {
			return getToken(ctx, metadata+"/computeMetadata/v1/instance/service-accounts/default/token", map[string]string{"Metadata-Flavor": "Google"}) //nolint:misspell // Google's header name
		}}, server, nil
	}
	raw, err := readSecretFile(e.CredentialsFile)
	if err != nil {
		return nil, "", err
	}
	var sa struct {
		Type         string `json:"type"`
		ClientEmail  string `json:"client_email"`
		PrivateKey   string `json:"private_key"`
		PrivateKeyID string `json:"private_key_id"`
	}
	if err := json.Unmarshal([]byte(raw), &sa); err != nil || sa.Type != "service_account" || sa.ClientEmail == "" {
		return nil, "", errors.New("credentials_file is not a service account key")
	}
	key, err := parseRSAKey(sa.PrivateKey)
	if err != nil {
		return nil, "", err
	}
	return &tokenCache{fetch: func(ctx context.Context) (string, time.Duration, error) {
		now := time.Now()
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": sa.ClientEmail, "scope": gcpScope, "aud": tokenURL,
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		})
		tok.Header["kid"] = sa.PrivateKeyID
		assertion, err := tok.SignedString(key)
		if err != nil {
			return "", 0, err
		}
		form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
		return postToken(ctx, tokenURL, form, nil)
	}}, server, nil
}

func parseRSAKey(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, errors.New("service account private key is not PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("service account private key is not PKCS#8")
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("service account private key is not RSA")
	}
	return rk, nil
}

func (g *gcpKMS) ActiveKeyID() string { return g.id }

var gcpAAD = base64.StdEncoding.EncodeToString([]byte("kpivia:dek-v1"))

func (g *gcpKMS) call(ctx context.Context, op string, body, out any) error {
	tok, err := g.tokens.get(ctx)
	if err != nil {
		return err
	}
	return doJSON(ctx, "POST", g.server+"/v1/"+g.name+":"+op, map[string]string{"Authorization": "Bearer " + tok}, body, out)
}

func (g *gcpKMS) Wrap(ctx context.Context, dek []byte) (string, []byte, error) {
	var out struct {
		Ciphertext string `json:"ciphertext"`
	}
	err := g.call(ctx, "encrypt", map[string]string{"plaintext": base64.StdEncoding.EncodeToString(dek), "additionalAuthenticatedData": gcpAAD}, &out)
	if err != nil {
		return "", nil, err
	}
	ct, err := base64.StdEncoding.DecodeString(out.Ciphertext)
	if err != nil || len(ct) == 0 {
		return "", nil, errors.New("gcp kms returned an unexpected reply")
	}
	return g.id, ct, nil
}

func (g *gcpKMS) Unwrap(ctx context.Context, keyID string, wrapped []byte) ([]byte, error) {
	if keyID != g.id {
		return nil, crypto.ErrUnknownKey
	}
	var out struct {
		Plaintext string `json:"plaintext"`
	}
	err := g.call(ctx, "decrypt", map[string]string{"ciphertext": base64.StdEncoding.EncodeToString(wrapped), "additionalAuthenticatedData": gcpAAD}, &out)
	if err != nil {
		return nil, fmt.Errorf("gcp kms decrypt: %w", err)
	}
	dek, err := base64.StdEncoding.DecodeString(out.Plaintext)
	if err != nil || len(dek) != crypto.KeySize {
		return nil, crypto.ErrDecrypt
	}
	return dek, nil
}
