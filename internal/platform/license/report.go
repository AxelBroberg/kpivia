// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package license

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

// ReportAlgorithm names how SignReport authenticates a usage report.
const ReportAlgorithm = "HMAC-SHA256"

// SignReport authenticates payload (a usage report the administrator exports
// by hand and sends to the vendor) with a key derived from the license key.
// The issuer holds the license key it issued and can therefore verify the
// report; nothing about it is sent automatically. It returns false when the
// installation has no genuine license key.
func (m *Manager) SignReport(payload []byte) (string, bool) {
	if m == nil {
		return "", false
	}
	m.mu.RLock()
	token := m.token
	m.mu.RUnlock()
	if token == "" {
		return "", false
	}
	return base64.RawURLEncoding.EncodeToString(reportMAC(token, payload)), true
}

// VerifyReport reports whether signature is SignReport's output for payload
// under the license key token. The issuing service uses it.
func VerifyReport(token string, payload []byte, signature string) bool {
	got, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	return hmac.Equal(got, reportMAC(token, payload))
}

func reportMAC(token string, payload []byte) []byte {
	key := sha256.Sum256([]byte("kpivia-usage-report-v1\x00" + token))
	h := hmac.New(sha256.New, key[:])
	h.Write(payload)
	return h.Sum(nil)
}
