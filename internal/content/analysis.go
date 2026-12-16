// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"regexp"
)

// KindAnalysis is a saved spreadsheet-grid analysis: a base semantic query
// plus ordered steps. Only the recipe is stored, never data or results.
const KindAnalysis = "analysis"

// MaxAnalysisSteps bounds the steps of an analysis.
const MaxAnalysisSteps = 200

var (
	stepIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	// stepOps are the GridStep operations, as in the GridStep schema.
	stepOps = map[string]bool{
		"formula": true, "filter": true, "group": true, "bucket": true,
		"keepGroups": true, "topN": true, "select": true, "pivot": true,
	}
)

type analysisDefinition struct {
	SchemaVersion int `json:"schemaVersion"`
	Query         *struct {
		Base  json.RawMessage `json:"base"`
		Steps []struct {
			ID string `json:"id"`
			Op string `json:"op"`
		} `json:"steps"`
	} `json:"query"`
}

// ValidateAnalysis checks the structure of an analysis definition, as
// documented by the AnalysisDefinition schema in api/openapi.yaml. Only
// structure is checked: the base query and each step are compiled, and the
// viewer's data permissions applied, when the analysis runs (ADR-0007), so a
// stored analysis never shares data.
func ValidateAnalysis(definition json.RawMessage) error {
	if len(definition) > MaxDefinitionSize {
		return fmt.Errorf("%w: analysis definition is larger than %d KiB", ErrInvalid, MaxDefinitionSize>>10)
	}
	var d analysisDefinition
	if err := json.Unmarshal(definition, &d); err != nil {
		return fmt.Errorf("%w: analysis definition: fields have the wrong types", ErrInvalid)
	}
	if d.SchemaVersion != 1 {
		return fmt.Errorf("%w: analysis schemaVersion must be 1", ErrInvalid)
	}
	if d.Query == nil {
		return fmt.Errorf("%w: an analysis needs a query", ErrInvalid)
	}
	var base map[string]json.RawMessage
	if err := json.Unmarshal(d.Query.Base, &base); err != nil || base == nil {
		return fmt.Errorf("%w: an analysis query needs a base object", ErrInvalid)
	}
	if len(d.Query.Steps) > MaxAnalysisSteps {
		return fmt.Errorf("%w: an analysis has at most %d steps", ErrInvalid, MaxAnalysisSteps)
	}
	seen := make(map[string]bool, len(d.Query.Steps))
	for _, s := range d.Query.Steps {
		if !stepIDPattern.MatchString(s.ID) {
			return fmt.Errorf("%w: a step id must match %s", ErrInvalid, stepIDPattern)
		}
		if seen[s.ID] {
			return fmt.Errorf("%w: duplicate step id", ErrInvalid)
		}
		seen[s.ID] = true
		if !stepOps[s.Op] {
			return fmt.Errorf("%w: step op is not supported", ErrInvalid)
		}
	}
	return nil
}
