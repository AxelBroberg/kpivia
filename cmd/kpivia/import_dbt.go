// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/AxelBroberg/kpivia/internal/semantic"
	"github.com/AxelBroberg/kpivia/internal/semantic/dbt"
)

// importDBT converts a dbt project's semantic models and metrics into
// Kpivia model YAML (content as code).
func importDBT(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("import-dbt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), `Usage: kpivia import-dbt -data-source NAME [flags] <dbt project directory | manifest.json>

Converts dbt semantic models and metrics (MetricFlow) into Kpivia models.
Reads a project's YAML (current and legacy spec) or a manifest.json from
"dbt parse". Prints the models as YAML, or writes one file per model with
-out. What could not be converted is reported on stderr; nothing is
approximated.

`)
		fs.PrintDefaults()
	}
	ds := fs.String("data-source", "", "name of the Kpivia data source the models read from (required)")
	schema := fs.String("schema", "", "schema of every table (default: the manifest's, or none)")
	catalog := fs.String("catalog", "", "catalog (database) of every table")
	out := fs.String("out", "", "directory to write <model>.yaml files to (default: print to stdout)")
	strict := fs.Bool("strict", false, "fail if anything was skipped or the result has warnings")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("import-dbt: expected one project directory or manifest file")
	}
	opts := dbt.Options{DataSource: *ds, Schema: *schema, Catalog: *catalog}
	res, err := importSource(fs.Arg(0), opts)
	if err != nil {
		return fmt.Errorf("import-dbt: %w", err)
	}

	for _, n := range res.Notes {
		_, _ = fmt.Fprintln(stderr, "skipped: "+n.String())
	}
	warns := 0
	for _, is := range res.Issues {
		_, _ = fmt.Fprintln(stderr, is.String())
		if is.Severity == semantic.SeverityWarning {
			warns++
		}
	}

	if *out == "" {
		b, err := semantic.MarshalYAML(res.Project)
		if err != nil {
			return err
		}
		if _, err := stdout.Write(b); err != nil {
			return err
		}
	} else if err := writeModels(*out, res.Project); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stderr, "imported %d models; %d items skipped; %d validation issues\n", len(res.Project.Models), len(res.Notes), len(res.Issues))
	switch {
	case res.Issues.HasErrors():
		return fmt.Errorf("%w: the imported models have errors", errInvalid)
	case *strict && (len(res.Notes) > 0 || warns > 0):
		return fmt.Errorf("%w: %d items skipped, %d warnings", errInvalid, len(res.Notes), warns)
	}
	return nil
}

func importSource(path string, opts dbt.Options) (*dbt.Result, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return dbt.ImportProject(os.DirFS(path), opts)
	}
	f, err := os.Open(path) //nolint:gosec // the path is the operator's own argument
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return dbt.ImportManifest(f, opts)
}

// writeModels writes one YAML file per model. Existing files are replaced,
// so that re-running the import updates a checked-out repository.
func writeModels(dir string, p *semantic.Project) error {
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The operator names the output directory on the command line.
		return err
	}
	for _, m := range p.Models {
		b, err := semantic.MarshalYAML(&semantic.Project{Version: p.Version, Models: []*semantic.Model{m}})
		if err != nil {
			return err
		}
		// Model names are validated identifiers, so the file name is safe.
		if err := os.WriteFile(filepath.Join(dir, m.Name+".yaml"), b, 0o600); err != nil { //nolint:gosec // The operator names the output directory on the command line.
			return err
		}
	}
	return nil
}
