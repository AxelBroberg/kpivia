// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/AxelBroberg/kpivia/internal/app"
	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/crypto/kms"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

const keysUsage = `Usage: kpivia keys <generate|rotate> [flags]

Manages the key encryption keys (KEKs) that protect secrets stored in the
database (see docs/operations/encryption.md).

  generate [-id ID]   print a new random keyring entry "id:base64key"
  rotate [-dry-run]   re-wrap every stored data key with the active KEK: the
                      first entry of KPIVIA_ENCRYPTION_PROVIDERS, otherwise the
                      first entry of KPIVIA_ENCRYPTION_KEYS(_FILE)

To rotate: put a new entry in front of the keyring or providers, restart all
servers, run "kpivia keys rotate", then remove the old entry and restart again.
`

func keys(args []string, stdout, stderr io.Writer) error {
	action, rest, ok := cutFirst(args)
	if !ok {
		_, _ = fmt.Fprint(stderr, keysUsage)
		return fmt.Errorf("keys: expected generate or rotate")
	}
	switch action {
	case "generate":
		return keysGenerate(rest, stdout, stderr)
	case "rotate":
		return keysRotate(rest, stdout, stderr)
	case "help", "-h", "-help", "--help":
		_, _ = fmt.Fprint(stdout, keysUsage)
		return nil
	default:
		_, _ = fmt.Fprint(stderr, keysUsage)
		return fmt.Errorf("keys: unknown action %q", action)
	}
}

func keysGenerate(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("keys generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	id := fs.String("id", "", "key ID (default: k<UTC timestamp>)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	entry, err := crypto.GenerateKeyEntry(*id)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, entry)
	return err
}

func keysRotate(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("keys rotate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "only count the values that would be re-wrapped")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	if cfg.Database.URL == "" {
		return database.ErrNoURL
	}
	logger := logging.New(stderr, cfg.Log)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ring, err := kms.LoadConfigured(ctx, cfg.Encryption.Keys, cfg.Encryption.KeysFile, cfg.Encryption.Providers)
	if err != nil {
		return err
	}

	pool, err := database.Connect(ctx, cfg.Database, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	svc := crypto.NewService(ring)
	stats, err := crypto.Rotate(ctx, pool, svc, app.EncryptedFields(), *dryRun)
	if !*dryRun {
		total := 0
		for _, st := range stats {
			total += st.Rewrapped
		}
		outcome := audit.Success
		if err != nil {
			outcome = audit.Failure
		}
		if aerr := audit.NewStore(pool).Record(ctx, audit.Event{
			Actor:   audit.Actor{Type: audit.ActorSystem, Name: "kpivia keys rotate"},
			Action:  "crypto.keys.rotate",
			Target:  audit.Target{Type: "encryption_key", ID: svc.ActiveKeyID()},
			Outcome: outcome,
			Details: map[string]any{"rewrapped": total},
		}); aerr != nil {
			err = errors.Join(err, fmt.Errorf("record audit event: %w", aerr))
		}
	}
	verb := "re-wrapped"
	if *dryRun {
		verb = "would re-wrap"
	}
	for _, s := range stats {
		_, _ = fmt.Fprintf(stdout, "%s: %s %d of %d values\n", s.Field, verb, s.Rewrapped, s.Scanned)
	}
	if err != nil {
		return err
	}
	if *dryRun {
		_, err = fmt.Fprintf(stdout, "active key is %q (dry run, nothing changed)\n", svc.ActiveKeyID())
		return err
	}
	_, err = fmt.Fprintf(stdout, "all values use key %q\n", svc.ActiveKeyID())
	return err
}

// cutFirst splits args into the first element and the rest.
func cutFirst(args []string) (first string, rest []string, ok bool) {
	for i, a := range args {
		return a, args[i+1:], true
	}
	return "", nil, false
}
