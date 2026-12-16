// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package datasource

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"log/slog"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		network bool
		wantErr string
	}{
		{"ok", Config{Host: "db"}, true, ""},
		{"file ok", Config{Database: "x.db"}, false, ""},
		{"missing host", Config{}, true, "host is required"},
		{"bad port", Config{Host: "db", Port: 70000}, true, "out of range"},
		{"bad tls", Config{Host: "db", TLS: TLSConfig{Mode: "maybe"}}, true, "tls mode"},
		{"half client cert", Config{Host: "db", TLS: TLSConfig{ClientCertPEM: "x"}}, true, "set together"},
		{"ssh without key", Config{Host: "db", SSH: &SSHConfig{Host: "b", User: "u", HostKey: "k"}}, true, "private key or password"},
		{"ssh without host key", Config{Host: "db", SSH: &SSHConfig{Host: "b", User: "u", Password: "p"}}, true, "host key is required"},
		{"ssh on file connector", Config{SSH: &SSHConfig{}}, false, "network connector"},
		{"negative limits", Config{Host: "db", Limits: Limits{MaxRows: -1}}, true, "negative"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate(tt.network)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidConfig) || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want ErrInvalidConfig containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestLogValueHidesSecrets(t *testing.T) {
	cfg := Config{
		Host: "db", Username: "u", Password: "hunter2",
		TLS:     TLSConfig{ClientKeyPEM: "PRIVATE"},
		SSH:     &SSHConfig{Password: "sshsecret", PrivateKeyPEM: "KEY"},
		Options: map[string]string{"token": "opt-secret"},
	}
	var b strings.Builder
	slog.New(slog.NewTextHandler(&b, nil)).Info("x", "cfg", cfg)
	for _, s := range []string{"hunter2", "PRIVATE", "sshsecret", "KEY", "opt-secret"} {
		if strings.Contains(b.String(), s) {
			t.Errorf("log output contains secret %q: %s", s, b.String())
		}
	}
}

func TestLimitsWithDefaults(t *testing.T) {
	l := Limits{MaxOpenConns: 2, MaxConcurrentQueries: 8, MaxRows: 5}.WithDefaults()
	if l.MaxOpenConns != 2 || l.MaxConcurrentQueries != 2 || l.MaxIdleConns != 2 || l.MaxRows != 5 {
		t.Fatalf("WithDefaults = %+v", l)
	}
	if l.StatementTimeout != DefaultLimits.StatementTimeout {
		t.Fatalf("StatementTimeout = %v", l.StatementTimeout)
	}
}

// testCA issues a CA and a server certificate for "db.internal".
func testCA(t *testing.T) (caPEM string, server tls.Certificate) {
	t.Helper()
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(caDER)
	srvKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	srvTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "db.internal"},
		DNSNames:  []string{"db.internal"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	srvDER, err := x509.CreateCertificate(rand.Reader, srvTmpl, ca, &srvKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
	return caPEM, tls.Certificate{Certificate: [][]byte{srvDER}, PrivateKey: srvKey}
}

func handshake(t *testing.T, cert tls.Certificate, cfg *tls.Config) error {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		_ = c.(*tls.Conn).HandshakeContext(t.Context())
		_ = c.Close()
	}()
	var d net.Dialer
	raw, err := d.DialContext(t.Context(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
	return tls.Client(raw, cfg).HandshakeContext(t.Context())
}

func TestTLSBuild(t *testing.T) {
	caPEM, cert := testCA(t)
	otherCA, _ := testCA(t)

	if c, err := (TLSConfig{Mode: TLSDisable}).Build("db"); err != nil || c != nil {
		t.Fatalf("disable: %v %v", c, err)
	}
	cases := []struct {
		name    string
		cfg     TLSConfig
		host    string
		wantErr bool
	}{
		{"verify-full ok", TLSConfig{CACertPEM: caPEM}, "db.internal", false},
		{"verify-full wrong host", TLSConfig{CACertPEM: caPEM}, "10.0.0.5", true},
		{"verify-full server name override", TLSConfig{CACertPEM: caPEM, ServerName: "db.internal"}, "10.0.0.5", false},
		{"verify-full wrong CA", TLSConfig{CACertPEM: otherCA}, "db.internal", true},
		{"verify-ca ignores host", TLSConfig{Mode: TLSVerifyCA, CACertPEM: caPEM}, "10.0.0.5", false},
		{"verify-ca wrong CA", TLSConfig{Mode: TLSVerifyCA, CACertPEM: otherCA}, "10.0.0.5", true},
		{"require accepts anything", TLSConfig{Mode: TLSRequire}, "whatever", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := tc.cfg.Build(tc.host)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.MinVersion != tls.VersionTLS12 {
				t.Errorf("MinVersion = %x", cfg.MinVersion)
			}
			err = handshake(t, cert, cfg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("handshake err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
	if _, err := (TLSConfig{CACertPEM: "garbage"}).Build("db"); err == nil {
		t.Fatal("garbage CA accepted")
	}
}
