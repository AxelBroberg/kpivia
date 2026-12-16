// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

const migrateUsage = `Usage: kpivia migrate <up|down|status>

Manages the metadata database schema with the migrations built into this
binary. Concurrent runs (for example several replicas starting at once) are
serialised by a PostgreSQL advisory lock.

  up       apply all pending migrations
  down     roll back the most recent migration
  status   list migrations and whether they have been applied

Connects with KPIVIA_DATABASE_MIGRATE_URL if set, else KPIVIA_DATABASE_URL.
`

func migrate(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, migrateUsage) }
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("migrate: expected one of up, down or status")
	}
	action := fs.Arg(0)
	switch action {
	case "up", "down", "status":
	default:
		fs.Usage()
		return fmt.Errorf("migrate: unknown action %q", action)
	}

	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	if cfg.Database.URL == "" && cfg.Database.MigrateURL == "" {
		return database.ErrNoURL
	}
	if cfg.Database.URL == "" {
		cfg.Database.URL = cfg.Database.MigrateURL
	}
	logger := logging.New(stderr, cfg.Log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cc, err := database.MigrationConnConfig(cfg.Database)
	if err != nil {
		return err
	}
	m, err := database.NewMigrator(cc, logger)
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()
	if err := database.Wait(ctx, cfg.Database, logger, database.Describe(cc), m.Ping); err != nil {
		return err
	}

	switch action {
	case "up", "down":
		run := m.Up
		if action == "down" {
			run = m.Down
		}
		res, err := run(ctx)
		for _, r := range res {
			_, _ = fmt.Fprintf(stdout, "%s %05d %s (%s)\n", action, r.Version, r.Name, r.Duration.Round(time.Millisecond))
		}
		if err != nil {
			return err
		}
		if len(res) == 0 {
			_, _ = fmt.Fprintln(stdout, "no migrations to "+map[string]string{"up": "apply", "down": "roll back"}[action])
		}
		return nil
	default:
		st, err := m.Status(ctx)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "VERSION\tSTATE\tAPPLIED AT\tNAME")
		for _, s := range st {
			state, at := "pending", "-"
			if s.Applied {
				state, at = "applied", s.AppliedAt.UTC().Format(time.RFC3339)
			}
			_, _ = fmt.Fprintf(tw, "%05d\t%s\t%s\t%s\n", s.Version, state, at, s.Name)
		}
		return tw.Flush()
	}
}
