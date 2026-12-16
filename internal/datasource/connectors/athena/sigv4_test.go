// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package athena

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// The get-vanilla case of the AWS Signature Version 4 test suite.
func TestSignV4Vanilla(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://example.amazonaws.com/", nil)
	now := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
	signV4(req, nil, "AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "", "us-east-1", "service", now)
	want := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, " +
		"SignedHeaders=host;x-amz-date, Signature=5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"
	if got := req.Header.Get("Authorization"); got != want {
		t.Errorf("Authorization = %q\nwant %q", got, want)
	}
}

func TestSignV4SessionTokenAndHeaders(t *testing.T) {
	req, _ := http.NewRequest(http.MethodPost, "https://athena.eu-north-1.amazonaws.com/", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AmazonAthena.GetQueryExecution")
	signV4(req, []byte("{}"), "AK", "SK", "TOKEN", "eu-north-1", "athena", time.Unix(1_700_000_000, 0))
	auth := req.Header.Get("Authorization")
	if !strings.Contains(auth, "SignedHeaders=content-type;host;x-amz-date;x-amz-security-token;x-amz-target,") {
		t.Errorf("Authorization = %q", auth)
	}
	if req.Header.Get("X-Amz-Security-Token") != "TOKEN" || req.Header.Get("X-Amz-Date") != "20231114T221320Z" {
		t.Errorf("headers = %v", req.Header)
	}
}

func TestAwsEscape(t *testing.T) {
	if got := awsEscape("a b/c~d*é"); got != "a%20b%2Fc~d%2A%C3%A9" {
		t.Errorf("awsEscape = %q", got)
	}
}
