// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
)

// KindDocument is the single authoring unit for querying and presenting
// (ADR-0029): queries, reports, variables and input controls. Only the
// design is stored, never data or results.
const KindDocument = "document"

// Limits of a document definition.
const (
	MaxDocumentQueries   = 20
	MaxDocumentReports   = 30
	MaxDocumentBlocks    = 300 // per report
	MaxDocumentVariables = 100
	MaxDocumentControls  = 50

	maxDocumentFormula = 2000
	maxDocumentGeom    = 100000
)

var (
	documentIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	tableKinds        = map[string]bool{"vertical": true, "horizontal": true, "cross": true, "form": true}
	chartKinds        = map[string]bool{
		"column": true, "line": true, "bar": true, "area": true, "combined": true,
		"scatter": true, "waterfall": true, "pie": true,
	}
	cellKinds = map[string]bool{"blank": true, "number": true, "formula": true}
)

type documentFieldRef struct {
	QueryID string `json:"queryId"`
	Field   string `json:"field"`
}

type documentDefinition struct {
	SchemaVersion int `json:"schemaVersion"`
	Queries       []struct {
		ID            string          `json:"id"`
		Name          string          `json:"name"`
		Query         json.RawMessage `json:"query"`
		RefreshOnOpen bool            `json:"refreshOnOpen"`
	} `json:"queries"`
	MergeKeys []struct {
		Name   string             `json:"name"`
		Fields []documentFieldRef `json:"fields"`
	} `json:"mergeKeys"`
	Controls []struct {
		ID       string             `json:"id"`
		Label    string             `json:"label"`
		Type     string             `json:"type"`
		Mappings []documentFieldRef `json:"mappings"`
	} `json:"controls"`
	Variables []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Formula string `json:"formula"`
	} `json:"variables"`
	Reports []struct {
		ID       string            `json:"id"`
		Name     string            `json:"name"`
		Layout   string            `json:"layout"`
		Filters  []json.RawMessage `json:"filters"`
		Sections []struct {
			ID        string `json:"id"`
			Dimension string `json:"dimension"`
		} `json:"sections"`
		Blocks []struct {
			ID         string          `json:"id"`
			Type       string          `json:"type"`
			Kind       string          `json:"kind"`
			QueryID    string          `json:"queryId"`
			Formula    string          `json:"formula"`
			Assignment json.RawMessage `json:"assignment"`
			Format     json.RawMessage `json:"format"`
		} `json:"blocks"`
		Print json.RawMessage `json:"print"`
	} `json:"reports"`
}

// blockGeometry is decoded separately so that missing coordinates can be
// told apart from zero.
type blockGeometry struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
	W *float64 `json:"w"`
	H *float64 `json:"h"`
}

// ValidateDocument checks the structure of a document definition, as
// documented by the DocumentDefinition schema in api/openapi.yaml. Only
// structure is checked: queries are compiled, and the viewer's data
// permissions applied, when the document runs (ADR-0007).
func ValidateDocument(definition json.RawMessage) error {
	if len(definition) > MaxDefinitionSize {
		return fmt.Errorf("%w: document definition is larger than %d KiB", ErrInvalid, MaxDefinitionSize>>10)
	}
	var d documentDefinition
	if err := json.Unmarshal(definition, &d); err != nil {
		return fmt.Errorf("%w: document definition: fields have the wrong types", ErrInvalid)
	}
	// Geometry per block, in document order.
	var raw struct {
		Reports []struct {
			Blocks []blockGeometry `json:"blocks"`
		} `json:"reports"`
	}
	if err := json.Unmarshal(definition, &raw); err != nil {
		return fmt.Errorf("%w: document definition: fields have the wrong types", ErrInvalid)
	}
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: document %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	if d.SchemaVersion != 1 {
		return bad("schemaVersion must be 1")
	}
	idErr := bad("ids must be unique and match %s", documentIDPattern)

	if len(d.Queries) > MaxDocumentQueries {
		return bad("has at most %d queries", MaxDocumentQueries)
	}
	queries := map[string]bool{}
	for _, q := range d.Queries {
		var obj map[string]json.RawMessage
		if !documentIDPattern.MatchString(q.ID) || queries[q.ID] {
			return idErr
		}
		if q.Name == "" || len(q.Name) > 200 || json.Unmarshal(q.Query, &obj) != nil || obj == nil {
			return bad("queries need a name and a query object")
		}
		queries[q.ID] = true
	}
	checkRefs := func(refs []documentFieldRef) bool {
		for _, r := range refs {
			if !queries[r.QueryID] || r.Field == "" || len(r.Field) > 200 {
				return false
			}
		}
		return true
	}
	mergeNames := map[string]bool{}
	for _, m := range d.MergeKeys {
		if m.Name == "" || len(m.Name) > 200 || mergeNames[m.Name] || len(m.Fields) == 0 || !checkRefs(m.Fields) {
			return bad("merge keys need a unique name and fields that refer to defined queries")
		}
		mergeNames[m.Name] = true
	}
	if len(d.Controls) > MaxDocumentControls {
		return bad("has at most %d controls", MaxDocumentControls)
	}
	ids := map[string]bool{}
	for _, c := range d.Controls {
		if !documentIDPattern.MatchString(c.ID) || ids[c.ID] {
			return idErr
		}
		ids[c.ID] = true
		if c.Type == "" || len(c.Label) > 200 || len(c.Type) > 50 || !checkRefs(c.Mappings) {
			return bad("controls need a type and mappings that refer to defined queries")
		}
	}
	if len(d.Variables) > MaxDocumentVariables {
		return bad("has at most %d variables", MaxDocumentVariables)
	}
	vars := map[string]bool{}
	for _, v := range d.Variables {
		if !documentIDPattern.MatchString(v.ID) || vars[v.ID] {
			return idErr
		}
		vars[v.ID] = true
		if v.Name == "" || len(v.Name) > 200 || len(v.Formula) > maxDocumentFormula {
			return bad("variables need a name and a formula of at most %d characters", maxDocumentFormula)
		}
	}
	if len(d.Reports) > MaxDocumentReports {
		return bad("has at most %d reports", MaxDocumentReports)
	}
	reports := map[string]bool{}
	for ri, r := range d.Reports {
		if !documentIDPattern.MatchString(r.ID) || reports[r.ID] {
			return idErr
		}
		reports[r.ID] = true
		if r.Name == "" || len(r.Name) > 200 || (r.Layout != "canvas" && r.Layout != "print") {
			return bad("reports need a name and a layout of canvas or print")
		}
		for _, f := range r.Filters {
			var obj map[string]json.RawMessage
			if json.Unmarshal(f, &obj) != nil || obj == nil {
				return bad("report filters must be objects")
			}
		}
		if len(r.Print) > 0 && string(r.Print) != "null" {
			var obj map[string]json.RawMessage
			if json.Unmarshal(r.Print, &obj) != nil || obj == nil {
				return bad("print must be an object")
			}
		}
		secs := map[string]bool{}
		for _, s := range r.Sections {
			if !documentIDPattern.MatchString(s.ID) || secs[s.ID] {
				return idErr
			}
			secs[s.ID] = true
			if s.Dimension == "" || len(s.Dimension) > 200 {
				return bad("sections need a dimension")
			}
		}
		if len(r.Blocks) > MaxDocumentBlocks {
			return bad("a report has at most %d blocks", MaxDocumentBlocks)
		}
		blocks := map[string]bool{}
		for bi, b := range r.Blocks {
			if !documentIDPattern.MatchString(b.ID) || blocks[b.ID] {
				return idErr
			}
			blocks[b.ID] = true
			var kinds map[string]bool
			switch b.Type {
			case "table":
				kinds = tableKinds
			case "chart":
				kinds = chartKinds
			case "cell":
				kinds = cellKinds
			default:
				return bad("block %s has an unsupported type", b.ID)
			}
			if !kinds[b.Kind] {
				return bad("block %s has a kind that does not fit its type", b.ID)
			}
			if b.QueryID != "" && !queries[b.QueryID] {
				return bad("block %s refers to an unknown query", b.ID)
			}
			if len(b.Formula) > maxDocumentFormula {
				return bad("block %s: formulas are limited to %d characters", b.ID, maxDocumentFormula)
			}
			for _, o := range []json.RawMessage{b.Assignment, b.Format} {
				if len(o) == 0 || string(o) == "null" {
					continue
				}
				var obj map[string]json.RawMessage
				if json.Unmarshal(o, &obj) != nil || obj == nil {
					return bad("block %s: assignment and format must be objects", b.ID)
				}
			}
			g := raw.Reports[ri].Blocks[bi]
			for _, v := range []*float64{g.X, g.Y, g.W, g.H} {
				if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 || *v > maxDocumentGeom {
					return bad("block %s needs x, y, w and h between 0 and %d", b.ID, maxDocumentGeom)
				}
			}
		}
	}
	return nil
}
