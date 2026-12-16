// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/auth"
)

const testOrigin = "https://bi.example.com"

var b64 = base64.RawURLEncoding

// softKey is a software WebAuthn authenticator (ES256, "none" attestation,
// user verification always performed) for tests.
type softKey struct {
	t       *testing.T
	priv    *ecdsa.PrivateKey
	credID  []byte
	counter uint32
}

func newSoftKey(t *testing.T) *softKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return &softKey{t: t, priv: priv, credID: id}
}

func challengeOf(t *testing.T, options json.RawMessage) string {
	t.Helper()
	var o struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(options, &o); err != nil || o.PublicKey.Challenge == "" {
		t.Fatalf("options %s: %v", options, err)
	}
	return o.PublicKey.Challenge
}

func rpIDHash() []byte {
	h := sha256.Sum256([]byte("bi.example.com"))
	return h[:]
}

func clientData(t *testing.T, typ, challenge string) []byte {
	b, err := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": testOrigin, "crossOrigin": false})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// register answers navigator.credentials.create().
func (k *softKey) register(options json.RawMessage) []byte {
	k.t.Helper()
	cd := clientData(k.t, "webauthn.create", challengeOf(k.t, options))
	xb, yb := k.priv.X.FillBytes(make([]byte, 32)), k.priv.Y.FillBytes(make([]byte, 32))
	cose, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: xb, -3: yb})
	if err != nil {
		k.t.Fatal(err)
	}
	ad := append([]byte{}, rpIDHash()...)
	ad = append(ad, 0x01|0x04|0x40) // UP | UV | AT
	ad = binary.BigEndian.AppendUint32(ad, k.counter)
	ad = append(ad, make([]byte, 16)...) // AAGUID
	ad = binary.BigEndian.AppendUint16(ad, uint16(len(k.credID)))
	ad = append(ad, k.credID...)
	ad = append(ad, cose...)
	att, err := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": ad})
	if err != nil {
		k.t.Fatal(err)
	}
	out, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.credID), "rawId": b64.EncodeToString(k.credID), "type": "public-key",
		"response": map[string]any{"clientDataJSON": b64.EncodeToString(cd), "attestationObject": b64.EncodeToString(att)},
	})
	return out
}

// assert answers navigator.credentials.get(). userHandle is returned for
// discoverable sign-ins.
func (k *softKey) assert(options json.RawMessage, userHandle []byte) []byte {
	k.t.Helper()
	cd := clientData(k.t, "webauthn.get", challengeOf(k.t, options))
	k.counter++
	ad := append([]byte{}, rpIDHash()...)
	ad = append(ad, 0x01|0x04) // UP | UV
	ad = binary.BigEndian.AppendUint32(ad, k.counter)
	h := sha256.Sum256(cd)
	sig, err := ecdsa.SignASN1(rand.Reader, k.priv, sha256Sum(append(append([]byte{}, ad...), h[:]...)))
	if err != nil {
		k.t.Fatal(err)
	}
	resp := map[string]any{
		"clientDataJSON": b64.EncodeToString(cd), "authenticatorData": b64.EncodeToString(ad), "signature": b64.EncodeToString(sig),
	}
	if userHandle != nil {
		resp["userHandle"] = b64.EncodeToString(userHandle)
	}
	out, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(k.credID), "rawId": b64.EncodeToString(k.credID), "type": "public-key", "response": resp,
	})
	return out
}

func sha256Sum(b []byte) []byte { h := sha256.Sum256(b); return h[:] }

func TestIntegrationPasskeyLifecycleAndLogin(t *testing.T) {
	e := newMFAEnv(t)
	sess, err := e.svc.Setup(t.Context(), "ada@example.com", "Ada", pw)
	if err != nil {
		t.Fatal(err)
	}
	ctx := auth.WithPrincipal(t.Context(), sess.Principal)
	key := newSoftKey(t)

	opts, token, err := e.svc.BeginPasskeyRegistration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// A bad response fails and spends the ceremony.
	if _, _, err := e.svc.FinishPasskeyRegistration(ctx, token, "Laptop", []byte(`{"id":"x"}`)); !errors.Is(err, auth.ErrInvalidCode) {
		t.Fatalf("bad response: %v", err)
	}
	if _, _, err := e.svc.FinishPasskeyRegistration(ctx, token, "Laptop", key.register(opts)); !errors.Is(err, auth.ErrInvalidCode) {
		t.Fatalf("spent ceremony: %v", err)
	}
	opts, token, err = e.svc.BeginPasskeyRegistration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	info, codes, err := e.svc.FinishPasskeyRegistration(ctx, token, "Laptop", key.register(opts))
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 || info.Name != "Laptop" {
		t.Fatalf("codes %d info %+v", len(codes), info)
	}
	if e.log.count("auth.passkey.add", audit.Success) != 1 {
		t.Fatal("registration not audited")
	}
	if err := e.svc.RenamePasskey(ctx, info.ID, "Work laptop"); err != nil {
		t.Fatal(err)
	}
	st, err := e.svc.MFAStatus(ctx)
	if err != nil || len(st.Passkeys) != 1 || st.Passkeys[0].Name != "Work laptop" || st.TOTPEnabled {
		t.Fatalf("status %+v %v", st, err)
	}

	// Second factor: password first, then the passkey.
	res, err := e.svc.Login(t.Context(), "ada@example.com", pw)
	if err != nil || res.MFA == nil {
		t.Fatalf("login: %+v %v", res, err)
	}
	if got := res.MFA.Methods; len(got) != 2 || got[0] != "passkey" || got[1] != "recovery" {
		t.Fatalf("methods %v", got)
	}
	aopts, err := e.svc.MFAPasskeyOptions(t.Context(), res.MFA.Token)
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.svc.CompleteMFA(t.Context(), res.MFA.Token, auth.MFAAttempt{Method: auth.FactorPasskey, Assertion: key.assert(aopts, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if second.Principal.Method != auth.MethodMFA {
		t.Fatalf("method %s", second.Principal.Method)
	}
	// An assertion cannot be replayed on a new challenge.
	res, _ = e.svc.Login(t.Context(), "ada@example.com", pw)
	aopts, _ = e.svc.MFAPasskeyOptions(t.Context(), res.MFA.Token)
	good := key.assert(aopts, nil)
	otherOpts, _ := e.svc.MFAPasskeyOptions(t.Context(), res.MFA.Token) // new challenge replaces the first
	if _, err := e.svc.CompleteMFA(t.Context(), res.MFA.Token, auth.MFAAttempt{Method: auth.FactorPasskey, Assertion: good}); !errors.Is(err, auth.ErrInvalidMFA) {
		t.Fatalf("assertion for a superseded challenge: %v", err)
	}
	_ = otherOpts

	// Passwordless sign-in with a discoverable credential.
	lopts, ltoken, err := e.svc.PasskeyLoginOptions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	pl, err := e.svc.PasskeyLogin(t.Context(), ltoken, key.assert(lopts, sess.Principal.User.ID[:]))
	if err != nil {
		t.Fatal(err)
	}
	if pl.Principal.Method != auth.MethodPasskey {
		t.Fatalf("method %s", pl.Principal.Method)
	}
	if _, err := e.svc.PasskeyLogin(t.Context(), ltoken, key.assert(lopts, sess.Principal.User.ID[:])); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("reused ceremony: %v", err)
	}
	// A wrong user handle fails.
	lopts, ltoken, _ = e.svc.PasskeyLoginOptions(t.Context())
	if _, err := e.svc.PasskeyLogin(t.Context(), ltoken, key.assert(lopts, []byte("0123456789abcdef"))); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong handle: %v", err)
	}

	// Removing a passkey needs a recent confirmation; the last factor takes
	// the recovery codes with it.
	if err := e.svc.DeletePasskey(ctx, info.ID); err != nil {
		t.Fatal(err)
	}
	if e.log.count("auth.passkey.remove", audit.Success) != 1 {
		t.Fatal("removal not audited")
	}
	if err := e.svc.DeletePasskey(ctx, info.ID); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if res, err := e.svc.Login(t.Context(), "ada@example.com", pw); err != nil || res.Session == nil {
		t.Fatalf("after removing the passkey: %+v %v", res, err)
	}
}
