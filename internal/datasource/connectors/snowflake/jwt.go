// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package snowflake

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"
)

// parsePrivateKey reads an unencrypted PKCS#8 or PKCS#1 RSA private key in
// PEM form, the key pair authentication format of Snowflake.
func parsePrivateKey(pemText string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	if block == nil {
		return nil, errors.New("private key is not PEM encoded")
	}
	if strings.Contains(block.Type, "ENCRYPTED") {
		return nil, errors.New("encrypted private keys are not supported; store an unencrypted PKCS#8 key (Kpivia encrypts it at rest)")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rk, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("private key is not an RSA key")
		}
		return rk, nil
	}
	rk, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("private key is not a valid PKCS#8 or PKCS#1 RSA key")
	}
	return rk, nil
}

// accountForJWT returns the account name used in JWT claims: upper case,
// without the region or cloud suffix after the first dot.
func accountForJWT(account string) string {
	a := strings.ToUpper(strings.TrimSpace(account))
	if i := strings.IndexByte(a, '.'); i >= 0 {
		a = a[:i]
	}
	return a
}

// signJWT creates the short-lived RS256 token for key pair authentication.
func signJWT(key *rsa.PrivateKey, account, user string, now time.Time) (string, error) {
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(pub)
	qualified := accountForJWT(account) + "." + strings.ToUpper(user)
	claims := map[string]any{
		"iss": qualified + ".SHA256:" + base64.StdEncoding.EncodeToString(sum[:]),
		"sub": qualified,
		"iat": now.Unix(),
		"exp": now.Add(55 * time.Minute).Unix(),
	}
	enc := func(v any) (string, error) {
		b, err := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b), err
	}
	h, err := enc(map[string]string{"alg": "RS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	c, err := enc(claims)
	if err != nil {
		return "", err
	}
	signing := h + "." + c
	digest := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign: %w", err)
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}
