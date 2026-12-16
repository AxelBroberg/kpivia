// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 default; authenticator apps expect HMAC-SHA-1
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP parameters (RFC 6238 with the defaults every authenticator app
// supports: HMAC-SHA-1, 6 digits, 30 second steps).
const (
	totpDigits     = 6
	totpPeriod     = 30
	totpSecretSize = 20 // 160 bits, the HMAC-SHA-1 block recommendation of RFC 4226
	// totpSkew is the number of steps accepted before and after the current one.
	totpSkew = 1
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// newTOTPSecret returns a random shared secret.
func newTOTPSecret() ([]byte, error) {
	b := make([]byte, totpSecretSize)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

// totpSecretText is the secret as shown to users (Base32, no padding).
func totpSecretText(secret []byte) string { return base32NoPad.EncodeToString(secret) }

// totpURI is the otpauth:// URI that authenticator apps read from a QR code.
func totpURI(issuer, account string, secret []byte) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", totpSecretText(secret))
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(totpDigits))
	q.Set("period", fmt.Sprint(totpPeriod))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// hotp is RFC 4226 with the given number of digits.
func hotp(secret []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for range digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, bin%mod)
}

// totpStep returns the time step of t.
func totpStep(t time.Time) int64 { return t.Unix() / totpPeriod }

// totpCode returns the code for a time step.
func totpCode(secret []byte, step int64) string {
	return hotp(secret, uint64(step), totpDigits) //nolint:gosec // steps are positive
}

// verifyTOTP checks code against the steps around now. Only a step later
// than lastStep is accepted, so a code cannot be used twice (nor an older
// one after a newer was used). It returns the matched step. All candidate
// steps are always compared, in constant time.
func verifyTOTP(secret []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	code = strings.Join(strings.Fields(code), "")
	if len(code) != totpDigits {
		return 0, false
	}
	var matched int64
	found := 0
	cur := totpStep(now)
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		step := cur + d
		ok := subtle.ConstantTimeCompare([]byte(code), []byte(totpCode(secret, step)))
		if step > lastStep && ok == 1 {
			matched, found = step, 1
		}
	}
	return matched, found == 1
}
