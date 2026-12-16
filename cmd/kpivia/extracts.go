// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/AxelBroberg/kpivia/internal/extract/store"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
)

// extractsCmd implements `kpivia extracts check`: it proves that the
// configured extract encryption works in this build and image, without a
// database. Used as a container smoke test.
func extractsCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("extracts", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: kpivia extracts check\n\nWrites and reads an encrypted scratch DuckDB database with the configured KPIVIA_EXTRACTS_ENCRYPTION and exits 1 if that fails.")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 || fs.Arg(0) != "check" {
		fs.Usage()
		return errors.New("extracts: expected the subcommand \"check\"")
	}
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	e := cfg.Extracts
	if err := store.CheckEncryption(context.Background(), store.Config{
		MemoryLimitMB: e.MemoryLimitMB, Threads: e.Threads, Encryption: e.Encryption, ExtensionDir: e.ExtensionDir,
	}); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "extract encryption %q works\n", e.Encryption)
	return err
}
