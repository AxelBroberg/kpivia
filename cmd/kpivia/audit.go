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

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/config"
	"github.com/AxelBroberg/kpivia/internal/platform/database"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

const auditUsage = `Usage: kpivia audit verify [-json]

Checks the integrity of the audit log: recomputes the hash chain of every
event, checks that no event is missing and that the chain head matches the
last event, and checks stored personal data against its digest. Exits with
status 1 and lists the problems if the log was tampered with.

Run it against a read-only role if you like; it only reads. Record the
printed head hash somewhere outside the database (or rely on SIEM export):
a later run whose chain no longer contains that hash proves a rewrite.

Connects with KPIVIA_DATABASE_URL.
`

var errNoAuditSubcommand = errors.New("audit: expected subcommand verify")

// errAuditTampered makes the command fail after printing its report.
var errAuditTampered = errors.New("audit log integrity check failed")

func auditCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, auditUsage) }
	asJSON := fs.Bool("json", false, "print the report as JSON")
	if len(args) == 0 {
		fs.Usage()
		return errNoAuditSubcommand
	}
	sub, rest := args[0], args[1:] // #nosec G602 -- len(args) > 0 checked above
	if sub != "verify" {
		fs.Usage()
		return errNoAuditSubcommand
	}
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("audit verify: unexpected arguments %q", fs.Args())
	}

	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	if cfg.Database.URL == "" {
		return database.ErrNoURL
	}
	// A verification may read millions of rows: no statement timeout.
	cfg.Database.StatementTimeout = 0
	logger := logging.New(stderr, cfg.Log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Connect(ctx, cfg.Database, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	rep, err := audit.Verify(ctx, pool)
	if err != nil {
		return fmt.Errorf("audit verify: %w", err)
	}
	if err := printAuditReport(stdout, rep, *asJSON); err != nil {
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
