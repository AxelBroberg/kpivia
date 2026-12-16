package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/content/gitsync"
)

const contentUsage = `Usage:
  kpivia content push [-prune] [-dry-run] <dir>
  kpivia content pull [-prune] <dir>

Keeps collections, questions, dashboards and analyses in sync with a directory
in git (content as code, ADR-0023). Models and policies have their own command,
kpivia models:

  <dir>/content/                     the root collection
  <dir>/content/<slug>/collection.yaml   a collection: name and description
  <dir>/content/**/<slug>.<kind>.yaml    one item: id, name, description, definition

References to semantic models and data sources are written by name (model:
orders, dataSource: warehouse), so the files work in another installation as
long as it has models and data sources of those names. Items keep their id; a
dashboard refers to its questions by id.

push applies the directory to the database in one transaction. Collections are
matched by their path of names, items by id. New ones are created, changed ones
get a new version and unchanged ones are not touched, so pushing twice changes
nothing. With -prune, questions, dashboards and analyses that are not in the
directory are deleted, and then collections that are not in it and are empty.
Everything is validated first; if anything is wrong nothing is stored. -dry-run
validates and prints what would change.

pull writes the stored content to the directory. With -prune it also removes
files of content that no longer exists.

Access grants are not part of the files. Collections and items created by push
start without grants (administrators see them); share them in the application.
Both commands connect with KPIVIA_DATABASE_URL and are recorded in the audit
log as the system.
`

var errNoContentSubcommand = errors.New("content: expected subcommand push or pull")

func contentCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("content", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, contentUsage) }
	if len(args) == 0 {
		fs.Usage()
		return errNoContentSubcommand
	}
	sub, rest := args[0], args[1:] // #nosec G602 -- len(args) > 0 checked above
	switch sub {
	case "push":
		prune := fs.Bool("prune", false, "delete stored content that is not in the directory")
		dry := fs.Bool("dry-run", false, "validate and show what would change, store nothing")
		dir, err := parseDirArg(fs, rest)
		if err != nil {
			return err
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			return contentPush(ctx, pool, dir, *prune, *dry, stdout)
		})
	case "pull":
		prune := fs.Bool("prune", false, "remove files of content that no longer exists")
		dir, err := parseDirArg(fs, rest)
		if err != nil {
			return err
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			return contentPull(ctx, pool, dir, *prune, stdout)
		})
	default:
		fs.Usage()
		return errNoContentSubcommand
	}
}

func contentPush(ctx context.Context, pool *pgxpool.Pool, dir string, prune, dry bool, stdout io.Writer) error {
	tree, err := gitsync.Read(dir)
	if err != nil {
		return fmt.Errorf("content push: %w", err)
	}
	names, err := gitsync.LoadNames(ctx, pool)
	if err != nil {
		return err
	}
	plan, err := gitsync.Apply(ctx, pool, audit.NewStore(pool), tree, names, gitsync.Options{Prune: prune, DryRun: dry})
	var verr *gitsync.ValidationError
	if errors.As(err, &verr) {
		for _, is := range verr.Issues {
			_, _ = fmt.Fprintln(stdout, is)
		}
		return fmt.Errorf("%w: nothing was stored", errInvalid)
	}
	if err != nil {
		return fmt.Errorf("content push: %w", err)
	}
	verb := ""
	if dry {
		verb = "would be "
	}
	for _, g := range []struct {
		what  string
		names []string
	}{{"created", plan.Created}, {"updated", plan.Updated}, {"moved", plan.Moved}, {"deleted", plan.Deleted}} {
		for _, n := range g.names {
			_, _ = fmt.Fprintf(stdout, "%s%s: %s\n", verb, g.what, n)
		}
	}
	_, err = fmt.Fprintf(stdout, "%d created, %d updated, %d moved, %d unchanged, %d deleted%s\n",
		len(plan.Created), len(plan.Updated), len(plan.Moved), plan.Unchanged, len(plan.Deleted), map[bool]string{true: " (dry run)"}[dry])
	return err
}

func contentPull(ctx context.Context, pool *pgxpool.Pool, dir string, prune bool, stdout io.Writer) error {
	names, err := gitsync.LoadNames(ctx, pool)
	if err != nil {
		return err
	}
	tree, err := gitsync.Export(ctx, pool, names)
	if err != nil {
		return fmt.Errorf("content pull: %w", err)
	}
	removed, err := gitsync.Write(dir, tree, prune)
	slices.Sort(removed)
	for _, r := range removed {
		_, _ = fmt.Fprintf(stdout, "removed %s\n", r)
	}
	if err != nil {
		return fmt.Errorf("content pull: %w", err)
	}
	_, err = fmt.Fprintf(stdout, "wrote %d items in %d collections to %s\n", len(tree.Items), len(tree.Collections), strings.TrimSuffix(dir, "/"))
	return err
}
