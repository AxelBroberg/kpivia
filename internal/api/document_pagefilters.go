// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/content"
)

// pageFilterAnswer is what the viewer answered to one page filter.
type pageFilterAnswer struct {
	ID     string
	Values []json.RawMessage
}

// pageCondition is a page filter ready to be added to a stored query: the
// field and operator come from the stored definition, the values are the
// checked answer or the author's own value.
type pageCondition struct {
	Field  string
	Op     string
	Values []any
}

// resolvePageFilters turns the page filters of a report of the stored
// document, and the viewer's answers to them, into conditions. The answers
// name filters the stored report declares with a control (a fixed filter
// cannot be answered), each once, with values that fit the filter's type and
// operator. The client never names a field or an operator. A filter without
// an answer uses the author's value, and one that has neither is left out.
//
// sectionID is the section of the block that runs ("" outside any section): a
// filter scoped to a section is applied only when it names that section, and
// the section must exist in the stored report (400 otherwise).
func resolvePageFilters(definition json.RawMessage, reportID, sectionID string, given []pageFilterAnswer) ([]pageCondition, error) {
	if reportID == "" {
		if len(given) > 0 || sectionID != "" {
			return nil, clientError(http.StatusBadRequest, "Page filters need a reportId.")
		}
		return nil, nil
	}
	filters, ok := content.DocumentPageFilters(definition, reportID)
	if !ok {
		return nil, clientError(http.StatusNotFound, "The document has no such report.")
	}
	if sectionID != "" && !content.DocumentReportHasSection(definition, reportID, sectionID) {
		return nil, clientError(http.StatusBadRequest, "The report has no such section.")
	}
	if len(given) > content.MaxReportPageFilters {
		return nil, clientError(http.StatusBadRequest, "Too many page filter answers.")
	}
	byID := map[string]content.DocumentPageFilter{}
	for _, f := range filters {
		byID[f.ID] = f
	}
	answers := map[string][]any{}
	for _, a := range given {
		if _, dup := answers[a.ID]; dup {
			return nil, clientError(http.StatusBadRequest, "A page filter is answered twice.")
		}
		f, ok := byID[a.ID]
		if !ok {
			return nil, clientError(http.StatusBadRequest, "The report has no such page filter.")
		}
		if f.Control == "" {
			return nil, clientError(http.StatusBadRequest, fmt.Sprintf("The page filter %q is fixed and cannot be answered.", pageFilterName(f)))
		}
		vals, err := content.CheckPageFilterValues(f, a.Values)
		if err != nil {
			return nil, clientError(http.StatusBadRequest, fmt.Sprintf("The answer to the page filter %q %s.", pageFilterName(f), err))
		}
		// An empty answer is recorded so that a repeat is still refused, and means the author's value.
		answers[a.ID] = vals
	}
	var out []pageCondition
	for _, f := range filters {
		// A filter of another section, or an unreadable scope, is not applied here.
		if sec, ok := f.PageFilterScope(); !ok || (sec != "" && sec != sectionID) {
			continue
		}
		vals := answers[f.ID]
		if len(vals) == 0 {
			var err error
			if vals, err = content.CheckPageFilterValues(f, f.Value); err != nil {
				return nil, clientError(http.StatusUnprocessableEntity, fmt.Sprintf("The page filter %q is not valid.", pageFilterName(f)))
			}
		}
		if len(vals) > 0 {
			out = append(out, pageCondition{Field: f.Field, Op: f.Op, Values: vals})
		}
	}
	return out, nil
}

func pageFilterName(f content.DocumentPageFilter) string {
	if f.Label != "" {
		return f.Label
	}
	return f.Field
}

// storedQueryModels is the set of models a stored semantic query refers to, from its
// measures, dimensions, filters and sorts.
func storedQueryModels(q map[string]json.RawMessage) map[string]bool {
	models := map[string]bool{}
	add := func(field string) {
		if m := content.PageFilterModel(field); m != "" {
			models[m] = true
		}
	}
	var measures []string
	if json.Unmarshal(q["measures"], &measures) == nil {
		for _, m := range measures {
			add(m)
		}
	}
	for _, key := range []string{"dimensions", "filters", "sort"} {
		var items []struct {
			Field string `json:"field"`
		}
		if json.Unmarshal(q[key], &items) == nil {
			for _, it := range items {
				add(it.Field)
			}
		}
	}
	return models
}

// applyPageFilters returns the stored semantic query with the page
// conditions of its models added to its filters (AND with what it has). A
// query of no condition's model, and a SQL query, is returned as it is: a
// statement has no semantic field to filter.
func applyPageFilters(stored json.RawMessage, conds []pageCondition) (json.RawMessage, error) {
	if len(conds) == 0 {
		return stored, nil
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(stored, &q) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	var kind string
	_ = json.Unmarshal(q["kind"], &kind)
	if kind == "sql" {
		return stored, nil
	}
	models := storedQueryModels(q)
	var filters []json.RawMessage
	if raw, ok := q["filters"]; ok && json.Unmarshal(raw, &filters) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	added := false
	for _, c := range conds {
		if !models[content.PageFilterModel(c.Field)] {
			continue
		}
		raw, err := json.Marshal(struct {
			Field  string `json:"field"`
			Op     string `json:"op"`
			Values []any  `json:"values"`
		}{c.Field, c.Op, c.Values})
		if err != nil {
			return nil, err
		}
		filters = append(filters, raw)
		added = true
	}
	if !added {
		return stored, nil
	}
	var err error
	if q["filters"], err = json.Marshal(filters); err != nil {
		return nil, err
	}
	return json.Marshal(q)
}
