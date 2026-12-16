// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package delivery

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
)

func TestEgressPermits(t *testing.T) {
	e, err := NewEgress([]string{"10.1.0.0/16"})
	if err != nil {
		t.Fatal(err)
	}
	for addr, want := range map[string]bool{
		"93.184.216.34":          true,
		"2606:2800:220:1::1":     true,
		"127.0.0.1":              false,
		"::1":                    false,
		"10.0.0.5":               false,
		"10.1.2.3":               true, // allowlisted
		"172.16.0.1":             false,
		"192.168.1.1":            false,
		"100.64.0.1":             false,
		"169.254.169.254":        false,
		"::ffff:169.254.169.254": false,
		"::ffff:127.0.0.1":       false,
		"fd00:ec2::254":          false,
		"fc00::1":                false,
	} {
		if got := e.Permits(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Permits(%s) = %v, want %v", addr, got, want)
		}
	}
	// Metadata stays denied even when an administrator allows its range.
	e2, _ := NewEgress([]string{"169.254.0.0/16", "127.0.0.0/8"})
	if e2.Permits(netip.MustParseAddr("169.254.169.254")) {
		t.Error("metadata address allowed through the allowlist")
	}
	if !e2.Permits(netip.MustParseAddr("127.0.0.1")) {
		t.Error("allowlisted loopback denied")
	}
}

type fakeResolver map[string][]netip.Addr

func (f fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	return f[host], nil
}

func TestDialDeniesRebindingAndMixedAnswers(t *testing.T) {
	e := &Egress{Resolver: fakeResolver{
		"evil.test":  {netip.MustParseAddr("127.0.0.1")},
		"mixed.test": {netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("169.254.169.254")},
	}}
	for _, h := range []string{"evil.test:443", "mixed.test:443", "127.0.0.1:443", "[::1]:443"} {
		if _, err := e.DialContext(t.Context(), "tcp", h); !errors.Is(err, ErrEgressDenied) {
			t.Errorf("%s: err = %v, want ErrEgressDenied", h, err)
		}
	}
}

func TestValidateURL(t *testing.T) {
	for _, bad := range []string{"", "http://example.com/x", "ftp://example.com", "https://u:p@example.com/", "https:///x", "https://169.254.169.254/", "example.com"} {
		if _, err := ValidateURL(bad); err == nil {
			t.Errorf("ValidateURL(%q) accepted", bad)
		}
	}
	if _, err := ValidateURL("https://hooks.slack.com/services/T/B/x"); err != nil {
		t.Error(err)
	}
}

func TestTargetValidate(t *testing.T) {
	good := []Target{{Kind: KindEmail, Address: "a@example.com"}, {Kind: KindWebhook, URL: "https://example.com/h"}}
	for _, g := range good {
		if err := g.Validate(); err != nil {
			t.Errorf("%+v: %v", g, err)
		}
	}
	bad := []Target{
		{Kind: KindEmail, Address: "A <a@example.com>"}, {Kind: KindEmail, Address: "a@example.com\r\nBcc: b@example.com"},
		{Kind: KindEmail}, {Kind: "sms"}, {Kind: KindSlack, URL: "http://example.com"},
	}
	for _, b := range bad {
		if err := b.Validate(); err == nil {
			t.Errorf("%+v accepted", b)
		}
	}
}

// loopbackRouter returns a Router that may reach the test server on loopback.
func loopbackRouter(t *testing.T, srv *httptest.Server) *Router {
	t.Helper()
	e, err := NewEgress([]string{"127.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	r := NewRouter(nil, e)
	r.Now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	r.client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs, MinVersion: tls.VersionTLS12}
	return r
}

func TestWebhookSignedAndSlackTeamsPayloads(t *testing.T) {
	type got struct {
		path, sig string
		body      []byte
	}
	ch := make(chan got, 4)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		ch <- got{r.URL.Path, r.Header.Get("X-Kpivia-Signature"), b}
	}))
	defer srv.Close()
	r := loopbackRouter(t, srv)
	m := Message{ID: "d1", Event: "report.delivered", Subject: "Sales <b>", Text: "Total & more", Link: "https://bi.example.com/q/1",
		Attachments: []Attachment{{Name: "a.csv", ContentType: "text/csv", Data: []byte("x")}}}

	if err := r.Deliver(t.Context(), Target{Kind: KindWebhook, URL: srv.URL + "/hook", Secret: "s3cret"}, m); err != nil {
		t.Fatal(err)
	}
	g := <-ch
	if want := Sign("s3cret", time.Unix(1_700_000_000, 0), g.body); g.sig != want || !strings.HasPrefix(g.sig, "t=1700000000,v1=") {
		t.Errorf("signature %q, want %q", g.sig, want)
	}
	var body struct {
		ID          string
		Event       string
		Attachments []struct{ Name string }
	}
	if err := json.Unmarshal(g.body, &body); err != nil || body.ID != "d1" || body.Event != "report.delivered" || len(body.Attachments) != 1 {
		t.Errorf("body = %s (%v)", g.body, err)
	}

	if err := r.Deliver(t.Context(), Target{Kind: KindSlack, URL: srv.URL + "/slack"}, m); err != nil {
		t.Fatal(err)
	}
	g = <-ch
	var sl struct{ Text string }
	_ = json.Unmarshal(g.body, &sl)
	if g.sig != "" || !strings.Contains(sl.Text, "Sales &lt;b&gt;") || !strings.Contains(sl.Text, "Open in Kpivia") {
		t.Errorf("slack text = %q sig=%q", sl.Text, g.sig)
	}
	if err := r.Deliver(t.Context(), Target{Kind: KindTeams, URL: srv.URL + "/teams"}, m); err != nil {
		t.Fatal(err)
	}
	g = <-ch
	if !strings.Contains(string(g.body), "AdaptiveCard") {
		t.Errorf("teams body = %s", g.body)
	}
}

func TestPostErrors(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "https://169.254.169.254/", http.StatusFound)
		case "/gone":
			w.WriteHeader(http.StatusNotFound)
		case "/limit":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	r := loopbackRouter(t, srv)
	var perm *PermanentError
	for path, permanent := range map[string]bool{"/redirect": true, "/gone": true, "/limit": false, "/boom": false} {
		err := r.Deliver(t.Context(), Target{Kind: KindWebhook, URL: srv.URL + path}, Message{})
		if err == nil || errors.As(err, &perm) != permanent {
			t.Errorf("%s: err = %v, permanent = %v", path, err, errors.As(err, &perm))
		}
	}
	// Default egress: the loopback test server is refused, permanently, and
	// the error does not echo the URL.
	r2 := NewRouter(nil, nil)
	err := r2.Deliver(t.Context(), Target{Kind: KindSlack, URL: srv.URL + "/services/T/B/token"}, Message{})
	if !errors.Is(err, ErrEgressDenied) || !errors.As(err, &perm) || strings.Contains(err.Error(), "token") {
		t.Errorf("err = %v", err)
	}
}

type fakeMail struct{ got []kmail.Message }

func (f *fakeMail) Send(_ context.Context, m kmail.Message) error {
	f.got = append(f.got, m)
	return nil
}

func TestEmail(t *testing.T) {
	r := NewRouter(nil, nil)
	if err := r.Deliver(t.Context(), Target{Kind: KindEmail, Address: "a@example.com"}, Message{}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v", err)
	}
	f := &fakeMail{}
	r = NewRouter(f, nil)
	err := r.Deliver(t.Context(), Target{Kind: KindEmail, Address: "a@example.com"}, Message{
		Subject: "S", Text: "T", Link: "https://bi.example.com/x", Attachments: []Attachment{{Name: "a.csv", ContentType: "text/csv", Data: []byte("x")}}})
	if err != nil || len(f.got) != 1 || f.got[0].To != "a@example.com" || len(f.got[0].Attachments) != 1 || !strings.Contains(f.got[0].Text, "https://bi.example.com/x") {
		t.Errorf("err = %v, got = %+v", err, f.got)
	}
}
