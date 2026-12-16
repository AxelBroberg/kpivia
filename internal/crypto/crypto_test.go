// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package crypto_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/crypto"
)

func mustKeyring(t *testing.T, ids ...string) (*crypto.Keyring, []string) {
	t.Helper()
	entries := make([]string, len(ids))
	for i, id := range ids {
		e, err := crypto.GenerateKeyEntry(id)
		if err != nil {
			t.Fatal(err)
		}
		entries[i] = e
	}
	k, err := crypto.ParseKeyring(strings.Join(entries, ","))
	if err != nil {
		t.Fatal(err)
	}
	return k, entries
}

func TestRoundTrip(t *testing.T) {
	k, _ := mustKeyring(t, "a")
	svc := crypto.NewService(k)
	for _, pt := range [][]byte{nil, []byte("s3cret"), bytes.Repeat([]byte{7}, 100_000)} {
		ct, err := svc.Encrypt(t.Context(), pt, []byte("ctx"))
		if err != nil {
			t.Fatal(err)
		}
		if len(pt) > 0 && bytes.Contains(ct, pt) {
			t.Fatal("ciphertext contains plaintext")
		}
		got, err := svc.Decrypt(t.Context(), ct, []byte("ctx"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, pt) {
			t.Fatalf("round trip mismatch")
		}
		if id, _ := crypto.KeyID(ct); id != "a" {
			t.Fatalf("KeyID = %q", id)
		}
	}
}

func TestEncryptIsRandomised(t *testing.T) {
	k, _ := mustKeyring(t, "a")
	svc := crypto.NewService(k)
	a, _ := svc.Encrypt(t.Context(), []byte("x"), nil)
	b, _ := svc.Encrypt(t.Context(), []byte("x"), nil)
	if bytes.Equal(a, b) {
		t.Fatal("two encryptions are identical")
	}
}

func TestDecryptFailures(t *testing.T) {
	k, _ := mustKeyring(t, "a")
	svc := crypto.NewService(k)
	ct, err := svc.Encrypt(t.Context(), []byte("secret"), []byte("row-1"))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Decrypt(t.Context(), ct, []byte("row-2")); !errors.Is(err, crypto.ErrDecrypt) {
		t.Errorf("wrong AAD: %v", err)
	}
	for i := range ct {
		bad := bytes.Clone(ct)
		bad[i] ^= 0x01
		if _, err := svc.Decrypt(t.Context(), bad, []byte("row-1")); err == nil {
			t.Fatalf("bit flip at %d accepted", i)
		}
	}
	for _, n := range []int{0, 1, 2, 5, len(ct) - 1} {
		if _, err := svc.Decrypt(t.Context(), ct[:n], []byte("row-1")); err == nil {
			t.Errorf("truncated to %d accepted", n)
		}
	}
	other, _ := mustKeyring(t, "b")
	if _, err := crypto.NewService(other).Decrypt(t.Context(), ct, []byte("row-1")); !errors.Is(err, crypto.ErrUnknownKey) {
		t.Errorf("unknown key: %v", err)
	}
	// Same ID, different key material.
	same, _ := mustKeyring(t, "a")
	if _, err := crypto.NewService(same).Decrypt(t.Context(), ct, []byte("row-1")); !errors.Is(err, crypto.ErrDecrypt) {
		t.Errorf("wrong key material: %v", err)
	}
}

func TestRewrap(t *testing.T) {
	_, oldEntries := mustKeyring(t, "old")
	oldRing, err := crypto.ParseKeyring(oldEntries[0])
	if err != nil {
		t.Fatal(err)
	}
	ct, err := crypto.NewService(oldRing).Encrypt(t.Context(), []byte("secret"), []byte("aad"))
	if err != nil {
		t.Fatal(err)
	}

	newEntry, _ := crypto.GenerateKeyEntry("new")
	rotated, err := crypto.ParseKeyring(newEntry + "\n# previous\n" + oldEntries[0] + "\n")
	if err != nil {
		t.Fatal(err)
	}
	svc := crypto.NewService(rotated)
	if svc.ActiveKeyID() != "new" {
		t.Fatalf("active = %q", svc.ActiveKeyID())
	}
	out, changed, err := svc.Rewrap(t.Context(), ct)
	if err != nil || !changed {
		t.Fatalf("Rewrap: %v %v", changed, err)
	}
	if id, _ := crypto.KeyID(out); id != "new" {
		t.Fatalf("KeyID after rewrap = %q", id)
	}
	// The sealed data is unchanged: only the header differs.
	if !bytes.HasSuffix(out, ct[len(ct)-30:]) {
		t.Error("sealed data changed")
	}
	// Decryptable with only the new key.
	newOnly, _ := crypto.ParseKeyring(newEntry)
	got, err := crypto.NewService(newOnly).Decrypt(t.Context(), out, []byte("aad"))
	if err != nil || string(got) != "secret" {
		t.Fatalf("decrypt after rewrap: %q %v", got, err)
	}
	again, changed, err := svc.Rewrap(t.Context(), out)
	if err != nil || changed || !bytes.Equal(again, out) {
		t.Fatalf("second rewrap: %v %v", changed, err)
	}
}

func TestParseKeyring(t *testing.T) {
	good, _ := crypto.GenerateKeyEntry("k1")
	tests := []struct {
		name, text, wantErr string
	}{
		{"empty", "  \n# only a comment\n", "no encryption keys"},
		{"no colon", "abc", "expected id:base64key"},
		{"bad id", "a b:AAAA", "may only contain"},
		{"bad base64", "k:!!!", "not valid base64"},
		{"short key", "k:AAAA", "must decode to 32 bytes"},
		{"duplicate", good + "," + good, "duplicate key ID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := crypto.ParseKeyring(tt.text)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
			_, key, _ := strings.Cut(good, ":")
			if strings.Contains(err.Error(), key) {
				t.Fatal("error leaks key material")
			}
		})
	}
	if _, err := crypto.LoadKeyring("", ""); !errors.Is(err, crypto.ErrNoKeys) {
		t.Errorf("LoadKeyring empty: %v", err)
	}
	if _, err := crypto.LoadKeyring(good, "/x"); err == nil {
		t.Error("LoadKeyring accepted both inline and file")
	}
}

func TestLoadKeyringFile(t *testing.T) {
	e, _ := crypto.GenerateKeyEntry("file-key")
	path := t.TempDir() + "/keys"
	if err := writeFile(path, "# kpivia keys\n"+e+"\n"); err != nil {
		t.Fatal(err)
	}
	k, err := crypto.LoadKeyring("", path)
	if err != nil {
		t.Fatal(err)
	}
	if k.ActiveKeyID() != "file-key" {
		t.Fatalf("active = %q", k.ActiveKeyID())
	}
}

func FuzzDecrypt(f *testing.F) {
	e, _ := crypto.GenerateKeyEntry("fz")
	k, _ := crypto.ParseKeyring(e)
	svc := crypto.NewService(k)
	ct, _ := svc.Encrypt(f.Context(), []byte("seed"), nil)
	f.Add(ct)
	f.Add([]byte{1, 2, 'f', 'z', 0, 1, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = svc.Decrypt(t.Context(), b, nil)
		_, _, _ = svc.Rewrap(t.Context(), b)
		_, _ = crypto.KeyID(b)
	})
}

func TestEncryptRejectsOversizedPlaintext(t *testing.T) {
	k, _ := mustKeyring(t, "k1")
	svc := crypto.NewService(k)
	if _, err := svc.Encrypt(t.Context(), make([]byte, crypto.MaxPlaintextSize+1), nil); err == nil {
		t.Fatal("oversized plaintext accepted")
	}
}
