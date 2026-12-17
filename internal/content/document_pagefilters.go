// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// MaxReportPageFilters is the most page filters one report tab holds.
const MaxReportPageFilters = 20

// DocumentPageFilter is a page filter of a report tab (ADR-0029): a
// condition on one semantic field that is added, as AND, to every stored
// semantic query of the document that uses the same model, whenever a block
// of the tab runs. The definition fixes the field, operator and type; only
// the values can come from a viewer, and only for a filter with a control.
type DocumentPageFilter struct {
	ID    string            `json:"id"`
	Field string            `json:"field"` // model.field
	Op    string            `json:"op"`
	Type  string            `json:"type"` // text, number, date or boolean
	Value []json.RawMessage `json:"value"`
	Label string            `json:"label"`
	// Control is how a viewer answers the filter: dropdown, multiselect,
	// daterange or text. Empty means the filter is fixed.
	Control string `json:"control"`
	// ValuesQueryID names a stored query of the same document whose first
	// column (and optional second column, the display label) lists the values
	// a viewer may pick, for a dropdown or multiselect control. Empty means
	// the distinct values of the field.
	ValuesQueryID string `json:"valuesQueryId"`
	// Scope is absent or "report" (every block of the tab) or an object
	// {"sectionId": ...} (only the blocks inside that section of the report).
	// It stays raw so that an unknown shape is refused by the validator.
	Scope json.RawMessage `json:"scope"`
}

// PageFilterScope reads the scope of a page filter: the section it is limited
// to, or "" for the whole tab. ok is false for a shape that is neither absent,
// "report" nor an object with only a sectionId that matches the id pattern.
func (f DocumentPageFilter) PageFilterScope() (sectionID string, ok bool) {
	raw := strings.TrimSpace(string(f.Scope))
	if raw == "" || raw == "null" || raw == `"report"` {
		return "", true
	}
	var s struct {
		SectionID string `json:"sectionId"`
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&s) != nil || dec.More() || !documentIDPattern.MatchString(s.SectionID) {
		return "", false
	}
	return s.SectionID, true
}

// PageFilterModel is the model of a `model.field` reference; empty when the
// reference has no model part.
func PageFilterModel(field string) string {
	model, name, ok := strings.Cut(field, ".")
	if !ok || model == "" || name == "" {
		return ""
	}
	return model
}

// pageFilterOpTypes lists the value types each operator may be used on; an
// operator that is missing here is not allowed for page filters.
var pageFilterOpTypes = map[string][]string{
	"eq": {"text", "number", "date", "boolean"}, "neq": {"text", "number", "date", "boolean"},
	"in": {"text", "number", "date"}, "not_in": {"text", "number", "date"},
	"gt": {"number", "date"}, "gte": {"number", "date"}, "lt": {"number", "date"}, "lte": {"number", "date"},
	"between":  {"number", "date"},
	"contains": {"text"}, "not_contains": {"text"}, "starts_with": {"text"},
}

func pageFilterOpFits(op, typ string) bool {
	for _, t := range pageFilterOpTypes[op] {
		if t == typ {
			return true
		}
	}
	return false
}

// CheckPageFilterValues checks values for a page filter against its type and
// operator: exactly one value for an operator that takes one, exactly two for
// between and 1 to MaxPromptValues for the other list operators. It returns
// the typed values; no values at all is not an error and returns none.
func CheckPageFilterValues(f DocumentPageFilter, in []json.RawMessage) ([]any, error) {
	list := PromptOpTakesList(f.Op)
	vals, err := CheckPromptValues(DocumentPrompt{Type: f.Type, Multi: list}, in)
	if err != nil || len(vals) == 0 {
		return nil, err
	}
	if f.Op == "between" && len(vals) != 2 {
		return nil, errors.New("takes exactly two values")
	}
	return vals, nil
}

// pageFilterControlFits reports whether an input control fits the filter's
// operator and type.
func pageFilterControlFits(f DocumentPageFilter) bool {
	switch f.Control {
	case "":
		return true
	case "dropdown":
		return !PromptOpTakesList(f.Op)
	case "multiselect":
		return f.Op == "in" || f.Op == "not_in"
	case "daterange":
		return f.Op == "between" && f.Type == "date"
	case "text":
		return f.Type == "text" && !PromptOpTakesList(f.Op)
	}
	return false
}

// MaxPageFilterChoices is the most values a values query supplies to a
// page filter control.
const MaxPageFilterChoices = 1000

// FindDocumentPageFilter finds a page filter of one report of a stored document
// definition; ok is false when the report or the filter does not exist.
func FindDocumentPageFilter(definition json.RawMessage, reportID, filterID string) (DocumentPageFilter, bool) {
	filters, ok := DocumentPageFilters(definition, reportID)
	if !ok {
		return DocumentPageFilter{}, false
	}
	for _, f := range filters {
		if f.ID == filterID {
			return f, true
		}
	}
	return DocumentPageFilter{}, false
}

// DocumentPageFilters reads the page filters of one report of a stored
// document definition; ok is false when the report does not exist.
func DocumentPageFilters(definition json.RawMessage, reportID string) (filters []DocumentPageFilter, ok bool) {
	var d struct {
		Reports []struct {
			ID          string               `json:"id"`
			PageFilters []DocumentPageFilter `json:"pageFilters"`
		} `json:"reports"`
	}
	if json.Unmarshal(definition, &d) != nil {
		return nil, false
	}
	for _, r := range d.Reports {
		if r.ID == reportID {
			return r.PageFilters, true
		}
	}
	return nil, false
}

// DocumentReportHasSection reports whether a report of a stored document
// definition has the section.
func DocumentReportHasSection(definition json.RawMessage, reportID, sectionID string) bool {
	var d struct {
		Reports []struct {
			ID       string `json:"id"`
			Sections []struct {
				ID string `json:"id"`
			} `json:"sections"`
		} `json:"reports"`
	}
	if json.Unmarshal(definition, &d) != nil {
		return false
	}
	for _, r := range d.Reports {
		if r.ID != reportID {
			continue
		}
		for _, s := range r.Sections {
			if s.ID == sectionID {
				return true
			}
		}
	}
	return false
}

// validatePageFilters checks the page filters of every report; ids are unique
// across the whole document.
func validatePageFilters(d *documentDefinition) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: document %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	seen := map[string]bool{}
	queries := map[string]bool{}
	for _, q := range d.Queries {
		queries[q.ID] = true
	}
	for _, r := range d.Reports {
		sections := map[string]bool{}
		for _, s := range r.Sections {
			sections[s.ID] = true
		}
		if len(r.PageFilters) > MaxReportPageFilters {
			return bad("a report has at most %d page filters", MaxReportPageFilters)
		}
		for _, f := range r.PageFilters {
			if !documentIDPattern.MatchString(f.ID) || seen[f.ID] {
				return bad("ids must be unique and match %s", documentIDPattern)
			}
			seen[f.ID] = true
			if len(f.Label) > 200 {
				return bad("page filter %s: labels are limited to 200 characters", f.ID)
			}
			if len(f.Field) > 200 || PageFilterModel(f.Field) == "" {
				return bad("page filter %s: field must be model.field of at most 200 characters", f.ID)
			}
			if sec, ok := f.PageFilterScope(); !ok {
				return bad("page filter %s: scope must be \"report\" or an object with only a sectionId", f.ID)
			} else if sec != "" && !sections[sec] {
				return bad("page filter %s: scope names a section that the report does not have", f.ID)
			}
			if !promptTypes[f.Type] {
				return bad("page filter %s: type must be text, number, date or boolean", f.ID)
			}
			if !pageFilterOpFits(f.Op, f.Type) {
				return bad("page filter %s: operator %q does not fit type %s", f.ID, f.Op, f.Type)
			}
			if !pageFilterControlFits(f) {
				return bad("page filter %s: control %q does not fit the operator and type", f.ID, f.Control)
			}
			if f.ValuesQueryID != "" {
				if f.Control != "dropdown" && f.Control != "multiselect" {
					return bad("page filter %s: a values query needs a dropdown or multiselect control", f.ID)
				}
				if !documentIDPattern.MatchString(f.ValuesQueryID) || !queries[f.ValuesQueryID] {
					return bad("page filter %s: valuesQueryId names a query that the document does not have", f.ID)
				}
			}
			if len(f.Value) > 0 {
				if vals, err := CheckPageFilterValues(f, f.Value); err != nil || len(vals) == 0 {
					if err == nil {
						err = errors.New("has no values")
					}
					return bad("page filter %s: value %v", f.ID, err)
				}
			}
		}
	}
	return nil
}

// DocumentFilterFields lists the semantic fields (`model.field`) whose
// distinct values a viewer of the document may be offered: the fields of its
// list-of-values prompts and of the page filters that have an input control.
// Any other field is not the document's to reveal.
func DocumentFilterFields(definition json.RawMessage) []string {
	var d struct {
		Prompts []DocumentPrompt `json:"prompts"`
		Reports []struct {
			PageFilters []DocumentPageFilter `json:"pageFilters"`
		} `json:"reports"`
	}
	if json.Unmarshal(definition, &d) != nil {
		return nil
	}
	var out []string
	for _, p := range d.Prompts {
		if p.Values != nil && p.Values.Kind == "field" && p.Values.Model != "" && p.Values.Field != "" {
			out = append(out, p.Values.Model+"."+p.Values.Field)
		}
	}
	for _, r := range d.Reports {
		for _, f := range r.PageFilters {
			if f.Control == "dropdown" || f.Control == "multiselect" {
				out = append(out, f.Field)
			}
		}
	}
	return out
}
