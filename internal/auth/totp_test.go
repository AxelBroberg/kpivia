// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"strings"
	"testing"
	"time"
)

// RFC 6238 appendix B test vectors for HMAC-SHA-1 (8 digits), secret
// "12345678901234567890".
func TestTOTPRFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, tc := range []struct {
		unix int64
		want string
	}{
		{59, "94287082"},
		{1111111109, "07081804"},
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"},
		{20000000000, "65353130"},
	} {
		got := hotp(secret, uint64(tc.unix/30), 8)
		if got != tc.want {
			t.Errorf("t=%d: got %s, want %s", tc.unix, got, tc.want)
		}
	}
	// The 6-digit code is the low six digits of the 8-digit one.
	if got := totpCode(secret, 59/30); got != "287082" {
		t.Errorf("6-digit code: %s", got)
	}
}

func TestVerifyTOTPSkewAndReplay(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111109, 0)
	cur := totpStep(now)

	step, ok := verifyTOTP(secret, totpCode(secret, cur), now, 0)
	if !ok || step != cur {
		t.Fatalf("current step: %d %v", step, ok)
	}
	for _, d := range []int64{-1, 1} {
		if _, ok := verifyTOTP(secret, totpCode(secret, cur+d), now, 0); !ok {
			t.Errorf("step %+d rejected", d)
		}
	}
	for _, d := range []int64{-2, 2} {
		if _, ok := verifyTOTP(secret, totpCode(secret, cur+d), now, 0); ok {
			t.Errorf("step %+d accepted", d)
		}
	}
	// Replay: the same step, or an older one, is refused once a step was used.
	if _, ok := verifyTOTP(secret, totpCode(secret, cur), now, cur); ok {
		t.Error("replayed code accepted")
	}
	if _, ok := verifyTOTP(secret, totpCode(secret, cur-1), now, cur); ok {
		t.Error("older code accepted after a newer one was used")
	}
	// Spaces are ignored; wrong length and non-digits are refused.
	c := totpCode(secret, cur)
	if _, ok := verifyTOTP(secret, c[:3]+" "+c[3:], now, 0); !ok {
		t.Error("spaced code rejected")
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef", "000000"[:5] + "x"} {
		if _, ok := verifyTOTP(secret, bad, now, 0); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestTOTPURI(t *testing.T) {
	u := totpURI("Kpivia", "ada@example.com", []byte("12345678901234567890"))
	for _, want := range []string{
		"otpauth://totp/Kpivia:ada@example.com?",
		"secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ",
		"issuer=Kpivia", "digits=6", "period=30", "algorithm=SHA1",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("%s missing from %s", want, u)
		}
	}
}

func TestRecoveryCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c, err := newRecoveryCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != 19 || c[4] != '-' || c[9] != '-' || c[14] != '-' {
			t.Fatalf("format %q", c)
		}
		if !looksLikeRecoveryCode(c) {
			t.Fatalf("%q not accepted by its own validator", c)
		}
		if seen[c] {
			t.Fatalf("duplicate %q", c)
		}
		seen[c] = true
	}
	c, _ := newRecoveryCode()
	// Case, separators and look-alike letters do not matter.
	variant := strings.ToLower(strings.ReplaceAll(c, "-", " "))
	if string(recoveryHash(c)) != string(recoveryHash(variant)) {
		t.Error("normalisation differs")
	}
	if string(recoveryHash("0000-0000-0000-0000")) != string(recoveryHash("oooo-OOOO-0000-0000")) {
		t.Error("look-alikes differ")
	}
	if string(recoveryHash(c)) == string(recoveryHash("0000-0000-0000-0000")) {
		t.Error("distinct codes collide")
	}
	if looksLikeRecoveryCode("abc") || looksLikeRecoveryCode("UUUU-UUUU-UUUU-UUUU") {
		t.Error("garbage accepted")
	}
}
