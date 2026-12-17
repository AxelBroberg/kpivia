// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package kms_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/crypto/kms"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func readJSON(t *testing.T, r *http.Request) map[string]string {
	t.Helper()
	var m map[string]string
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		t.Errorf("bad request body: %v", err)
	}
	return m
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// fakeVault "encrypts" by base64 and checks the token.
func fakeVault(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Vault-Token") != "s.token" {
			http.Error(w, "denied", http.StatusForbidden)
			return
		}
		body := readJSON(t, r)
		switch r.URL.Path {
		case "/v1/transit/encrypt/kpivia":
			reply(w, map[string]any{"data": map[string]string{"ciphertext": "vault:v3:" + body["plaintext"]}})
		case "/v1/transit/decrypt/kpivia":
			reply(w, map[string]any{"data": map[string]string{"plaintext": strings.TrimPrefix(body["ciphertext"], "vault:v3:")}})
		default:
			http.NotFound(w, r)
		}
	}))
}

func fakeGCP(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			reply(w, map[string]any{"access_token": "gcp-token", "expires_in": 3600})
			return
		}
		if r.Header.Get("Authorization") != "Bearer gcp-token" {
			http.Error(w, "denied", http.StatusUnauthorized)
			return
		}
		body := readJSON(t, r)
		if body["additionalAuthenticatedData"] == "" {
			t.Error("no additional authenticated data")
		}
		switch r.URL.Path {
		case "/v1/projects/p/locations/l/keyRings/r/cryptoKeys/k:encrypt":
			reply(w, map[string]string{"ciphertext": body["plaintext"]})
		case "/v1/projects/p/locations/l/keyRings/r/cryptoKeys/k:decrypt":
			reply(w, map[string]string{"plaintext": body["ciphertext"]})
		default:
			http.NotFound(w, r)
		}
	}))
}

func fakeAzure(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/oauth2/v2.0/token"):
			if err := r.ParseForm(); err != nil || r.PostForm.Get("client_secret") != "hunter2" || r.PostForm.Get("grant_type") != "client_credentials" {
				http.Error(w, "denied", http.StatusUnauthorized)
				return
			}
			reply(w, map[string]any{"access_token": "az-token", "expires_in": 3600})
		case r.Header.Get("Authorization") != "Bearer az-token":
			http.Error(w, "denied", http.StatusUnauthorized)
		case r.URL.Path == "/keys/k/wrapkey":
			body := readJSON(t, r)
			reply(w, map[string]string{"kid": "https://v.vault.azure.net/keys/k/ver7", "value": body["value"]})
		case r.URL.Path == "/keys/k/ver7/unwrapkey":
			reply(w, map[string]string{"value": readJSON(t, r)["value"]})
		default:
			http.NotFound(w, r)
		}
	}))
}

func fakeAWS() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			KeyID             string `json:"KeyId"`
			Plaintext         []byte
			CiphertextBlob    []byte
			EncryptionContext map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.EncryptionContext["kpivia"] != "dek-v1" || body.KeyID != "alias/kpivia" {
			http.Error(w, `{"__type":"ValidationException"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		switch r.Header.Get("X-Amz-Target") {
		case "TrentService.Encrypt":
			reply(w, map[string]any{"CiphertextBlob": body.Plaintext, "KeyId": body.KeyID})
		case "TrentService.Decrypt":
			reply(w, map[string]any{"Plaintext": body.CiphertextBlob, "KeyId": body.KeyID})
		default:
			http.Error(w, `{"__type":"UnknownOperationException"}`, http.StatusBadRequest)
		}
	}))
}

func serviceAccountFile(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pk := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	b, _ := json.Marshal(map[string]string{"type": "service_account", "client_email": "a@p.iam.gserviceaccount.com", "private_key": pk, "private_key_id": "kid"})
	return writeFile(t, string(b))
}

func TestProvidersRoundTrip(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	vs, gs, as, aws := fakeVault(t), fakeGCP(t), fakeAzure(t), fakeAWS()
	for _, s := range []*httptest.Server{vs, gs, as, aws} {
		defer s.Close()
	}
	cases := map[string]kms.Entry{
		"vault":   {Type: "vault", Address: vs.URL, Key: "kpivia", TokenFile: writeFile(t, "s.token\n")},
		"awskms":  {Type: "awskms", Region: "eu-north-1", KeyARN: "alias/kpivia", Endpoint: aws.URL},
		"azurekv": {Type: "azurekv", VaultURL: as.URL, Key: "k", TenantID: "t", ClientID: "c", ClientSecretFile: writeFile(t, "hunter2"), Endpoint: as.URL},
		"gcpkms":  {Type: "gcpkms", KeyName: "projects/p/locations/l/keyRings/r/cryptoKeys/k", CredentialsFile: serviceAccountFile(t), Endpoint: gs.URL},
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			e.ID = name + "-1"
			p, err := kms.New(context.Background(), e)
			if err != nil {
				t.Fatal(err)
			}
			svc := crypto.NewService(p)
			ctx := context.Background()
			ct, err := svc.Encrypt(ctx, []byte("db password"), []byte("aad"))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(ct, []byte("db password")) {
				t.Fatal("plaintext in ciphertext")
			}
			if id, _ := crypto.KeyID(ct); id != e.ID {
				t.Fatalf("key id %q", id)
			}
			got, err := svc.Decrypt(ctx, ct, []byte("aad"))
			if err != nil || string(got) != "db password" {
				t.Fatalf("decrypt: %q %v", got, err)
			}
			if _, err := p.Unwrap(ctx, "other", []byte("x")); !errors.Is(err, crypto.ErrUnknownKey) {
				t.Fatalf("unknown key: %v", err)
			}
		})
	}
}

func TestProviderErrorsHideSecrets(t *testing.T) {
	vs := fakeVault(t)
	defer vs.Close()
	p, err := kms.New(context.Background(), kms.Entry{ID: "v", Type: "vault", Address: vs.URL, Key: "kpivia", TokenFile: writeFile(t, "wrong")})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = p.Wrap(context.Background(), make([]byte, crypto.KeySize))
	var se *kms.StatusError
	if !errors.As(err, &se) || se.Status != http.StatusForbidden || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("err = %v", err)
	}
}

// TestRotationAcrossProviders moves data from the local keyring to Vault and
// then re-wraps it, as `kpivia keys rotate` does.
func TestRotationAcrossProviders(t *testing.T) {
	vs := fakeVault(t)
	defer vs.Close()
	entry, err := crypto.GenerateKeyEntry("local-1")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.ParseKeyring(entry)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	old := crypto.NewService(ring)
	ct, err := old.Encrypt(ctx, []byte("secret"), nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := `[{"id":"vault-1","type":"vault","address":"` + vs.URL + `","key":"kpivia","token_file":"` + writeFile(t, "s.token") + `"}]`
	p, err := kms.Load(ctx, cfg, ring)
	if err != nil {
		t.Fatal(err)
	}
	svc := crypto.NewService(p)
	if svc.ActiveKeyID() != "vault-1" {
		t.Fatalf("active = %s", svc.ActiveKeyID())
	}
	if got, err := svc.Decrypt(ctx, ct, nil); err != nil || string(got) != "secret" {
		t.Fatalf("decrypt under old key: %q %v", got, err)
	}
	re, changed, err := svc.Rewrap(ctx, ct)
	if err != nil || !changed {
		t.Fatalf("rewrap: %v %v", changed, err)
	}
	if id, _ := crypto.KeyID(re); id != "vault-1" {
		t.Fatalf("rewrapped under %s", id)
	}
	if got, err := svc.Decrypt(ctx, re, nil); err != nil || string(got) != "secret" {
		t.Fatalf("decrypt after rewrap: %q %v", got, err)
	}
	// The sealed data was not touched.
	if !bytes.HasSuffix(re, ct[len(ct)-(12+len("secret")+16):]) {
		t.Fatal("rewrap changed the sealed data")
	}
}

func TestLoadValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if _, err := kms.Load(ctx, "", nil); !errors.Is(err, crypto.ErrNoKeys) {
		t.Errorf("empty: %v", err)
	}
	for name, cfg := range map[string]string{
		"not json":       `nope`,
		"unknown field":  `[{"id":"a","type":"vault","password":"x"}]`,
		"unknown type":   `[{"id":"a","type":"hsm"}]`,
		"duplicate id":   `[{"id":"a","type":"gcpkms","key_name":"projects/p/cryptoKeys/k"},{"id":"a","type":"gcpkms","key_name":"projects/p/cryptoKeys/k"}]`,
		"vault no token": `[{"id":"a","type":"vault","address":"https://v","key":"k"}]`,
		"vault http":     `[{"id":"a","type":"vault","address":"http://vault.example.com","key":"k","token_file":"/x"}]`,
		"bad id":         `[{"id":"a b","type":"gcpkms"}]`,
		"gcp bad name":   `[{"id":"a","type":"gcpkms","key_name":"foo"}]`,
		"azure no key":   `[{"id":"a","type":"azurekv","vault_url":"https://v.vault.azure.net"}]`,
	} {
		if _, err := kms.Load(ctx, cfg, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
