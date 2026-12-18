// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/license"
)

func TestKeygenSignVerify(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	if err := run([]string{"keygen"}, &out, now); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	pub := strings.TrimSpace(strings.TrimPrefix(lines[0], "public:"))
	priv := strings.TrimSpace(strings.TrimPrefix(lines[1], "private:"))

	out.Reset()
	if err := run([]string{"sign", "-key", priv, "-plan", "enterprise", "-seats", "50", "-features", "saml, scim", "-days", "10"}, &out, now); err != nil {
		t.Fatal(err)
	}
	tok := strings.TrimSpace(out.String())

	out.Reset()
	if err := run([]string{"verify", "-pub", pub, tok}, &out, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "plan=enterprise") || !strings.Contains(out.String(), "seats=50") {
		t.Fatalf("output = %q", out.String())
	}
	err := run([]string{"verify", "-pub", pub, tok}, &out, now.Add(30*24*time.Hour))
	if !errors.Is(err, license.ErrExpired) {
		t.Fatalf("err = %v", err)
	}
	if err := run([]string{"sign", "-key", "bad"}, &out, now); err == nil {
		t.Fatal("bad key accepted")
	}
	if err := run([]string{"nope"}, &out, now); err == nil {
		t.Fatal("unknown command accepted")
	}
}
