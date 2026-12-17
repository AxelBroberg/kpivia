// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package branding_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/branding"
	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
	"github.com/AxelBroberg/kpivia/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

var png = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)

func TestNormalise(t *testing.T) {
	got, err := branding.Normalise(branding.Settings{ProductName: "  Acme BI ", PrimaryColor: "#AABBCC", Font: "serif"})
	if err != nil || got.ProductName != "Acme BI" || got.PrimaryColor != "#aabbcc" {
		t.Fatalf("Normalise = %+v, %v", got, err)
	}
	for name, s := range map[string]branding.Settings{
		"bad colour":   {PrimaryColor: "red"},
		"short colour": {PrimaryColor: "#abc"},
		"bad font":     {Font: "comic"},
		"newline name": {ProductName: "Acme\nBcc: x@example.test"},
		"long name":    {ProductName: strings.Repeat("a", 61)},
		"long footer":  {EmailFooter: strings.Repeat("a", 1001)},
	} {
		if _, err := branding.Normalise(s); !errors.Is(err, branding.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestDetectLogo(t *testing.T) {
	svg := `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1"/></svg>`
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"png":  {png, "image/png"},
		"jpeg": {[]byte("\xff\xd8\xff\xe0abc"), "image/jpeg"},
		"webp": {[]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "image/webp"},
		"svg":  {[]byte(svg), "image/svg+xml"},
	} {
		if got, err := branding.DetectLogo(tc.data); err != nil || got != tc.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, tc.want)
		}
	}
	for name, data := range map[string][]byte{
		"empty":         {},
		"text":          []byte("hello"),
		"html":          []byte("<html><svg></svg></html>"),
		"svg script":    []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"svg onload":    []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		"svg foreign":   []byte(`<svg><foreignObject><div/></foreignObject></svg>`),
		"svg js href":   []byte(`<svg><a href="javascript:alert(1)"><rect/></a></svg>`),
		"too big":       append(append([]byte{}, png...), make([]byte, branding.MaxLogoBytes)...),
		"svg w/ entity": []byte(`<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY x "y">]><svg/>`),
	} {
		if _, err := branding.DetectLogo(data); !errors.Is(err, branding.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestApplyToEmail(t *testing.T) {
	msg := kmail.Message{Subject: "Invitation to Kpivia", Text: "Welcome to Kpivia.\n"}
	got := branding.Apply(branding.Settings{ProductName: "Acme BI", EmailHeader: "Acme Corp", EmailFooter: "Questions? help@acme.test"}, msg)
	if got.Subject != "Invitation to Acme BI" {
		t.Errorf("subject = %q", got.Subject)
	}
	want := "Acme Corp\n\nWelcome to Acme BI.\n\n-- \nQuestions? help@acme.test\n"
	if got.Text != want {
		t.Errorf("text = %q, want %q", got.Text, want)
	}
	if same := branding.Apply(branding.Settings{}, msg); same.Subject != msg.Subject || same.Text != msg.Text {
		t.Errorf("empty branding changed the message: %+v", same)
	}
}

type recorder struct{ actions []string }

func (r *recorder) Record(_ context.Context, e audit.Event) error {
	r.actions = append(r.actions, e.Action)
	return nil
}

func TestService(t *testing.T) {
	pgtest.Skip(t)
	db := pgtest.New(t)
	rec := &recorder{}
	svc := branding.New(db.Pool, rec, func(context.Context) audit.Actor { return audit.Actor{Type: audit.ActorSystem} })
	ctx := t.Context()

	p, err := svc.Get(ctx)
	if err != nil || p.ProductName != "" || p.LogoVersion != 0 {
		t.Fatalf("defaults = %+v, %v", p, err)
	}
	if _, ok, err := svc.Logo(ctx); ok || err != nil {
		t.Fatalf("Logo without one = %v, %v", ok, err)
	}

	p, err = svc.Update(ctx, branding.Settings{ProductName: "Acme BI", PrimaryColor: "#0a7d5a", Font: "humanist", EmailFooter: "hi"})
	if err != nil || p.ProductName != "Acme BI" || p.PrimaryColor != "#0a7d5a" || p.Font != "humanist" {
		t.Fatalf("Update = %+v, %v", p, err)
	}
	if _, err := svc.Update(ctx, branding.Settings{PrimaryColor: "nope"}); !errors.Is(err, branding.ErrInvalid) {
		t.Fatalf("invalid update: %v", err)
	}
	if p, _ = svc.Get(ctx); p.ProductName != "Acme BI" {
		t.Errorf("invalid update changed settings: %+v", p)
	}

	p, err = svc.SetLogo(ctx, png)
	if err != nil || p.LogoVersion != 1 {
		t.Fatalf("SetLogo = %+v, %v", p, err)
	}
	if p.ProductName != "Acme BI" {
		t.Errorf("SetLogo reset the settings: %+v", p)
	}
	if p, err = svc.SetLogo(ctx, png); err != nil || p.LogoVersion != 2 {
		t.Fatalf("second SetLogo = %+v, %v", p, err)
	}
	l, ok, err := svc.Logo(ctx)
	if err != nil || !ok || l.ContentType != "image/png" || len(l.Data) != len(png) {
		t.Fatalf("Logo = %+v, %v, %v", l, ok, err)
	}
	if _, err := svc.SetLogo(ctx, []byte("not an image")); !errors.Is(err, branding.ErrInvalid) {
		t.Fatalf("bad logo: %v", err)
	}
	if p, err = svc.DeleteLogo(ctx); err != nil || p.LogoVersion != 0 {
		t.Fatalf("DeleteLogo = %+v, %v", p, err)
	}
	if _, ok, _ := svc.Logo(ctx); ok {
		t.Error("logo still there after delete")
	}
	want := []string{"branding.update", "branding.logo.update", "branding.logo.update", "branding.logo.delete"}
	if strings.Join(rec.actions, ",") != strings.Join(want, ",") {
		t.Errorf("audit = %v, want %v", rec.actions, want)
	}
}
