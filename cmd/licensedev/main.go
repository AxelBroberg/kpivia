// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Command licensedev is a development tool for the license package: it
// generates signing keys and signs test licenses. It is not part of the
// product (the Dockerfile and release builds only build ./cmd/kpivia) and
// must never be used with production keys; the issuing service lives in a
// private repository.
//
//	go run ./cmd/licensedev keygen
//	go run ./cmd/licensedev sign -key <private> -kid dev -company "Acme AB" -plan business -seats 10 -days 30
//	go run ./cmd/licensedev verify -pub <public> -kid dev <license key>
//
// Keys are unpadded base64url. The server only trusts the keys compiled into
// license.TrustedKeys, so a development license verifies in tests that build
// their own Keyring.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/license"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "licensedev:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, now time.Time) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: licensedev keygen | sign | verify")
	}
	switch args[0] {
	case "keygen":
		pub, priv, err := license.GenerateKey()
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "public:  %s\nprivate: %s\n", license.EncodeKey(pub), license.EncodeKey(priv))
		return nil
	case "sign":
		return sign(args[1:], out, now)
	case "verify":
		return verify(args[1:], out, now)
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func sign(args []string, out io.Writer, now time.Time) error {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	key := fs.String("key", "", "private key from keygen (required)")
	kid := fs.String("kid", "dev", "key id")
	id := fs.String("id", "", "license id (default dev-<unix time>)")
	company := fs.String("company", "Development", "licensee")
	plan := fs.String("plan", "business", "business or enterprise")
	features := fs.String("features", "", "comma-separated extra features")
	seats := fs.Int("seats", 10, "full seats")
	viewers := fs.Int("viewers", 0, "viewer seats")
	days := fs.Int("days", 30, "validity in days from now")
	instance := fs.String("instance", "", "bind to an instance id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	priv, err := license.DecodePrivateKey(*key)
	if err != nil {
		return err
	}
	if *id == "" {
		*id = fmt.Sprintf("dev-%d", now.Unix())
	}
	c := license.Claims{
		ID: *id, Company: *company, Plan: license.Plan(*plan), Seats: *seats, ViewerSeats: *viewers,
		NotBefore: now.Unix(), Expires: now.Add(time.Duration(*days) * 24 * time.Hour).Unix(), InstanceID: *instance,
	}
	for _, f := range strings.Split(*features, ",") {
		if f = strings.TrimSpace(f); f != "" {
			c.Features = append(c.Features, f)
		}
	}
	tok, err := license.Sign(priv, *kid, c)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, tok)
	return nil
}

func verify(args []string, out io.Writer, now time.Time) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	pubS := fs.String("pub", "", "public key from keygen (required)")
	kid := fs.String("kid", "dev", "key id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: licensedev verify -pub <key> [-kid id] <license key>")
	}
	pub, err := license.DecodePublicKey(*pubS)
	if err != nil {
		return err
	}
	c, err := license.Verify(fs.Arg(0), license.Keyring{*kid: pub}, license.Options{Now: now})
	if c != nil {
		fmt.Fprintf(out, "id=%s company=%q plan=%s seats=%d viewers=%d features=%v nbf=%s exp=%s\n",
			c.ID, c.Company, c.Plan, c.Seats, c.ViewerSeats, c.Features,
			c.NotBeforeTime().Format(time.RFC3339), c.ExpiresTime().Format(time.RFC3339))
	}
	return err
}
