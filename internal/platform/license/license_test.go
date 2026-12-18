// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package license

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func keypair(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func claims() Claims {
	return Claims{
		ID: "lic-1", Company: "Acme AB", Plan: PlanBusiness, Features: []string{"saml"},
		Seats: 10, ViewerSeats: 5,
		NotBefore: now.Add(-time.Hour).Unix(), Expires: now.Add(365 * 24 * time.Hour).Unix(),
	}
}

func sign(t *testing.T, priv ed25519.PrivateKey, kid string, c Claims) string {
	t.Helper()
	tok, err := Sign(priv, kid, c)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestVerifyRoundTrip(t *testing.T) {
	pub, priv := keypair(t)
	c := claims()
	c.InstanceID = "inst-1"
	tok := sign(t, priv, "k1", c)
	got, err := Verify(tok, Keyring{"k1": pub}, Options{Now: now, InstanceID: "inst-1"})
	if err != nil {
		t.Fatal(err)
	}
	c.Issuer = Issuer
	if got.ID != c.ID || got.Company != "Acme AB" || got.Plan != PlanBusiness || got.Seats != 10 ||
		got.ViewerSeats != 5 || got.InstanceID != "inst-1" || len(got.Features) != 1 || got.Features[0] != "saml" {
		t.Fatalf("claims = %+v", got)
	}
	// Surrounding whitespace (a key file ends with a newline) is fine.
	if _, err := Verify("  "+tok+"\n", Keyring{"k1": pub}, Options{Now: now}); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyExpired(t *testing.T) {
	pub, priv := keypair(t)
	c := claims()
	c.NotBefore = now.Add(-100 * 24 * time.Hour).Unix()
	c.Expires = now.Add(-48 * time.Hour).Unix()
	got, err := Verify(sign(t, priv, "k1", c), Keyring{"k1": pub}, Options{Now: now})
	if !errors.Is(err, ErrExpired) {
		t.Fatalf("err = %v", err)
	}
	if got == nil || got.ID != "lic-1" {
		t.Fatal("expired license must still return its verified claims for grace handling")
	}
}

func TestVerifyNotYetValid(t *testing.T) {
	pub, priv := keypair(t)
	c := claims()
	c.NotBefore = now.Add(48 * time.Hour).Unix()
	got, err := Verify(sign(t, priv, "k1", c), Keyring{"k1": pub}, Options{Now: now})
	if !errors.Is(err, ErrNotYetValid) || got == nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestVerifyClockSkew(t *testing.T) {
	pub, priv := keypair(t)
	ring := Keyring{"k1": pub}
	c := claims()
	c.NotBefore = now.Unix()
	c.Expires = now.Add(time.Hour).Unix()
	tok := sign(t, priv, "k1", c)
	for name, tc := range map[string]struct {
		at   time.Time
		want error
	}{
		"just before nbf-skew": {now.Add(-ClockSkew - time.Second), ErrNotYetValid},
		"at nbf-skew":          {now.Add(-ClockSkew), nil},
		"at exp+skew":          {c.ExpiresTime().Add(ClockSkew), nil},
		"just after exp+skew":  {c.ExpiresTime().Add(ClockSkew + time.Second), ErrExpired},
		"inside the validity":  {now.Add(time.Minute), nil},
	} {
		if _, err := Verify(tok, ring, Options{Now: tc.at}); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

func TestVerifyBadSignature(t *testing.T) {
	pub, _ := keypair(t)
	_, otherPriv := keypair(t)
	tok := sign(t, otherPriv, "k1", claims()) // right kid, wrong key
	got, err := Verify(tok, Keyring{"k1": pub}, Options{Now: now})
	if !errors.Is(err, ErrBadSignature) || got != nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestVerifyTamperedClaims(t *testing.T) {
	pub, priv := keypair(t)
	tok := sign(t, priv, "k1", claims())
	parts := strings.Split(tok, ".")
	// Upgrade the plan and the seats without re-signing.
	c := claims()
	c.Issuer = Issuer
	c.Plan = PlanEnterprise
	c.Seats = 100000
	pb, _ := json.Marshal(c)
	forged := parts[0] + "." + b64.EncodeToString(pb) + "." + parts[2]
	got, err := Verify(forged, Keyring{"k1": pub}, Options{Now: now})
	if !errors.Is(err, ErrBadSignature) || got != nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
	// Tampering with the header (kid swap to another trusted key) also fails.
	pub2, _ := keypair(t)
	hb, _ := json.Marshal(header{Alg: algEdDSA, Kid: "k2", Typ: typ})
	swapped := b64.EncodeToString(hb) + "." + parts[1] + "." + parts[2]
	if _, err := Verify(swapped, Keyring{"k1": pub, "k2": pub2}, Options{Now: now}); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("kid swap err = %v", err)
	}
}

func TestVerifyUnknownKid(t *testing.T) {
	pub, priv := keypair(t)
	tok := sign(t, priv, "retired", claims())
	if _, err := Verify(tok, Keyring{"k1": pub}, Options{Now: now}); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("err = %v", err)
	}
	if _, err := Verify(tok, nil, Options{Now: now}); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("empty ring err = %v", err)
	}
}

func TestKeyRotation(t *testing.T) {
	oldPub, oldPriv := keypair(t)
	newPub, newPriv := keypair(t)
	oldTok := sign(t, oldPriv, "2026-a", claims())
	newTok := sign(t, newPriv, "2027-a", claims())
	both := Keyring{"2026-a": oldPub, "2027-a": newPub}
	for _, tok := range []string{oldTok, newTok} {
		if _, err := Verify(tok, both, Options{Now: now}); err != nil {
			t.Fatalf("both keys trusted: %v", err)
		}
	}
	// After the old key is retired only licenses signed with the new key work.
	only := Keyring{"2027-a": newPub}
	if _, err := Verify(oldTok, only, Options{Now: now}); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("retired key err = %v", err)
	}
	if _, err := Verify(newTok, only, Options{Now: now}); err != nil {
		t.Fatal(err)
	}
}

// A downgrade attack replaces the signature algorithm or strips the
// signature; neither may verify.
func TestVerifyAlgorithmDowngrade(t *testing.T) {
	pub, priv := keypair(t)
	ring := Keyring{"k1": pub}
	tok := sign(t, priv, "k1", claims())
	parts := strings.Split(tok, ".")
	for _, alg := range []string{"none", "HS256", "RS256", ""} {
		hb, _ := json.Marshal(header{Alg: alg, Kid: "k1"})
		for _, sig := range []string{parts[2], ""} {
			forged := b64.EncodeToString(hb) + "." + parts[1] + "." + sig
			if _, err := Verify(forged, ring, Options{Now: now}); err == nil {
				t.Errorf("alg %q sig %q verified", alg, sig)
			}
		}
	}
	// An HMAC "signature" made with the public key as the secret must fail.
	hb, _ := json.Marshal(header{Alg: "HS256", Kid: "k1"})
	if _, err := Verify(b64.EncodeToString(hb)+"."+parts[1]+"."+parts[2], ring, Options{Now: now}); err == nil {
		t.Error("HS256 verified")
	}
}

func TestVerifyMalformed(t *testing.T) {
	pub, priv := keypair(t)
	ring := Keyring{"k1": pub}
	good := sign(t, priv, "k1", claims())
	for name, tok := range map[string]string{
		"empty":       "",
		"spaces":      "   ",
		"no dots":     "abc",
		"two parts":   "a.b",
		"four parts":  good + ".x",
		"empty part":  "a..c",
		"not base64":  "!!.!!.!!",
		"huge":        strings.Repeat("a", maxTokenBytes+1),
		"json header": b64.EncodeToString([]byte("[]")) + ".e30." + b64.EncodeToString(make([]byte, 64)),
	} {
		got, err := Verify(tok, ring, Options{Now: now})
		if err == nil || got != nil {
			t.Errorf("%s: got=%v err=%v", name, got, err)
		}
	}
	if _, err := Verify(good, ring, Options{}); err == nil {
		t.Error("zero Now accepted")
	}
}

func TestVerifyInvalidClaims(t *testing.T) {
	pub, priv := keypair(t)
	ring := Keyring{"k1": pub}
	// Sign by hand to bypass Sign's own validation.
	raw := func(mut func(map[string]any)) string {
		m := map[string]any{
			"iss": Issuer, "lid": "x", "company": "c", "plan": "business", "seats": 1, "viewer_seats": 0,
			"nbf": now.Add(-time.Hour).Unix(), "exp": now.Add(time.Hour).Unix(),
		}
		mut(m)
		hb, _ := json.Marshal(header{Alg: algEdDSA, Kid: "k1"})
		pb, _ := json.Marshal(m)
		s := b64.EncodeToString(hb) + "." + b64.EncodeToString(pb)
		return s + "." + b64.EncodeToString(ed25519.Sign(priv, []byte(s)))
	}
	for name, mut := range map[string]func(map[string]any){
		"wrong issuer":   func(m map[string]any) { m["iss"] = "other" },
		"no id":          func(m map[string]any) { delete(m, "lid") },
		"community":      func(m map[string]any) { m["plan"] = "community" },
		"unknown plan":   func(m map[string]any) { m["plan"] = "platinum" },
		"negative":       func(m map[string]any) { m["seats"] = -1 },
		"exp before nbf": func(m map[string]any) { m["exp"] = now.Add(-2 * time.Hour).Unix() },
		"no exp":         func(m map[string]any) { delete(m, "exp") },
		"unknown field":  func(m map[string]any) { m["admin"] = true },
	} {
		if _, err := Verify(raw(mut), ring, Options{Now: now}); !errors.Is(err, ErrInvalidClaims) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := Verify(raw(func(map[string]any) {}), ring, Options{Now: now}); err != nil {
		t.Fatalf("baseline: %v", err)
	}
}

func TestInstanceBinding(t *testing.T) {
	pub, priv := keypair(t)
	ring := Keyring{"k1": pub}
	c := claims()
	c.InstanceID = "inst-1"
	bound := sign(t, priv, "k1", c)
	if _, err := Verify(bound, ring, Options{Now: now, InstanceID: "inst-2"}); !errors.Is(err, ErrInstanceMismatch) {
		t.Fatalf("err = %v", err)
	}
	if _, err := Verify(bound, ring, Options{Now: now}); err != nil {
		t.Fatalf("no instance configured: %v", err)
	}
	unbound := sign(t, priv, "k1", claims())
	if _, err := Verify(unbound, ring, Options{Now: now, InstanceID: "inst-2"}); err != nil {
		t.Fatalf("unbound license: %v", err)
	}
}

func TestSignValidates(t *testing.T) {
	_, priv := keypair(t)
	c := claims()
	c.Plan = "nope"
	if _, err := Sign(priv, "k1", c); !errors.Is(err, ErrInvalidClaims) {
		t.Fatalf("err = %v", err)
	}
	if _, err := Sign(priv, "", claims()); err == nil {
		t.Fatal("empty kid accepted")
	}
	if _, err := Sign(priv[:10], "k1", claims()); err == nil {
		t.Fatal("short key accepted")
	}
}

func TestKeyEncoding(t *testing.T) {
	pub, priv := keypair(t)
	p2, err := DecodePublicKey(EncodeKey(pub))
	if err != nil || !pub.Equal(p2) {
		t.Fatalf("public: %v", err)
	}
	k2, err := DecodePrivateKey(EncodeKey(priv))
	if err != nil || !priv.Equal(k2) {
		t.Fatalf("private: %v", err)
	}
	if _, err := DecodePublicKey("x"); err == nil {
		t.Fatal("bad public key accepted")
	}
	if _, err := DecodePrivateKey(EncodeKey(pub)); err == nil {
		t.Fatal("public key accepted as private")
	}
}

func TestBuiltInKeysAreValid(t *testing.T) {
	if got := TrustedKeys(); len(got) != len(trustedKeys) {
		t.Fatalf("keyring has %d keys", len(got))
	}
}
