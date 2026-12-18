// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Command kpivia is the Kpivia BI server.
//
// Usage:
//
//	kpivia serve     start the HTTP server (configured via KPIVIA_* variables)
//	kpivia migrate   apply, roll back or list database migrations
//	kpivia backup    dump the metadata database with pg_dump; restore loads a dump
//	kpivia audit     verify the integrity of the audit log
//	kpivia keys      generate and rotate encryption keys
//	kpivia users     operator recovery of user accounts (reset-mfa)
//	kpivia validate  check semantic model YAML files
//	kpivia import-dbt convert dbt semantic models and metrics
//	kpivia models    push or pull models and policies as files (git sync)
//	kpivia content   push or pull collections, questions, dashboards, analyses and documents as files (git sync)
//	kpivia version   print build information
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/AxelBroberg/kpivia/internal/app"
	"github.com/AxelBroberg/kpivia/internal/crypto"
	"github.com/AxelBroberg/kpivia/internal/crypto/kms"
	"github.com/AxelBroberg/kpivia/internal/platform/buildinfo"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
	"github.com/AxelBroberg/kpivia/internal/platform/telemetry"
)

const usage = `Kpivia, self-hosted business intelligence.

Usage:
  kpivia <command> [flags]

Commands:
  serve     Start the HTTP server. Configure it with KPIVIA_* environment variables.
  migrate   Manage the database schema: migrate up|down|status.
  backup    Dump the database with pg_dump: backup [-o file]; restore -yes <file> loads a dump.
  audit     Check the audit log for tampering: audit verify.
  keys      Manage encryption keys: keys generate|rotate.
  users     Recover accounts: users reset-mfa -email <address>.
  extracts  Check extract storage: extracts check.
  validate  Check semantic model YAML files: validate <file or directory>...
  models    Sync models and policies with a directory in git: models push|pull <dir>
  content   Sync collections, questions, dashboards, analyses and documents with a directory in git: content push|pull <dir>
  import-dbt  Convert dbt semantic models and metrics: import-dbt -data-source NAME <project or manifest.json>
  version   Print build information.
  help      Show this help.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the CLI and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}

	var err error
	switch cmd, rest := args[0], args[1:]; cmd {
	case "serve":
		err = serve(rest, stderr)
	case "migrate":
		err = migrate(rest, stdout, stderr)
	case "backup":
		err = backupCmd(rest, stdout, stderr)
	case "restore":
		err = restoreCmd(rest, stdout, stderr)
	case "audit":
		err = auditCmd(rest, stdout, stderr)
	case "keys":
		err = keys(rest, stdout, stderr)
	case "users":
		err = usersCmd(rest, stdout, stderr)
	case "extracts":
		err = extractsCmd(rest, stdout, stderr)
	case "validate":
		err = validate(rest, stdout)
	case "import-dbt":
		err = importDBT(rest, stdout, stderr)
	case "models":
		err = modelsCmd(rest, stdout, stderr)
	case "content":
		err = contentCmd(rest, stdout, stderr)
	case "version", "--version", "-version":
		err = version(rest, stdout)
	case "help", "-h", "-help", "--help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "kpivia: unknown command %q\n\n%s", cmd, usage)
		return 2
	}

	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "kpivia: %v\n", err)
		return 1
	}
}

func serve(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: kpivia serve\n\nStarts the HTTP server. All settings come from KPIVIA_* environment variables.")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("serve: unexpected arguments %q", fs.Args())
	}

	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	logger := logging.New(os.Stderr, cfg.Log)
	bi := buildinfo.Get()
	logger.Info("starting kpivia", "version", bi.Version, "commit", bi.Commit, "go", bi.GoVersion)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.Database.URL == "" {
		return database.ErrNoURL
	}
	keyring, err := kms.LoadConfigured(ctx, cfg.Encryption.Keys, cfg.Encryption.KeysFile, cfg.Encryption.Providers)
	if err != nil {
		return err
	}
	// Telemetry comes first so that the database pool traces its queries
	// with the same providers; the App takes it over in app.New.
	tel, err := telemetry.New(ctx, cfg.Telemetry, logger)
	if err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	telOwned := false
	defer func() {
		if !telOwned {
			_ = tel.Shutdown(context.WithoutCancel(ctx))
		}
	}()

	pool, err := database.Connect(ctx, cfg.Database, logger,
		database.WithTelemetry(tel.TracerProvider(), tel.MeterProvider()))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.EnsureSchema(ctx, cfg.Database, pool, logger); err != nil {
		return err
	}

	telOwned = true
	opts := append([]app.Option{app.WithTelemetry(tel), app.WithDatabase(pool),
		app.WithCrypto(crypto.NewService(keyring))}, editionOptions()...)
	a, err := app.New(cfg, logger, opts...)
	if err != nil {
		return err
	}
	return a.Run(ctx)
}

func version(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(stdout)
	asJSON := fs.Bool("json", false, "print as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	bi := buildinfo.Get()
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]string{
			"version":   bi.Version,
			"commit":    bi.Commit,
			"buildTime": bi.BuildTime,
			"goVersion": bi.GoVersion,
		})
	}
	_, err := fmt.Fprintf(stdout, "kpivia %s (commit %s, built %s, %s)\n", bi.Version, bi.Commit, bi.BuildTime, bi.GoVersion)
	return err
}
