// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package gitsync

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/content"
)

// Names maps the IDs of things a definition refers to onto their names, and
// back. The same model has another ID in another installation; its name is
// what identifies it in files.
type Names struct {
	ModelByID, ModelByName           map[string]string
	DataSourceByID, DataSourceByName map[string]string
}

// NewNames builds the lookups from id to name pairs.
func NewNames(models, dataSources map[uuid.UUID]string) Names {
	n := Names{ModelByID: map[string]string{}, ModelByName: map[string]string{}, DataSourceByID: map[string]string{}, DataSourceByName: map[string]string{}}
	for id, name := range models {
		n.ModelByID[id.String()] = name
		n.ModelByName[name] = id.String()
	}
	for id, name := range dataSources {
		n.DataSourceByID[id.String()] = name
		n.DataSourceByName[strings.ToLower(name)] = id.String()
	}
	return n
}

// reference fields: stored (ID) key, portable (name) key.
const (
	idModel, nameModel           = "modelId", "model"
	idDataSource, nameDataSource = "dataSourceId", "dataSource"
)

// ToPortable replaces the IDs of models and data sources in a definition
// by their names. An ID with no known name (a deleted model) is left as it
// is. The definition is changed in place.
func (n Names) ToPortable(kind string, def map[string]any) {
	swap := func(m map[string]any, idKey, nameKey string, byID map[string]string) {
		if s, ok := m[idKey].(string); ok {
			if name, found := byID[strings.ToLower(s)]; found {
				delete(m, idKey)
				m[nameKey] = name
			}
		}
	}
	switch kind {
	case content.KindQuestion:
		swap(def, idModel, nameModel, n.ModelByID)
		swap(def, idDataSource, nameDataSource, n.DataSourceByID)
	case content.KindDashboard:
		for _, f := range asList(def["filters"]) {
			for _, m := range asList(f["mappings"]) {
				swap(m, idModel, nameModel, n.ModelByID)
			}
		}
	case content.KindDocument:
		// Stored SQL names its data source by id; semantic queries use
		// model.field names already.
		for _, q := range asList(def["queries"]) {
			if inner, ok := q["query"].(map[string]any); ok {
				swap(inner, idDataSource, nameDataSource, n.DataSourceByID)
			}
		}
	}
}

// FromPortable is the inverse of ToPortable. A name that matches nothing is
// an error: it would store a question that can never run.
func (n Names) FromPortable(kind string, def map[string]any) error {
	swap := func(m map[string]any, idKey, nameKey string, byName map[string]string, what string, fold bool) error {
		v, ok := m[nameKey]
		if !ok {
			return nil
		}
		name, isStr := v.(string)
		if !isStr {
			return fmt.Errorf("%s must be a name", nameKey)
		}
		if fold {
			name = strings.ToLower(name)
		}
		id, found := byName[name]
		if !found {
			return fmt.Errorf("unknown %s %q", what, v)
		}
		if _, both := m[idKey]; both {
			return fmt.Errorf("%s and %s are both set", nameKey, idKey)
		}
		delete(m, nameKey)
		m[idKey] = id
		return nil
	}
	switch kind {
	case content.KindQuestion:
		if err := swap(def, idModel, nameModel, n.ModelByName, "semantic model", false); err != nil {
			return err
		}
		return swap(def, idDataSource, nameDataSource, n.DataSourceByName, "data source", true)
	case content.KindDashboard:
		for i, f := range asList(def["filters"]) {
			for j, m := range asList(f["mappings"]) {
				if err := swap(m, idModel, nameModel, n.ModelByName, "semantic model", false); err != nil {
					return fmt.Errorf("filters[%d].mappings[%d]: %w", i, j, err)
				}
			}
		}
	case content.KindDocument:
		for i, q := range asList(def["queries"]) {
			if inner, ok := q["query"].(map[string]any); ok {
				if err := swap(inner, idDataSource, nameDataSource, n.DataSourceByName, "data source", true); err != nil {
					return fmt.Errorf("queries[%d]: %w", i, err)
				}
			}
		}
	}
	return nil
}

func asList(v any) []map[string]any {
	list, _ := v.([]any)
	out := make([]map[string]any, 0, len(list))
	for _, e := range list {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
