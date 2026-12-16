// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/store"
)

const modelsUsage = `Usage:
  kpivia models push [-prune] [-dry-run] <dir>
  kpivia models pull [-prune] <dir>

Keeps the semantic models and data policies of an installation in sync with a
directory in git (content as code):

  <dir>/models/*.yaml   one file per model (any *.yaml or *.yml below models/)
  <dir>/policies.yaml   row and column policies (optional)

push applies the directory to the database in one transaction: models are
created, updated (as a new version) or, with -prune, deleted so that they match
the files. Everything is validated together first, with the data policies, and
nothing is stored if anything is invalid. Models that are already equal are not
touched, so pushing twice changes nothing. Without -prune, stored models that
are not in the directory are kept. If policies.yaml exists it replaces the
stored policies. -dry-run validates and prints what would change.

pull writes the stored models and policies to the directory, as push reads
them. With -prune it also removes model files of models that no longer exist.

Run push from CI after a merge to deploy reviewed changes, and pull to bring
changes made in the editor back into git. Both connect with KPIVIA_DATABASE_URL
and are recorded in the audit log as the system. They bypass the raw SQL
permission: whoever can run them holds the database credentials anyway.
`

var errNoModelsSubcommand = errors.New("models: expected subcommand push or pull")

const policiesFile = "policies.yaml"

func modelsCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("models", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, modelsUsage) }
	if len(args) == 0 {
		fs.Usage()
		return errNoModelsSubcommand
	}
	sub, rest := args[0], args[1:] // #nosec G602 -- len(args) > 0 checked above
	switch sub {
	case "push":
		prune := fs.Bool("prune", false, "delete stored models that are not in the directory")
		dry := fs.Bool("dry-run", false, "validate and show what would change, store nothing")
		dir, err := parseDirArg(fs, rest)
		if err != nil {
			return err
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			return modelsPush(ctx, newCLIStore(pool), dir, *prune, *dry, stdout)
		})
	case "pull":
		prune := fs.Bool("prune", false, "remove model files of models that no longer exist")
		dir, err := parseDirArg(fs, rest)
		if err != nil {
			return err
		}
		return withAuditDB(stderr, func(ctx context.Context, pool *pgxpool.Pool) error {
			return modelsPull(ctx, newCLIStore(pool), dir, *prune, stdout)
		})
	default:
		fs.Usage()
		return errNoModelsSubcommand
	}
}

func parseDirArg(fs *flag.FlagSet, args []string) (string, error) {
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return "", errors.New("models: expected one directory")
	}
	return fs.Arg(0), nil
}

func newCLIStore(pool *pgxpool.Pool) *store.Store {
	rec := audit.NewStore(pool)
	return store.New(pool, semantic.ValidateOptions{}, store.WithAudit(rec, func(context.Context) audit.Actor {
		return audit.Actor{Type: audit.ActorSystem}
	}))
}

// readModelDir parses every model file below dir/models. Files are parsed
// but not validated here: the store validates them together with the
// models that stay.
func readModelDir(dir string) ([]*semantic.Model, error) {
	root := filepath.Join(dir, "models")
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error { //nolint:gosec // The operator names the directory on the command line.
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); ext == ".yaml" || ext == ".yml" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	var out []*semantic.Model
	seen := map[string]string{}
	for _, f := range files {
		data, err := readSmallFile(f, semantic.MaxFileSize)
		if err != nil {
			return nil, err
		}
		p, err := semantic.ParseYAML(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if p.Version != semantic.CurrentVersion {
			return nil, fmt.Errorf("%s: unsupported version %d (expected %d)", f, p.Version, semantic.CurrentVersion)
		}
		for _, m := range p.Models {
			if m == nil {
				return nil, fmt.Errorf("%s: empty model", f)
			}
			if prev, dup := seen[m.Name]; dup {
				return nil, fmt.Errorf("%s: model %q is also defined in %s", f, m.Name, prev)
			}
			seen[m.Name] = f
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no model files (*.yaml, *.yml) in %s", root)
	}
	return out, nil
}

func readSmallFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // The operator names the directory.
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, limit)
	}
	return b, nil
}

func modelsPush(ctx context.Context, st *store.Store, dir string, prune, dry bool, stdout io.Writer) error {
	models, err := readModelDir(dir)
	if err != nil {
		return err
	}
	opts := store.SyncOptions{Prune: prune, DryRun: dry}
	if data, err := readSmallFile(filepath.Join(dir, policiesFile), semantic.MaxFileSize); err == nil {
		if opts.Policies, err = semantic.ParsePolicies(data); err != nil {
			return fmt.Errorf("%s: %w", filepath.Join(dir, policiesFile), err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	plan, issues, err := st.Sync(ctx, models, opts, nil)
	for _, is := range issues {
		_, _ = fmt.Fprintln(stdout, is.String())
	}
	var verr *semantic.ValidationError
	if errors.As(err, &verr) {
		return fmt.Errorf("%w: nothing was stored", errInvalid)
	}
	if err != nil {
		return fmt.Errorf("models push: %w", err)
	}
	verb := ""
	if dry {
		verb = "would be "
	}
	for _, g := range []struct {
		what  string
		names []string
	}{{"created", plan.Created}, {"updated", plan.Updated}, {"deleted", plan.Deleted}} {
		for _, n := range g.names {
			_, _ = fmt.Fprintf(stdout, "%s%s: %s\n", verb, g.what, n)
		}
	}
	if plan.PoliciesChanged {
		_, _ = fmt.Fprintf(stdout, "policies %sreplaced\n", verb)
	}
	_, err = fmt.Fprintf(stdout, "%d created, %d updated, %d unchanged, %d deleted%s\n",
		len(plan.Created), len(plan.Updated), len(plan.Unchanged), len(plan.Deleted), map[bool]string{true: " (dry run)"}[dry])
	return err
}

func modelsPull(ctx context.Context, st *store.Store, dir string, prune bool, stdout io.Writer) error {
	stored, err := st.List(ctx)
	if err != nil {
		return err
	}
	pol, err := st.Policies(ctx)
	if err != nil {
		return err
	}
	p := &semantic.Project{Version: semantic.CurrentVersion}
	for _, m := range stored {
		p.Models = append(p.Models, m.Model)
	}
	root := filepath.Join(dir, "models")
	if err := writeModels(root, p); err != nil {
		return err
	}
	if prune {
		keep := map[string]bool{}
		for _, m := range p.Models {
			keep[m.Name+".yaml"] = true
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Type().IsRegular() && filepath.Ext(e.Name()) == ".yaml" && !keep[e.Name()] {
				if err := os.Remove(filepath.Join(root, e.Name())); err != nil { //nolint:gosec // The operator names the directory on the command line.
					return err
				}
				_, _ = fmt.Fprintf(stdout, "removed %s\n", filepath.Join("models", e.Name()))
			}
		}
	}
	if pol.Version > 0 {
		b, err := semantic.MarshalPolicies(pol.Set)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, policiesFile), b, 0o600); err != nil { //nolint:gosec // The operator names the directory on the command line.
			return err
		}
	}
	_, err = fmt.Fprintf(stdout, "wrote %d models%s to %s\n", len(p.Models), map[bool]string{true: " and the policies"}[pol.Version > 0], dir)
	return err
}
