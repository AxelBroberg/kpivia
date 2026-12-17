// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/report/expr"
)

// KindReport is a paginated, print-ready report design (ADR-0028). Only the
// design is stored, never data or results.
const KindReport = "report"

// Limits of a report definition.
const (
	MaxReportDatasets   = 20
	MaxReportGroups     = 10
	MaxReportBands      = 50
	MaxReportElements   = 200
	MaxReportParameters = 50
)

var (
	reportNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	pageSizes         = map[string]bool{"A3": true, "A4": true, "A5": true, "Letter": true, "Legal": true}
	paramTypes        = map[string]bool{"string": true, "number": true, "date": true, "boolean": true}
	bandTypes         = map[string]bool{
		"reportHeader": true, "pageHeader": true, "groupHeader": true, "detail": true,
		"groupFooter": true, "pageFooter": true, "reportFooter": true,
	}
	elementTypes = map[string]bool{"text": true, "field": true, "summary": true, "expression": true, "line": true, "box": true, "wedge": true, "subreport": true}
	// singleBands may appear at most once.
	singleBands = map[string]bool{"reportHeader": true, "pageHeader": true, "detail": true, "pageFooter": true, "reportFooter": true}
)

type reportDefinition struct {
	SchemaVersion int `json:"schemaVersion"`
	Page          *struct {
		Size        string `json:"size"`
		Orientation string `json:"orientation"`
		Margins     *struct {
			Top, Right, Bottom, Left *float64
		} `json:"margins"`
	} `json:"page"`
	Parameters []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"parameters"`
	Datasets []struct {
		Name  string          `json:"name"`
		Query json.RawMessage `json:"query"`
	} `json:"datasets"`
	Groups []struct {
		Name  string `json:"name"`
		Field string `json:"field"`
		Sort  string `json:"sort"`
	} `json:"groups"`
	Bands []struct {
		ID        string            `json:"id"`
		Type      string            `json:"type"`
		Group     string            `json:"group"`
		Height    float64           `json:"height"`
		VisibleIf string            `json:"visibleIf"`
		Elements  []json.RawMessage `json:"elements"`
	} `json:"bands"`
}

// ValidateReport checks the structure of a report definition, as documented
// by the ReportDefinition schema in api/openapi.yaml. Only structure is
// checked: dataset queries are compiled, and the viewer's data permissions
// applied, when the report runs (ADR-0007), so a stored report never shares
// data.
func ValidateReport(definition json.RawMessage) error {
	if len(definition) > MaxDefinitionSize {
		return fmt.Errorf("%w: report definition is larger than %d KiB", ErrInvalid, MaxDefinitionSize>>10)
	}
	var d reportDefinition
	if err := json.Unmarshal(definition, &d); err != nil {
		return fmt.Errorf("%w: report definition: fields have the wrong types", ErrInvalid)
	}
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: report %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	if d.SchemaVersion != 1 {
		return bad("schemaVersion must be 1")
	}
	if d.Page == nil || !pageSizes[d.Page.Size] || (d.Page.Orientation != "portrait" && d.Page.Orientation != "landscape") {
		return bad("page needs a supported size and an orientation")
	}
	if m := d.Page.Margins; m != nil {
		for _, v := range []*float64{m.Top, m.Right, m.Bottom, m.Left} {
			if v != nil && (*v < 0 || *v > 100) {
				return bad("margins must be between 0 and 100 mm")
			}
		}
	}
	if len(d.Parameters) > MaxReportParameters {
		return bad("has at most %d parameters", MaxReportParameters)
	}
	params := map[string]bool{}
	for _, p := range d.Parameters {
		if !reportNamePattern.MatchString(p.Name) || params[p.Name] || !paramTypes[p.Type] {
			return bad("parameter names must be unique and match %s, with a supported type", reportNamePattern)
		}
		params[p.Name] = true
	}
	if len(d.Datasets) < 1 || len(d.Datasets) > MaxReportDatasets {
		return bad("needs between 1 and %d datasets", MaxReportDatasets)
	}
	sets := map[string]bool{}
	for _, ds := range d.Datasets {
		var q map[string]json.RawMessage
		if !reportNamePattern.MatchString(ds.Name) || sets[ds.Name] || json.Unmarshal(ds.Query, &q) != nil || q == nil {
			return bad("datasets need a unique name matching %s and a query object", reportNamePattern)
		}
		sets[ds.Name] = true
	}
	if len(d.Groups) > MaxReportGroups {
		return bad("has at most %d groups", MaxReportGroups)
	}
	groups := map[string]bool{}
	for _, g := range d.Groups {
		if !reportNamePattern.MatchString(g.Name) || groups[g.Name] || g.Field == "" || len(g.Field) > 200 ||
			(g.Sort != "" && g.Sort != "asc" && g.Sort != "desc") {
			return bad("groups need a unique name matching %s, a field and a sort of asc or desc", reportNamePattern)
		}
		groups[g.Name] = true
	}
	if len(d.Bands) > MaxReportBands {
		return bad("has at most %d bands", MaxReportBands)
	}
	ids := map[string]bool{}
	seen := map[string]bool{}
	for _, b := range d.Bands {
		if !reportNamePattern.MatchString(b.ID) || ids[b.ID] {
			return bad("band ids must be unique and match %s", reportNamePattern)
		}
		ids[b.ID] = true
		if !bandTypes[b.Type] {
			return bad("band type is not supported")
		}
		if singleBands[b.Type] {
			if seen[b.Type] {
				return bad("has more than one %s band", b.Type)
			}
			seen[b.Type] = true
		}
		isGroup := b.Type == "groupHeader" || b.Type == "groupFooter"
		if isGroup != (b.Group != "") || (isGroup && !groups[b.Group]) {
			return bad("group bands must name a defined group, other bands must not")
		}
		if b.Height < 0 || b.Height > 1000 {
			return bad("band height must be between 0 and 1000 mm")
		}
		if len(b.Elements) > MaxReportElements {
			return bad("a band has at most %d elements", MaxReportElements)
		}
		if err := checkExpr(b.VisibleIf, false); err != nil {
			return bad("band %s: %v", b.ID, err)
		}
		for _, raw := range b.Elements {
			var el struct {
				Type      string `json:"type"`
				Expr      string `json:"expr"`
				VisibleIf string `json:"visibleIf"`
				ReportID  string `json:"reportId"`
				LinkField string `json:"linkField"`
				LinkParam string `json:"linkParam"`
			}
			if err := json.Unmarshal(raw, &el); err != nil || !elementTypes[el.Type] {
				return bad("band %s has an element with an unsupported type", b.ID)
			}
			if el.Type == "subreport" {
				if _, err := uuid.Parse(el.ReportID); err != nil {
					return bad("band %s: a subreport needs the id of a report", b.ID)
				}
				if (el.LinkField == "") != (el.LinkParam == "") || len(el.LinkField) > 200 || (el.LinkParam != "" && !reportNamePattern.MatchString(el.LinkParam)) {
					return bad("band %s: a subreport links a field to a parameter name, or neither", b.ID)
				}
			}
			if err := checkExpr(el.Expr, el.Type == "expression"); err != nil {
				return bad("band %s: %v", b.ID, err)
			}
			if err := checkExpr(el.VisibleIf, false); err != nil {
				return bad("band %s: %v", b.ID, err)
			}
		}
	}
	return nil
}

// checkExpr parses an expression; an empty one is allowed unless required.
func checkExpr(src string, required bool) error {
	if src == "" {
		if required {
			return fmt.Errorf("an expression element needs an expr")
		}
		return nil
	}
	if _, err := expr.Parse(src); err != nil {
		return err
	}
	return nil
}
