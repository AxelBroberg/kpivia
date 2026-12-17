// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"time"
)

// Limits of document prompts (ADR-0029): questions asked of the viewer when
// a document opens or is refreshed, used as the value of a query filter.
const (
	MaxDocumentPrompts  = 20
	MaxPromptValues     = 1000 // values of a multi prompt, items of a static list
	MaxPromptValueChars = 1000
)

// DocumentPrompt is a prompt of a document definition.
type DocumentPrompt struct {
	ID       string          `json:"id"`
	Label    string          `json:"label"`
	Type     string          `json:"type"` // text, number, date or boolean
	Multi    bool            `json:"multi"`
	Optional bool            `json:"optional"`
	Default  json.RawMessage `json:"default"`
	Values   *PromptValues   `json:"values"`
	// DependsOn names the one prompt whose answer narrows this prompt's list
	// of values (cascading). Both lists are fields of the same model.
	DependsOn string `json:"dependsOn"`
}

// PromptValues is where the choices of a list-of-values prompt come from.
type PromptValues struct {
	Kind string `json:"kind"` // static, query or field
	// Items of a static list.
	Items []struct {
		Value json.RawMessage `json:"value"`
		Label string          `json:"label"`
	} `json:"items"`
	// QueryID and Column name a stored query of the document and one of its
	// result columns (kind query).
	QueryID string `json:"queryId"`
	Column  string `json:"column"`
	// Model and Field name a semantic field whose distinct values are listed
	// (kind field).
	Model string `json:"model"`
	Field string `json:"field"`
}

// DocumentPrompts reads the prompts of a stored document definition; a
// definition that cannot be read has none.
func DocumentPrompts(definition json.RawMessage) []DocumentPrompt {
	var d struct {
		Prompts []DocumentPrompt `json:"prompts"`
	}
	if json.Unmarshal(definition, &d) != nil {
		return nil
	}
	return d.Prompts
}

var promptTypes = map[string]bool{"text": true, "number": true, "date": true, "boolean": true}

// promptFilterOps are the operators a query filter that takes a prompt may
// use; the "is empty" operators take no value.
var promptFilterOps = map[string]bool{
	"eq": true, "neq": true, "in": true, "not_in": true, "gt": true, "gte": true, "lt": true, "lte": true,
	"between": true, "not_between": true, "contains": true, "not_contains": true, "starts_with": true, "ends_with": true,
}

// PromptOpTakesList reports whether a filter operator takes a list of values
// (and so needs a multi prompt) rather than exactly one.
func PromptOpTakesList(op string) bool {
	return op == "in" || op == "not_in" || op == "between" || op == "not_between"
}

// CheckPromptValue checks one value against a prompt type and returns it in
// the form the semantic query takes: a string, json.Number or bool.
func CheckPromptValue(typ string, raw json.RawMessage) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, errors.New("is not a valid value")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("is not a valid value")
	}
	switch typ {
	case "number":
		n, ok := v.(json.Number)
		if !ok {
			return nil, errors.New("takes numbers")
		}
		if f, err := strconv.ParseFloat(n.String(), 64); err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("takes finite numbers")
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return nil, errors.New("takes true or false")
		}
	case "date":
		s, ok := v.(string)
		if !ok || !validPromptDate(s) {
			return nil, errors.New("takes dates as YYYY-MM-DD or RFC 3339")
		}
	default:
		s, ok := v.(string)
		if !ok || len(s) > MaxPromptValueChars {
			return nil, fmt.Errorf("takes text of at most %d characters", MaxPromptValueChars)
		}
	}
	return v, nil
}

func validPromptDate(s string) bool {
	for _, layout := range []string{"2006-01-02", time.RFC3339, time.RFC3339Nano} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// CheckPromptValues checks the values given for a prompt: one for a single
// prompt, 1 to MaxPromptValues for a multi prompt. An empty list is not an
// answer and is reported as none, no error.
func CheckPromptValues(p DocumentPrompt, in []json.RawMessage) ([]any, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if !p.Multi && len(in) != 1 {
		return nil, errors.New("takes exactly one value")
	}
	if len(in) > MaxPromptValues {
		return nil, fmt.Errorf("takes at most %d values", MaxPromptValues)
	}
	out := make([]any, 0, len(in))
	for _, raw := range in {
		v, err := CheckPromptValue(p.Type, raw)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// queryFilter is a filter of a stored semantic query; one that takes its
// value from a prompt names it instead of holding values.
type queryFilter struct {
	Field  string `json:"field"`
	Op     string `json:"op"`
	Prompt string `json:"prompt"`
	// Filters are the members of a group (op "and" or "or").
	Filters []queryFilter `json:"filters"`
}

// maxPromptTreeDepth bounds the walk over a stored filter tree; the compiler
// enforces the real limit when the query runs.
const maxPromptTreeDepth = 8

// validatePrompts checks the prompts of a definition and returns them by id.
func validatePrompts(d *documentDefinition, queries map[string]bool) (map[string]DocumentPrompt, error) {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: document %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	if len(d.Prompts) > MaxDocumentPrompts {
		return nil, bad("has at most %d prompts", MaxDocumentPrompts)
	}
	out := map[string]DocumentPrompt{}
	for _, p := range d.Prompts {
		if !documentIDPattern.MatchString(p.ID) || func() bool { _, dup := out[p.ID]; return dup }() {
			return nil, bad("ids must be unique and match %s", documentIDPattern)
		}
		out[p.ID] = p
		if p.Label == "" || len(p.Label) > 200 {
			return nil, bad("prompt %s needs a label of at most 200 characters", p.ID)
		}
		if !promptTypes[p.Type] {
			return nil, bad("prompt %s: type must be text, number, date or boolean", p.ID)
		}
		if p.Multi && p.Type == "boolean" {
			return nil, bad("prompt %s: a true or false prompt cannot take several values", p.ID)
		}
		if len(p.Default) > 0 && string(p.Default) != "null" {
			if err := checkPromptDefault(p); err != nil {
				return nil, bad("prompt %s: default %v", p.ID, err)
			}
		}
		if p.Values != nil {
			if err := checkPromptSource(p, queries); err != nil {
				return nil, bad("prompt %s: %v", p.ID, err)
			}
		}
	}
	if err := checkPromptDependencies(out); err != nil {
		return nil, bad("%v", err)
	}
	return out, nil
}

// checkPromptDependencies checks the cascading prompts: the parent exists in
// the document, both lists of values are semantic fields of one model (the
// child's list is filtered by the parent's answer as a typed filter on the
// parent's field), and the chain of parents has no cycle. A prompt has at
// most one parent by construction (dependsOn is one id).
func checkPromptDependencies(prompts map[string]DocumentPrompt) error {
	for _, p := range prompts {
		if p.DependsOn == "" {
			continue
		}
		parent, ok := prompts[p.DependsOn]
		switch {
		case p.DependsOn == p.ID:
			return fmt.Errorf("prompt %s cannot depend on itself", p.ID)
		case !ok:
			return fmt.Errorf("prompt %s depends on an unknown prompt", p.ID)
		case p.Values == nil || p.Values.Kind != "field" || parent.Values == nil || parent.Values.Kind != "field":
			return fmt.Errorf("prompt %s: a dependent prompt and its parent both need a list from a field", p.ID)
		case p.Values.Model != parent.Values.Model:
			return fmt.Errorf("prompt %s: a dependent prompt and its parent must list fields of the same model", p.ID)
		}
		// Walk up the chain; it ends at a prompt with no parent or loops.
		seen := map[string]bool{p.ID: true}
		for cur := parent; ; {
			if seen[cur.ID] {
				return fmt.Errorf("prompt %s depends on itself through other prompts", p.ID)
			}
			seen[cur.ID] = true
			if cur.DependsOn == "" {
				break
			}
			next, ok := prompts[cur.DependsOn]
			if !ok {
				return fmt.Errorf("prompt %s depends on an unknown prompt", cur.ID)
			}
			cur = next
		}
	}
	return nil
}

func checkPromptDefault(p DocumentPrompt) error {
	var list []json.RawMessage
	if p.Multi {
		if json.Unmarshal(p.Default, &list) != nil {
			return errors.New("must be a list of values for a multi prompt")
		}
		if len(list) < 1 || len(list) > MaxPromptValues {
			return fmt.Errorf("takes between 1 and %d values", MaxPromptValues)
		}
	} else {
		list = []json.RawMessage{p.Default}
	}
	for _, raw := range list {
		if _, err := CheckPromptValue(p.Type, raw); err != nil {
			return err
		}
	}
	return nil
}

func checkPromptSource(p DocumentPrompt, queries map[string]bool) error {
	v := p.Values
	switch v.Kind {
	case "static":
		if len(v.Items) < 1 || len(v.Items) > MaxPromptValues {
			return fmt.Errorf("a static list takes between 1 and %d items", MaxPromptValues)
		}
		for _, it := range v.Items {
			if _, err := CheckPromptValue(p.Type, it.Value); err != nil {
				return fmt.Errorf("list item %w", err)
			}
			if len(it.Label) > 200 {
				return errors.New("list labels are limited to 200 characters")
			}
		}
	case "query":
		if !queries[v.QueryID] || v.Column == "" || len(v.Column) > 200 {
			return errors.New("a list from a query needs a defined query and a column")
		}
	case "field":
		if v.Model == "" || v.Field == "" || len(v.Model) > 200 || len(v.Field) > 200 {
			return errors.New("a list from a field needs a model and a field")
		}
	default:
		return errors.New("values kind must be static, query or field")
	}
	return nil
}

// validateQueryPromptRefs checks that the filters of a semantic query that
// name a prompt name a defined one and use an operator that fits it.
func validateQueryPromptRefs(queryJSON json.RawMessage, prompts map[string]DocumentPrompt) error {
	var q struct {
		Kind    string        `json:"kind"`
		Filters []queryFilter `json:"filters"`
		Where   *queryFilter  `json:"where"`
	}
	if json.Unmarshal(queryJSON, &q) != nil || q.Kind == "sql" {
		return nil
	}
	var check func(fs []queryFilter, depth int) error
	check = func(fs []queryFilter, depth int) error {
		if depth > maxPromptTreeDepth {
			return fmt.Errorf("%w: document filter groups nest too deeply", ErrInvalid)
		}
		for _, f := range fs {
			if f.Op == "and" || f.Op == "or" {
				if err := check(f.Filters, depth+1); err != nil {
					return err
				}
				continue
			}
			if f.Prompt == "" {
				continue
			}
			p, ok := prompts[f.Prompt]
			if !ok {
				return fmt.Errorf("%w: document filter on %q refers to an unknown prompt", ErrInvalid, f.Field)
			}
			if !promptFilterOps[f.Op] || p.Multi != PromptOpTakesList(f.Op) {
				return fmt.Errorf("%w: document filter on %q: operator %q does not fit prompt %s", ErrInvalid, f.Field, f.Op, p.ID)
			}
		}
		return nil
	}
	if err := check(q.Filters, 1); err != nil {
		return err
	}
	if q.Where != nil {
		return check([]queryFilter{*q.Where}, 1)
	}
	return nil
}
