// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
)

const backupUsage = `Usage:
  kpivia backup [-o file]
  kpivia restore -yes file

backup writes a PostgreSQL custom-format dump of the metadata database
(KPIVIA_DATABASE_URL) with pg_dump, to kpivia-<timestamp>.dump by default. The
file is created with mode 0600 and never overwritten.

restore loads such a dump with pg_restore, replacing the objects in it. It is
destructive and only runs with -yes. Stop all Kpivia processes first, then run
"kpivia migrate up" with the release you are restoring for.

Both need the PostgreSQL client tools (pg_dump, pg_restore) on the PATH; the
container image does not ship them, so run these from a host or sidecar that
has them. The database password is passed to them through the environment, not
on the command line. Back up the encryption key (KPIVIA_ENCRYPTION_KEYS)
separately: a dump without it cannot decrypt stored secrets.
`

// pgEnv turns a PostgreSQL DSN (URL or key=value) into the libpq environment
// variables of its connection, so that the password never appears in a
// process listing.
func pgEnv(dsn string) ([]string, error) {
	cc, err := pgconn.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("KPIVIA_DATABASE_URL is not a valid PostgreSQL connection string")
	}
	env := []string{
		"PGHOST=" + cc.Host, "PGPORT=" + strconv.Itoa(int(cc.Port)),
		"PGUSER=" + cc.User, "PGDATABASE=" + cc.Database,
	}
	if cc.Password != "" {
		env = append(env, "PGPASSWORD="+cc.Password)
	}
	if m := sslMode(dsn); m != "" {
		env = append(env, "PGSSLMODE="+m)
	}
	return env, nil
}

var sslRe = regexp.MustCompile(`(?:^|\s)sslmode=([a-z-]+)`)

func sslMode(dsn string) string {
	if u, err := url.Parse(dsn); err == nil && u.Scheme != "" {
		return u.Query().Get("sslmode")
	}
	if m := sslRe.FindStringSubmatch(dsn); m != nil {
		return m[1]
	}
	return ""
}

func backupCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, backupUsage) }
	out := fs.String("o", "", "output file (default kpivia-<timestamp>.dump)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("backup: unexpected arguments %q", fs.Args())
	}
	env, err := databaseEnv()
	if err != nil {
		return err
	}
	if *out == "" {
		*out = "kpivia-" + time.Now().UTC().Format("20060102T150405Z") + ".dump"
	}
	// O_EXCL: never overwrite a backup; 0600: it holds the whole database.
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	_ = f.Close()
	if err := runPG(env, stderr, "pg_dump", "--format=custom", "--no-owner", "--file", *out); err != nil {
		_ = os.Remove(*out)
		return err
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s\n", *out)
	return nil
}

func restoreCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, backupUsage) }
	yes := fs.Bool("yes", false, "confirm that the objects in the dump replace those in the database")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("restore: expected one dump file")
	}
	if !*yes {
		return errors.New("restore: this replaces data in the database; stop Kpivia and re-run with -yes")
	}
	env, err := databaseEnv()
	if err != nil {
		return err
	}
	if _, err := os.Stat(fs.Arg(0)); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	if err := runPG(env, stderr, "pg_restore", "--clean", "--if-exists", "--no-owner", "--exit-on-error", "--dbname", envValue(env, "PGDATABASE"), fs.Arg(0)); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(stdout, "restored; now run: kpivia migrate up")
	return nil
}

func databaseEnv() ([]string, error) {
	cfg, err := config.FromEnv()
	if err != nil {
		return nil, err
	}
	dsn := cfg.Database.URL
	if dsn == "" {
		return nil, database.ErrNoURL
	}
	return pgEnv(dsn)
}

// runPG runs a PostgreSQL client tool with the connection in its environment.
func runPG(env []string, stderr io.Writer, tool string, args ...string) error {
	path, err := exec.LookPath(tool)
	if err != nil {
		return fmt.Errorf("%s not found on the PATH: install the PostgreSQL client tools", tool)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd := exec.CommandContext(ctx, path, args...) // #nosec G204 -- fixed tool names, no user-controlled argv except the file path
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", tool, err)
	}
	return nil
}

func envValue(env []string, key string) string {
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, key+"="); ok {
			return v
		}
	}
	return ""
}
