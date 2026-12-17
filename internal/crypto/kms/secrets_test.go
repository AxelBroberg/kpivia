// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package kms_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/crypto/kms"
)

func TestResolveSecretRefs(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	vault := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Vault-Token") != "s.token" {
			http.Error(w, "denied", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/v1/secret/data/db/prod":
			reply(w, map[string]any{"data": map[string]any{"data": map[string]string{"password": "vault-pw"}}})
		case "/v1/secret/data/db/two":
			reply(w, map[string]any{"data": map[string]any{"data": map[string]string{"user": "u", "password": "p2"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer vault.Close()
	azure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/oauth2/v2.0/token"):
			reply(w, map[string]any{"access_token": "az", "expires_in": 3600})
		case r.URL.Path == "/secrets/dbpass" && r.Header.Get("Authorization") == "Bearer az":
			reply(w, map[string]string{"value": "azure-pw"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer azure.Close()
	gcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			reply(w, map[string]any{"access_token": "g", "expires_in": 3600})
		case r.URL.Path == "/v1/projects/proj/secrets/dbpass/versions/latest:access" && r.Header.Get("Authorization") == "Bearer g":
			reply(w, map[string]any{"payload": map[string]string{"data": base64.StdEncoding.EncodeToString([]byte("gcp-pw"))}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer gcp.Close()
	aws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		if r.Header.Get("X-Amz-Target") != "secretsmanager.GetSecretValue" {
			http.Error(w, `{"__type":"UnknownOperationException"}`, http.StatusBadRequest)
			return
		}
		reply(w, map[string]any{"Name": "prod/db", "SecretString": `{"password":"aws-pw","host":"h"}`})
	}))
	defer aws.Close()

	cfg := `[
	 {"id":"v","type":"vault","address":"` + vault.URL + `","token_file":"` + writeFile(t, "s.token") + `"},
	 {"id":"a","type":"awskms","region":"eu-north-1","endpoint":"` + aws.URL + `"},
	 {"id":"z","type":"azurekv","vault_url":"` + azure.URL + `","tenant_id":"t","client_id":"c","client_secret_file":"` + writeFile(t, "x") + `","endpoint":"` + azure.URL + `"},
	 {"id":"g","type":"gcpkms","project":"proj","credentials_file":"` + serviceAccountFile(t) + `","endpoint":"` + gcp.URL + `"}]`
	stores, err := kms.LoadSecretStores(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string]string{
		"secretref:v:db/prod":          "vault-pw",
		"secretref:v:db/two#password":  "p2",
		"secretref:a:prod/db#password": "aws-pw",
		"secretref:z:dbpass":           "azure-pw",
		"secretref:g:dbpass":           "gcp-pw",
	} {
		got, err := stores.Resolve(context.Background(), ref)
		if err != nil || got != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", ref, got, err, want)
		}
	}
	for _, ref := range []string{
		"secretref:v:db/two", // several keys, no field
		"secretref:v:db/prod#nope",
		"secretref:nope:x",
		"secretref:v:",
		"secretref:v",
		"plain",
		"secretref:v:missing/path",
	} {
		if got, err := stores.Resolve(context.Background(), ref); err == nil {
			t.Errorf("Resolve(%q) = %q, want an error", ref, got)
		}
	}
	if !kms.IsRef("secretref:x:y") || kms.IsRef("hunter2") {
		t.Error("IsRef")
	}
}

func TestLoadSecretStoresValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if s, err := kms.LoadSecretStores(ctx, ""); err != nil {
		t.Fatal(err)
	} else if _, err := s.Resolve(ctx, "secretref:a:b"); err == nil {
		t.Error("empty stores resolved a reference")
	}
	for name, cfg := range map[string]string{
		"bad id":       `[{"id":"a:b","type":"vault"}]`,
		"duplicate":    `[{"id":"a","type":"gcpkms","project":"p"},{"id":"a","type":"gcpkms","project":"p"}]`,
		"unknown type": `[{"id":"a","type":"x"}]`,
		"vault http":   `[{"id":"a","type":"vault","address":"http://v.example.com","token_file":"/x"}]`,
		"gcp project":  `[{"id":"a","type":"gcpkms"}]`,
		"unknown key":  `[{"id":"a","type":"vault","pw":"x"}]`,
	} {
		if _, err := kms.LoadSecretStores(ctx, cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
