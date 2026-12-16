// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/content"
)

// promptAnswer is what the viewer answered to one prompt of a document.
type promptAnswer struct {
	ID     string
	Values []json.RawMessage
}

// checkPromptAnswers validates the viewer's answers against the prompts of
// the stored document: each id must be a defined prompt, given once, and its
// values must fit the prompt's type and multi. It returns the typed values of
// the prompts that were answered; an empty answer counts as none.
func checkPromptAnswers(prompts []content.DocumentPrompt, given []promptAnswer) (map[string][]any, error) {
	if len(given) > content.MaxDocumentPrompts {
		return nil, clientError(http.StatusBadRequest, "Too many prompt answers.")
	}
	byID := map[string]content.DocumentPrompt{}
	for _, p := range prompts {
		byID[p.ID] = p
	}
	out := map[string][]any{}
	seen := map[string]bool{}
	for _, a := range given {
		if seen[a.ID] {
			return nil, clientError(http.StatusBadRequest, "A prompt is answered twice.")
		}
		seen[a.ID] = true
		p, ok := byID[a.ID]
		if !ok {
			return nil, clientError(http.StatusBadRequest, "The document has no such prompt.")
		}
		vals, err := content.CheckPromptValues(p, a.Values)
		if err != nil {
			return nil, clientError(http.StatusBadRequest, fmt.Sprintf("The answer to the prompt %q %s.", p.Label, err))
		}
		if len(vals) > 0 {
			out[p.ID] = vals
		}
	}
	return out, nil
}

// substitutePrompts returns the stored semantic query with the filters that
// name a prompt turned into ordinary typed filters on the viewer's answers.
// A filter whose optional prompt has no answer is dropped; a required prompt
// without an answer is a client error. The values are checked first and
// travel as typed values of the semantic query, never as text in SQL.
func substitutePrompts(stored json.RawMessage, prompts []content.DocumentPrompt, given []promptAnswer) (json.RawMessage, error) {
	answers, err := checkPromptAnswers(prompts, given)
	if err != nil {
		return nil, err
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(stored, &q) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	rawFilters, ok := q["filters"]
	if !ok {
		return stored, nil
	}
	var filters []json.RawMessage
	if json.Unmarshal(rawFilters, &filters) != nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
	}
	byID := map[string]content.DocumentPrompt{}
	for _, p := range prompts {
		byID[p.ID] = p
	}
	kept := make([]json.RawMessage, 0, len(filters))
	changed := false
	for _, raw := range filters {
		var f struct {
			Field  string `json:"field"`
			Op     string `json:"op"`
			Prompt string `json:"prompt"`
		}
		if json.Unmarshal(raw, &f) != nil {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
		}
		if f.Prompt == "" {
			kept = append(kept, raw)
			continue
		}
		changed = true
		p, ok := byID[f.Prompt]
		if !ok {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored query refers to an unknown prompt.")
		}
		vals := answers[p.ID]
		if len(vals) == 0 {
			if p.Optional {
				continue
			}
			return nil, clientError(http.StatusBadRequest, fmt.Sprintf("The prompt %q needs an answer.", p.Label))
		}
		if f.Op == "between" && len(vals) != 2 {
			return nil, clientError(http.StatusBadRequest, fmt.Sprintf("The prompt %q needs exactly two values.", p.Label))
		}
		if !content.PromptOpTakesList(f.Op) && len(vals) != 1 {
			return nil, clientError(http.StatusBadRequest, fmt.Sprintf("The prompt %q takes exactly one value.", p.Label))
		}
		out, err := json.Marshal(struct {
			Field  string `json:"field"`
			Op     string `json:"op"`
			Values []any  `json:"values"`
		}{f.Field, f.Op, vals})
		if err != nil {
			return nil, err
		}
		kept = append(kept, out)
	}
	if !changed {
		return stored, nil
	}
	if len(kept) == 0 {
		delete(q, "filters")
	} else {
		q["filters"], err = json.Marshal(kept)
		if err != nil {
			return nil, err
		}
	}
	return json.Marshal(q)
}
