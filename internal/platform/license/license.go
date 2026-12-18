// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package license verifies Kpivia license keys. A key is a compact JWS
// (RFC 7515) signed with Ed25519 (alg EdDSA, RFC 8037) whose protected header
// names the signing key (kid). Verification is fully offline: the public keys
// that may sign licenses are compiled into the binary, and nothing is ever
// fetched or reported.
//
// Key rotation works through the kid. The binary trusts every key in its
// Keyring; the issuer starts signing with a new kid once releases that know
// the new public key are out, and old keys are dropped from the Keyring when
// the licenses signed with them have expired.
//
// Time handling: a license is valid from nbf to exp, both widened by
// ClockSkew (24 hours) so that a badly set clock on an air-gapped host does
// not lock people out. Verify returns the signature-checked claims together
// with ErrExpired or ErrNotYetValid so that callers can apply a grace period
// (see the entitlements layer); every other error returns no claims.
//
// This package only answers "is this key genuine and current". What a plan
// unlocks is decided elsewhere.
package license

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ClockSkew is the tolerance applied to nbf and exp.
const ClockSkew = 24 * time.Hour

// Issuer is the iss claim every license carries.
const Issuer = "kpivia"

// maxTokenBytes bounds what Verify parses; real keys are well under 2 KiB.
const maxTokenBytes = 16 << 10

// Plan is the commercial edition a license grants.
type Plan string

// Plans. Community is the edition without a license.
const (
	PlanCommunity  Plan = "community"
	PlanBusiness   Plan = "business"
	PlanEnterprise Plan = "enterprise"
)

// Valid reports whether p is a plan a license may carry. Community licenses
// do not exist: Community is what you have without one.
func (p Plan) Valid() bool { return p == PlanBusiness || p == PlanEnterprise }

// Claims are the license payload.
type Claims struct {
	// Issuer is "kpivia".
	Issuer string `json:"iss"`
	// ID uniquely identifies the license (for support and revocation lists).
	ID string `json:"lid"`
	// Company is the licensee.
	Company string `json:"company"`
	Plan    Plan   `json:"plan"`
	// Features lists feature identifiers granted in addition to the plan's
	// defaults; unknown identifiers are kept so that newer licenses work on
	// older binaries without error.
	Features []string `json:"features,omitempty"`
	// Seats is the number of full users; ViewerSeats the number of viewers.
	Seats       int `json:"seats"`
	ViewerSeats int `json:"viewer_seats"`
	// NotBefore and Expires are Unix seconds (nbf, exp).
	NotBefore int64 `json:"nbf"`
	Expires   int64 `json:"exp"`
	// InstanceID, when set, binds the license to one installation.
	InstanceID string `json:"instance_id,omitempty"`
}

// NotBeforeTime is NotBefore as a time.
func (c Claims) NotBeforeTime() time.Time { return time.Unix(c.NotBefore, 0).UTC() }

// ExpiresTime is Expires as a time.
func (c Claims) ExpiresTime() time.Time { return time.Unix(c.Expires, 0).UTC() }

// Errors returned by Verify. Use errors.Is.
var (
	ErrMalformed        = errors.New("license: malformed key")
	ErrUnknownKey       = errors.New("license: signed with an unknown key id")
	ErrBadSignature     = errors.New("license: invalid signature")
	ErrInvalidClaims    = errors.New("license: invalid claims")
	ErrExpired          = errors.New("license: expired")
	ErrNotYetValid      = errors.New("license: not yet valid")
	ErrInstanceMismatch = errors.New("license: issued for another installation")
)

// Keyring maps key ids to the public keys that may sign licenses.
type Keyring map[string]ed25519.PublicKey

// header is the protected JWS header.
type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ,omitempty"`
}

const (
	algEdDSA = "EdDSA"
	typ      = "kpivia-license+jwt"
)

var b64 = base64.RawURLEncoding

// Options tune Verify.
type Options struct {
	// Now is the current time. It is required (the zero value is rejected)
	// so that callers and tests inject their clock explicitly.
	Now time.Time
	// InstanceID is this installation's id. A license that carries an
	// instance_id only verifies when it equals it; licenses without one
	// verify everywhere. Empty skips the check.
	InstanceID string
}

// Verify checks token against keys and returns its claims.
//
// On ErrExpired and ErrNotYetValid the signature has been verified and the
// claims are returned along with the error.
func Verify(token string, keys Keyring, opts Options) (*Claims, error) {
	if opts.Now.IsZero() {
		return nil, errors.New("license: Options.Now is required")
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > maxTokenBytes {
		return nil, ErrMalformed
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, ErrMalformed
	}
	hb, err := b64.DecodeString(parts[0])
	if err != nil {
		return nil, ErrMalformed
	}
	var h header
	if err := strictJSON(hb, &h); err != nil {
		return nil, ErrMalformed
	}
	// Only EdDSA is accepted: never "none" and never a symmetric algorithm,
	// whatever the key ring contains.
	if h.Alg != algEdDSA || h.Kid == "" {
		return nil, ErrMalformed
	}
	pub, ok := keys[h.Kid]
	if !ok || len(pub) != ed25519.PublicKeySize {
		return nil, ErrUnknownKey
	}
	sig, err := b64.DecodeString(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, ErrBadSignature
	}
	if !ed25519.Verify(pub, []byte(parts[0]+"."+parts[1]), sig) {
		return nil, ErrBadSignature
	}
	pb, err := b64.DecodeString(parts[1])
	if err != nil {
		return nil, ErrMalformed
	}
	var c Claims
	if err := strictJSON(pb, &c); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidClaims, err)
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidClaims, err)
	}
	if c.InstanceID != "" && opts.InstanceID != "" && c.InstanceID != opts.InstanceID {
		return nil, ErrInstanceMismatch
	}
	if opts.Now.Before(c.NotBeforeTime().Add(-ClockSkew)) {
		return &c, ErrNotYetValid
	}
	if opts.Now.After(c.ExpiresTime().Add(ClockSkew)) {
		return &c, ErrExpired
	}
	return &c, nil
}

func (c Claims) validate() error {
	switch {
	case c.Issuer != Issuer:
		return errors.New("wrong issuer")
	case c.ID == "":
		return errors.New("missing license id")
	case !c.Plan.Valid():
		return fmt.Errorf("unknown plan %q", c.Plan)
	case c.Seats < 0 || c.ViewerSeats < 0:
		return errors.New("negative seats")
	case c.NotBefore <= 0 || c.Expires <= 0 || c.Expires <= c.NotBefore:
		return errors.New("invalid validity period")
	}
	return nil
}

// Sign produces a license key. It is used by the issuing service and by
// tests; the server never signs. Claims are validated first.
func Sign(priv ed25519.PrivateKey, kid string, c Claims) (string, error) {
	if kid == "" {
		return "", errors.New("license: empty key id")
	}
	if len(priv) != ed25519.PrivateKeySize {
		return "", errors.New("license: invalid private key")
	}
	if c.Issuer == "" {
		c.Issuer = Issuer
	}
	if err := c.validate(); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidClaims, err)
	}
	hb, err := json.Marshal(header{Alg: algEdDSA, Kid: kid, Typ: typ})
	if err != nil {
		return "", err
	}
	pb, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	signing := b64.EncodeToString(hb) + "." + b64.EncodeToString(pb)
	return signing + "." + b64.EncodeToString(ed25519.Sign(priv, []byte(signing))), nil
}

// GenerateKey creates a signing key pair.
func GenerateKey() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

// EncodeKey renders a key (public or private) as unpadded base64url, the
// format of the trusted key list and of the dev tool.
func EncodeKey(k []byte) string { return b64.EncodeToString(k) }

// DecodePublicKey parses a public key written by EncodeKey.
func DecodePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := b64.DecodeString(strings.TrimSpace(s))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("license: invalid public key")
	}
	return ed25519.PublicKey(b), nil
}

// DecodePrivateKey parses a private key written by EncodeKey.
func DecodePrivateKey(s string) (ed25519.PrivateKey, error) {
	b, err := b64.DecodeString(strings.TrimSpace(s))
	if err != nil || len(b) != ed25519.PrivateKeySize {
		return nil, errors.New("license: invalid private key")
	}
	return ed25519.PrivateKey(b), nil
}

// strictJSON decodes one JSON object and rejects unknown fields and
// trailing data.
func strictJSON(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return errors.New("trailing data")
	}
	return nil
}
