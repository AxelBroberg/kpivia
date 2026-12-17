// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth_test

import (
	"errors"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/auth"
)

func TestIntegrationFormatRegionIsSavedPerUser(t *testing.T) {
	e := newLifeEnv(t)

	u, err := e.svc.SetFormatRegion(e.admin, "sv-SE")
	if err != nil {
		t.Fatal(err)
	}
	if u.FormatRegion != "sv-SE" {
		t.Fatalf("region = %q, want sv-SE", u.FormatRegion)
	}
	got, err := e.svc.GetUser(e.admin, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FormatRegion != "sv-SE" {
		t.Fatalf("stored region = %q, want sv-SE", got.FormatRegion)
	}

	// Another person is not affected.
	other := e.activeUser(t, "bob@example.com")
	ob, err := e.svc.GetUser(e.admin, other)
	if err != nil {
		t.Fatal(err)
	}
	if ob.FormatRegion != "" {
		t.Fatalf("other user's region = %q, want empty", ob.FormatRegion)
	}

	// Empty follows the interface language again.
	if u, err = e.svc.SetFormatRegion(e.admin, ""); err != nil || u.FormatRegion != "" {
		t.Fatalf("clear: %v, %q", err, u.FormatRegion)
	}
}

func TestIntegrationFormatRegionRejectsUnsupportedValues(t *testing.T) {
	e := newLifeEnv(t)
	for _, bad := range []string{"xx-ZZ", "sv", "sv-se", "en-US; DROP TABLE users"} {
		if _, err := e.svc.SetFormatRegion(e.admin, bad); !errors.Is(err, auth.ErrInvalidRegion) {
			t.Errorf("%q: err = %v, want ErrInvalidRegion", bad, err)
		}
	}
}

func TestIntegrationLanguageIsSavedPerUser(t *testing.T) {
	e := newLifeEnv(t)
	u, err := e.svc.SetLanguage(e.admin, "nl-BE")
	if err != nil || u.Language != "nl-BE" {
		t.Fatalf("set: %v, %q", err, u.Language)
	}
	got, err := e.svc.GetUser(e.admin, u.ID)
	if err != nil || got.Language != "nl-BE" {
		t.Fatalf("stored: %v, %q", err, got.Language)
	}
	other := e.activeUser(t, "carol@example.com")
	if ob, err := e.svc.GetUser(e.admin, other); err != nil || ob.Language != "" {
		t.Fatalf("other user's language = %q (%v), want empty", ob.Language, err)
	}
	for _, bad := range []string{"xx", "sv-SE", "SV", "sv; DROP"} {
		if _, err := e.svc.SetLanguage(e.admin, bad); !errors.Is(err, auth.ErrInvalidLanguage) {
			t.Errorf("%q: err = %v, want ErrInvalidLanguage", bad, err)
		}
	}
}
