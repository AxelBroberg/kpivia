// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/content/gitsync"
)

const contentUsage = `Usage:
  kpivia content push [-prune] [-dry-run] <dir>
  kpivia content pull [-prune] <dir>
  kpivia content promote [-prune] [-approve DIGEST -approved-by NAME] <dir>
  kpivia content promotions
  kpivia content rollback [-force] <promotion id>

Keeps collections, questions, dashboards, analyses and documents in sync with a directory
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
nothing. With -prune, questions, dashboards, analyses and documents that are not in the
directory are deleted, and then collections that are not in it and are empty.
Everything is validated first; if anything is wrong nothing is stored. -dry-run
validates and prints what would change.

pull writes the stored content to the directory. With -prune it also removes
files of content that no longer exists.

push -diff also prints what changes in each item. Every push that changes
something is recorded as a promotion with its before and after states.

promote is push for moving content between installations (test to production):
it requires approval. Run it without -approve to see the diff and the plan's
digest; someone reviews it, and then it is applied with -approve DIGEST
-approved-by NAME. It refuses if the plan is not exactly the approved one, for
example because the files or the target changed since. The approver is recorded
with the promotion and in the audit log. promotions lists them, newest first.
rollback undoes one: created items are deleted, changed ones get their earlier
content back as a new version, deleted ones are recreated with their id. It
refuses if the content changed since (use -force to overwrite) and works once.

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
		diff := fs.Bool("diff", false, "also show what changes in each item")
		dir, err := parseDirArg(fs, rest)
		if err != nil {
			return err
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			return contentApply(ctx, pool, dir, contentOpts{prune: *prune, dry: *dry, diff: *diff}, stdout)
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
	case "promote":
		prune := fs.Bool("prune", false, "delete stored content that is not in the directory")
		digest := fs.String("approve", "", "digest of the approved plan; without it the plan is only shown")
		by := fs.String("approved-by", "", "who approved the plan (recorded)")
		dir, err := parseDirArg(fs, rest)
		if err != nil {
			return err
		}
		if *digest != "" && strings.TrimSpace(*by) == "" {
			return errors.New("content promote: -approve needs -approved-by")
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			o := contentOpts{prune: *prune, diff: true, dry: *digest == ""}
			if *digest != "" {
				o.approval = &gitsync.Approval{By: strings.TrimSpace(*by), Digest: *digest}
			}
			return contentApply(ctx, pool, dir, o, stdout)
		})
	case "promotions":
		if err := fs.Parse(rest); err != nil {
			return err
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			ps, err := gitsync.Promotions(ctx, pool, 50)
			for _, p := range ps {
				state := ""
				if p.RolledBack != nil {
					state = " (rolled back)"
				}
				by := ""
				if p.ApprovedBy != "" {
					by = ", approved by " + p.ApprovedBy
				}
				_, _ = fmt.Fprintf(stdout, "%s  %s  %d changes%s%s\n", p.ID, p.CreatedAt.UTC().Format("2006-01-02 15:04"), len(p.Changes), by, state)
			}
			return err
		})
	case "rollback":
		force := fs.Bool("force", false, "overwrite changes made after the promotion")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			fs.Usage()
			return errors.New("content rollback: expected one promotion id")
		}
		id, err := uuid.Parse(fs.Arg(0))
		if err != nil {
			return fmt.Errorf("content rollback: %w", err)
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			done, err := gitsync.Rollback(ctx, pool, audit.NewStore(pool), id, *force)
			for _, d := range done {
				_, _ = fmt.Fprintln(stdout, d)
			}
			if err != nil {
				return fmt.Errorf("content rollback: %w", err)
			}
			_, err = fmt.Fprintf(stdout, "rolled back promotion %s\n", id)
			return err
		})
	default:
		fs.Usage()
		return errNoContentSubcommand
	}
}

type contentOpts struct {
	prune, dry, diff bool
	approval         *gitsync.Approval
}

func contentApply(ctx context.Context, pool *pgxpool.Pool, dir string, o contentOpts, stdout io.Writer) error {
	prune, dry := o.prune, o.dry
	tree, err := gitsync.Read(dir)
	if err != nil {
		return fmt.Errorf("content push: %w", err)
	}
	names, err := gitsync.LoadNames(ctx, pool)
	if err != nil {
		return err
	}
	plan, err := gitsync.Apply(ctx, pool, audit.NewStore(pool), tree, names, gitsync.Options{Prune: prune, DryRun: dry, Approval: o.approval})
	var verr *gitsync.ValidationError
	if errors.As(err, &verr) {
		for _, is := range verr.Issues {
			_, _ = fmt.Fprintln(stdout, is)
		}
		return fmt.Errorf("%w: nothing was stored", errInvalid)
	}
	if errors.Is(err, gitsync.ErrNotApproved) {
		return fmt.Errorf("%w: %w; nothing was stored (run promote without -approve for the current digest)", errInvalid, err)
	}
	if err != nil {
		return fmt.Errorf("content push: %w", err)
	}
	if o.diff {
		_, _ = fmt.Fprint(stdout, plan.Diff())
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
	if err != nil {
		return err
	}
	if dry && !plan.Empty() && (o.diff || o.approval == nil) {
		_, err = fmt.Fprintf(stdout, "plan digest: %s\n", plan.Digest())
	}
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
