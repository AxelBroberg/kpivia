// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"unicode/utf8"
)

// Limits of a dashboard definition.
const (
	DashboardColumns     = 12
	MaxDashboardTabs     = 20
	MaxDashboardCards    = 200
	MaxDashboardRows     = 100
	MaxCardMarkdownRunes = 10000
	maxDashboardIDLen    = 64
	maxDashboardNameLen  = 100
	maxCardTitleLen      = 200
)

// Card types of a dashboard.
const (
	CardQuestion = "question"
	CardText     = "text"
	// CardInputForm adds rows to an input table; CardInputTable edits them
	// (ADR-0021). What a viewer may do is decided by their grants on the
	// table, never by the dashboard.
	CardInputForm  = "input_form"
	CardInputTable = "input_table"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type dashboardDefinition struct {
	SchemaVersion int               `json:"schemaVersion"`
	Tabs          []dashboardTab    `json:"tabs"`
	Cards         []dashboardCard   `json:"cards"`
	Filters       []dashboardFilter `json:"filters"`
	Parameters    []dashboardParam  `json:"parameters"`
}

// dashboardParam is a what-if control. Its value is chosen by the viewer and
// never stored; Key is "model.name" of a semantic model parameter, set on
// every question whose model declares it (ADR-0023).
type dashboardParam struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Key     string   `json:"key"`
	Default float64  `json:"default"`
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Step    *float64 `json:"step"`
}

// dashboardFilter is a filter widget. Its value is chosen by the viewer and is
// never stored; `mappings` say which field of each semantic model it filters,
// so one widget can filter questions built on different models.
type dashboardFilter struct {
	ID       string          `json:"id"`
	Label    string          `json:"label"`
	Type     string          `json:"type"`
	Op       string          `json:"op"`
	Default  json.RawMessage `json:"default"`
	Mappings []filterMapping `json:"mappings"`
}

type filterMapping struct {
	ModelID string `json:"modelId"`
	Field   string `json:"field"`
}

type dashboardTab struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type textStyle struct {
	Align      string `json:"align"`
	Size       string `json:"size"`
	Colour     string `json:"colour"`
	Background string `json:"background"`
}

var (
	textAligns = map[string]bool{"": true, "left": true, "center": true, "right": true}
	textSizes  = map[string]bool{"": true, "small": true, "normal": true, "large": true, "xlarge": true}
	hexColour  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func (t *textStyle) validate() error {
	if t == nil {
		return nil
	}
	if !textAligns[t.Align] || !textSizes[t.Size] ||
		(t.Colour != "" && !hexColour.MatchString(t.Colour)) ||
		(t.Background != "" && !hexColour.MatchString(t.Background)) {
		return fmt.Errorf("%w: a text card style has an unknown alignment, size or colour", ErrInvalid)
	}
	return nil
}

type dashboardCard struct {
	ID         string `json:"id"`
	Tab        string `json:"tab"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	QuestionID string `json:"questionId"`
	Markdown   string `json:"markdown"`
	// TextStyle is how a text card looks.
	TextStyle *textStyle `json:"textStyle"`
	// InputTableID names the input table of an input card. ReadOnly shows
	// the card without editing even to people who may edit the table.
	InputTableID string `json:"inputTableId"`
	ReadOnly     bool   `json:"readOnly"`
	X            int    `json:"x"`
	Y            int    `json:"y"`
	W            int    `json:"w"`
	H            int    `json:"h"`
}

// ValidateDashboard checks the structure of a dashboard definition, as
// documented by the DashboardDefinition schema in api/openapi.yaml: tabs, and
// cards placed on a 12 column grid. Only structure is checked. A question
// card stores a reference; whether the viewer may open that question is
// decided when the card loads, so a dashboard never shares a question's data.
// Markdown is stored as written and must be rendered without raw HTML.
func ValidateDashboard(definition json.RawMessage) error {
	var d dashboardDefinition
	if err := json.Unmarshal(definition, &d); err != nil {
		return fmt.Errorf("%w: dashboard definition: fields have the wrong types", ErrInvalid)
	}
	if d.SchemaVersion != 1 {
		return fmt.Errorf("%w: dashboard schemaVersion must be 1", ErrInvalid)
	}
	if len(d.Tabs) < 1 || len(d.Tabs) > MaxDashboardTabs {
		return fmt.Errorf("%w: a dashboard needs 1 to %d tabs", ErrInvalid, MaxDashboardTabs)
	}
	if len(d.Cards) > MaxDashboardCards {
		return fmt.Errorf("%w: a dashboard has at most %d cards", ErrInvalid, MaxDashboardCards)
	}
	tabs := make(map[string]bool, len(d.Tabs))
	for _, t := range d.Tabs {
		if err := checkDashboardID(t.ID, "tab id"); err != nil {
			return err
		}
		if tabs[t.ID] {
			return fmt.Errorf("%w: duplicate tab id", ErrInvalid)
		}
		tabs[t.ID] = true
		if n := utf8.RuneCountInString(t.Name); n < 1 || n > maxDashboardNameLen {
			return fmt.Errorf("%w: a tab name needs 1 to %d characters", ErrInvalid, maxDashboardNameLen)
		}
	}
	if err := validateFilters(d.Filters); err != nil {
		return err
	}
	if err := validateParams(d.Parameters); err != nil {
		return err
	}
	cards := make(map[string]bool, len(d.Cards))
	for _, c := range d.Cards {
		if err := validateCard(c, tabs); err != nil {
			return err
		}
		if cards[c.ID] {
			return fmt.Errorf("%w: duplicate card id", ErrInvalid)
		}
		cards[c.ID] = true
	}
	return nil
}

func validateCard(c dashboardCard, tabs map[string]bool) error {
	if err := checkDashboardID(c.ID, "card id"); err != nil {
		return err
	}
	if !tabs[c.Tab] {
		return fmt.Errorf("%w: a card is on a tab that does not exist", ErrInvalid)
	}
	if utf8.RuneCountInString(c.Title) > maxCardTitleLen {
		return fmt.Errorf("%w: a card title is longer than %d characters", ErrInvalid, maxCardTitleLen)
	}
	if c.W < 1 || c.H < 1 || c.X < 0 || c.Y < 0 || c.X+c.W > DashboardColumns || c.H > MaxDashboardRows {
		return fmt.Errorf("%w: a card must fit the %d column grid", ErrInvalid, DashboardColumns)
	}
	switch c.Type {
	case CardQuestion:
		if !uuidPattern.MatchString(c.QuestionID) {
			return fmt.Errorf("%w: a question card needs a questionId", ErrInvalid)
		}
	case CardInputForm, CardInputTable:
		if !uuidPattern.MatchString(c.InputTableID) {
			return fmt.Errorf("%w: an input card needs an inputTableId", ErrInvalid)
		}
	case CardText:
		if utf8.RuneCountInString(c.Markdown) > MaxCardMarkdownRunes {
			return fmt.Errorf("%w: card text is longer than %d characters", ErrInvalid, MaxCardMarkdownRunes)
		}
		return c.TextStyle.validate()
	default:
		return fmt.Errorf("%w: card type must be %q, %q, %q or %q", ErrInvalid, CardQuestion, CardText, CardInputForm, CardInputTable)
	}
	return nil
}

func checkDashboardID(id, what string) error {
	if n := len(id); n < 1 || n > maxDashboardIDLen {
		return fmt.Errorf("%w: %s needs 1 to %d characters", ErrInvalid, what, maxDashboardIDLen)
	}
	return nil
}

// Limits and vocabularies of dashboard filters.
const (
	MaxDashboardFilters = 20
	maxFilterMappings   = 50
	maxFieldLen         = 200
)

var (
	filterTypes = map[string]bool{"text": true, "number": true, "date": true, "boolean": true}
	// Operators a filter widget may use; a subset of the semantic query's.
	filterOps = map[string]bool{
		"eq": true, "neq": true, "in": true, "not_in": true, "gt": true, "gte": true,
		"lt": true, "lte": true, "between": true, "contains": true, "starts_with": true,
	}
)

func validateFilters(filters []dashboardFilter) error {
	if len(filters) > MaxDashboardFilters {
		return fmt.Errorf("%w: a dashboard has at most %d filters", ErrInvalid, MaxDashboardFilters)
	}
	seen := make(map[string]bool, len(filters))
	for _, f := range filters {
		if err := checkDashboardID(f.ID, "filter id"); err != nil {
			return err
		}
		if seen[f.ID] {
			return fmt.Errorf("%w: duplicate filter id", ErrInvalid)
		}
		seen[f.ID] = true
		if n := utf8.RuneCountInString(f.Label); n < 1 || n > maxDashboardNameLen {
			return fmt.Errorf("%w: a filter label needs 1 to %d characters", ErrInvalid, maxDashboardNameLen)
		}
		if !filterTypes[f.Type] {
			return fmt.Errorf("%w: filter type must be text, number, date or boolean", ErrInvalid)
		}
		if !filterOps[f.Op] {
			return fmt.Errorf("%w: filter operator is not supported", ErrInvalid)
		}
		if len(f.Default) > 0 && len(f.Default) > 4096 {
			return fmt.Errorf("%w: a filter default is too large", ErrInvalid)
		}
		if len(f.Mappings) > maxFilterMappings {
			return fmt.Errorf("%w: a filter maps at most %d models", ErrInvalid, maxFilterMappings)
		}
		models := make(map[string]bool, len(f.Mappings))
		for _, m := range f.Mappings {
			if !uuidPattern.MatchString(m.ModelID) || m.Field == "" || utf8.RuneCountInString(m.Field) > maxFieldLen {
				return fmt.Errorf("%w: a filter mapping needs a modelId and a field", ErrInvalid)
			}
			if models[m.ModelID] {
				return fmt.Errorf("%w: a filter maps a model twice", ErrInvalid)
			}
			models[m.ModelID] = true
		}
	}
	return nil
}

// MaxDashboardParams bounds what-if controls on a dashboard.
const MaxDashboardParams = 20

var paramKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}\.[a-z][a-z0-9_]{0,62}$`)

func validateParams(params []dashboardParam) error {
	if len(params) > MaxDashboardParams {
		return fmt.Errorf("%w: a dashboard has at most %d parameters", ErrInvalid, MaxDashboardParams)
	}
	ids := make(map[string]bool, len(params))
	keys := make(map[string]bool, len(params))
	for _, p := range params {
		if err := checkDashboardID(p.ID, "parameter id"); err != nil {
			return err
		}
		if ids[p.ID] || keys[p.Key] {
			return fmt.Errorf("%w: duplicate parameter", ErrInvalid)
		}
		ids[p.ID], keys[p.Key] = true, true
		if n := utf8.RuneCountInString(p.Label); n < 1 || n > maxDashboardNameLen {
			return fmt.Errorf("%w: a parameter label needs 1 to %d characters", ErrInvalid, maxDashboardNameLen)
		}
		if !paramKeyPattern.MatchString(p.Key) {
			return fmt.Errorf("%w: a parameter key is model.name of a model parameter", ErrInvalid)
		}
		for _, f := range []*float64{p.Min, p.Max, p.Step} {
			if f != nil && (math.IsNaN(*f) || math.IsInf(*f, 0)) {
				return fmt.Errorf("%w: parameter bounds must be finite numbers", ErrInvalid)
			}
		}
		if math.IsNaN(p.Default) || math.IsInf(p.Default, 0) {
			return fmt.Errorf("%w: a parameter default must be a finite number", ErrInvalid)
		}
		if (p.Min != nil && p.Max != nil && *p.Min > *p.Max) ||
			(p.Min != nil && p.Default < *p.Min) || (p.Max != nil && p.Default > *p.Max) ||
			(p.Step != nil && *p.Step <= 0) {
			return fmt.Errorf("%w: parameter min, max, step and default do not fit together", ErrInvalid)
		}
	}
	return nil
}
