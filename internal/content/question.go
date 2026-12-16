// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
)

// Kinds of saved question.
const (
	QuestionSQL      = "sql"
	QuestionSemantic = "semantic"
)

// ValidateQuestion checks the definition of a saved question. The shape is
// documented by the QuestionDefinition schema in api/openapi.yaml:
//
//	{
//	  "kind": "sql" | "semantic",
//	  "dataSourceId": "<uuid>",     // sql: where the statement runs
//	  "sql": "<statement>",         // sql
//	  "modelId": "<uuid>",          // semantic: the semantic model
//	  "query": { ... },             // semantic: the semantic query
//	  "parameters": [ ... ],        // optional named parameters and defaults
//	  "visualisation": { "type": "bar", "settings": { ... } }
//	}
//
// Only the structure is checked here. Whether the viewer may run the query is
// decided when it runs, with the viewer's own permissions and data policies.
func ValidateQuestion(definition json.RawMessage) error {
	var d struct {
		Kind          string          `json:"kind"`
		DataSourceID  string          `json:"dataSourceId"`
		SQL           string          `json:"sql"`
		ModelID       string          `json:"modelId"`
		Query         json.RawMessage `json:"query"`
		Visualisation json.RawMessage `json:"visualisation"`
	}
	if err := json.Unmarshal(definition, &d); err != nil {
		return fmt.Errorf("%w: question definition: %s", ErrInvalid, "fields have the wrong types")
	}
	switch d.Kind {
	case QuestionSQL:
		if d.DataSourceID == "" || d.SQL == "" {
			return fmt.Errorf("%w: a SQL question needs dataSourceId and sql", ErrInvalid)
		}
	case QuestionSemantic:
		if d.ModelID == "" || !isObject(d.Query) {
			return fmt.Errorf("%w: a semantic question needs modelId and a query object", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: question kind must be %q or %q", ErrInvalid, QuestionSQL, QuestionSemantic)
	}
	if len(d.Visualisation) > 0 && !isObject(d.Visualisation) {
		return fmt.Errorf("%w: visualisation must be an object", ErrInvalid)
	}
	return nil
}

func isObject(raw json.RawMessage) bool {
	var m map[string]json.RawMessage
	return json.Unmarshal(raw, &m) == nil && m != nil
}
