// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

const auditUsage = `Usage:
  kpivia audit verify [-json]
  kpivia audit export [-after SEQ] [-to SEQ] [-personal=false]

verify checks the integrity of the audit log: recomputes the hash chain of every
event, checks that no event is missing and that the chain head matches the
last event, and checks stored personal data against its digest. Exits with
status 1 and lists the problems if the log was tampered with.

Run it against a read-only role if you like; it only reads. Record the
printed head hash somewhere outside the database (or rely on SIEM export):
a later run whose chain no longer contains that hash proves a rewrite.

export writes events as JSON Lines to standard output, for a SIEM import
or an archive: events after sequence number -after (default 0, the
start) up to -to (default: the end). -personal=false leaves out actor
names, client IPs and user agents.

Both connect with KPIVIA_DATABASE_URL.
`

var errNoAuditSubcommand = errors.New("audit: expected subcommand verify or export")

// errAuditTampered makes the command fail after printing its report.
var errAuditTampered = errors.New("audit log integrity check failed")

func auditCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, auditUsage) }
	if len(args) == 0 {
		fs.Usage()
		return errNoAuditSubcommand
	}
	sub, rest := args[0], args[1:] // #nosec G602 -- len(args) > 0 checked above
	switch sub {
	case "verify":
		asJSON := fs.Bool("json", false, "print the report as JSON")
		if err := parseNoArgs(fs, rest); err != nil {
			return err
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			return auditVerify(ctx, pool, stdout, *asJSON)
		})
	case "export":
		after := fs.Int64("after", 0, "export events after this sequence number")
		to := fs.Int64("to", 0, "export events up to this sequence number (0: all)")
		personal := fs.Bool("personal", true, "include actor names, client IPs and user agents")
		if err := parseNoArgs(fs, rest); err != nil {
			return err
		}
		if *after < 0 || *to < 0 || (*to > 0 && *to <= *after) {
			return errors.New("audit export: -to must be greater than -after")
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			_, err := audit.WriteJSONL(ctx, pool, stdout, *after, *to, *personal)
			return err
		})
	default:
		fs.Usage()
		return errNoAuditSubcommand
	}
}

func parseNoArgs(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("audit: unexpected arguments %q", fs.Args())
	}
	return nil
}

// withAuditDB connects to the database for a read-only audit command.
func withAuditDB(stderr io.Writer, fn func(context.Context, *pgxpool.Pool) error) error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	if cfg.Database.URL == "" {
		return database.ErrNoURL
	}
	// Reading millions of rows takes time: no statement timeout.
	cfg.Database.StatementTimeout = 0
	logger := logging.New(stderr, cfg.Log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Connect(ctx, cfg.Database, logger)
	if err != nil {
		return err
	}
	defer pool.Close()
	return fn(ctx, pool)
}

func auditVerify(ctx context.Context, pool *pgxpool.Pool, stdout io.Writer, asJSON bool) error {
	rep, err := audit.Verify(ctx, pool)
	if err != nil {
		return fmt.Errorf("audit verify: %w", err)
	}
	if err := printAuditReport(stdout, rep, asJSON); err != nil {
		return err
	}
	if !rep.OK() {
		return errAuditTampered
	}
	return nil
}

func printAuditReport(w io.Writer, rep audit.Report, asJSON bool) error {
	if asJSON {
		problems := make([]map[string]any, 0, len(rep.Problems))
		for _, p := range rep.Problems {
			problems = append(problems, map[string]any{"seq": p.Seq, "reason": p.Reason})
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"ok":            rep.OK(),
			"events":        rep.Events,
			"pseudonymised": rep.Pseudonymised,
			"headSeq":       rep.HeadSeq,
			"headHash":      hex.EncodeToString(rep.HeadHash),
			"problemCount":  rep.ProblemCount,
			"problems":      problems,
		})
	}
	status := "OK"
	if !rep.OK() {
		status = fmt.Sprintf("FAILED (%d problems)", rep.ProblemCount)
	}
	_, err := fmt.Fprintf(w, "audit log: %s\nevents: %d (%d pseudonymised)\nhead: seq %d, hash %s\n",
		status, rep.Events, rep.Pseudonymised, rep.HeadSeq, hex.EncodeToString(rep.HeadHash))
	for _, p := range rep.Problems {
		if err == nil {
			_, err = fmt.Fprintf(w, "  %s\n", p)
		}
	}
	if err == nil && rep.ProblemCount > len(rep.Problems) {
		_, err = fmt.Fprintf(w, "  ... and %d more\n", rep.ProblemCount-len(rep.Problems))
	}
	return err
}
