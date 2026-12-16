// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// errInvalid makes run exit with status 1 after validate has printed its report.
var errInvalid = errors.New("models are invalid")

// validate checks semantic model files offline (content-as-code CI).
func validate(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stdout)
	fs.Usage = func() {
		_, _ = fmt.Fprint(fs.Output(), "Usage: kpivia validate [-json] [-strict] <file or directory>...\n\nValidates semantic model YAML files. Exits 1 on errors (and on warnings with -strict).\n\n")
		fs.PrintDefaults()
	}
	asJSON := fs.Bool("json", false, "print issues as JSON")
	strict := fs.Bool("strict", false, "treat warnings as errors")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return errors.New("validate: expected at least one file or directory")
	}
	p, issues := semantic.LoadFiles(fs.Args(), semantic.ValidateOptions{})
	if *asJSON {
		if issues == nil {
			issues = semantic.Issues{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(map[string]any{"valid": !issues.HasErrors(), "issues": issues}); err != nil {
			return err
		}
	} else {
		for _, is := range issues {
			if _, err := fmt.Fprintln(stdout, is.String()); err != nil {
				return err
			}
		}
	}
	errs, warns := 0, 0
	for _, is := range issues {
		if is.Severity == semantic.SeverityError {
			errs++
		} else {
			warns++
		}
	}
	if errs > 0 || (*strict && warns > 0) {
		return fmt.Errorf("%w: %d errors, %d warnings", errInvalid, errs, warns)
	}
	if !*asJSON {
		_, err := fmt.Fprintf(stdout, "ok: %d models valid (%d warnings)\n", len(p.Models), warns)
		return err
	}
	return nil
}
