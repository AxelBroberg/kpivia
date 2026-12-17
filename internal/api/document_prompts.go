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

// promptTreeDepth bounds the walk over a stored filter tree.
const promptTreeDepth = 8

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
	byID := map[string]content.DocumentPrompt{}
	for _, p := range prompts {
		byID[p.ID] = p
	}
	changed := false
	var walk func(list []json.RawMessage, depth int) ([]json.RawMessage, error)
	walk = func(list []json.RawMessage, depth int) ([]json.RawMessage, error) {
		if depth > promptTreeDepth {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored query nests filter groups too deeply.")
		}
		kept := make([]json.RawMessage, 0, len(list))
		for _, raw := range list {
			var f struct {
				Field   string            `json:"field"`
				Op      string            `json:"op"`
				Prompt  string            `json:"prompt"`
				Filters []json.RawMessage `json:"filters"`
			}
			if json.Unmarshal(raw, &f) != nil {
				return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
			}
			if f.Op == "and" || f.Op == "or" {
				members, err := walk(f.Filters, depth+1)
				if err != nil {
					return nil, err
				}
				if len(members) == len(f.Filters) && !changed {
					kept = append(kept, raw)
					continue
				}
				// A group whose members were all dropped has nothing left to say.
				if len(members) == 0 {
					continue
				}
				out, err := json.Marshal(struct {
					Op      string            `json:"op"`
					Filters []json.RawMessage `json:"filters"`
				}{f.Op, members})
				if err != nil {
					return nil, err
				}
				kept = append(kept, out)
				continue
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
			if (f.Op == "between" || f.Op == "not_between") && len(vals) != 2 {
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
		return kept, nil
	}
	if rawFilters, ok := q["filters"]; ok {
		var filters []json.RawMessage
		if json.Unmarshal(rawFilters, &filters) != nil {
			return nil, clientError(http.StatusUnprocessableEntity, "The stored query is not a semantic query.")
		}
		kept, err := walk(filters, 1)
		if err != nil {
			return nil, err
		}
		if changed {
			if len(kept) == 0 {
				delete(q, "filters")
			} else if q["filters"], err = json.Marshal(kept); err != nil {
				return nil, err
			}
		}
	}
	if rawWhere, ok := q["where"]; ok {
		kept, err := walk([]json.RawMessage{rawWhere}, 1)
		if err != nil {
			return nil, err
		}
		if changed {
			if len(kept) == 0 {
				delete(q, "where")
			} else if q["where"], err = json.Marshal(kept[0]); err != nil {
				return nil, err
			}
		}
	}
	if !changed {
		return stored, nil
	}
	return json.Marshal(q)
}
