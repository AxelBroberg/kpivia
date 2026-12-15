package content

import (
	"encoding/json"
	"fmt"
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
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type dashboardDefinition struct {
	SchemaVersion int             `json:"schemaVersion"`
	Tabs          []dashboardTab  `json:"tabs"`
	Cards         []dashboardCard `json:"cards"`
}

type dashboardTab struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type dashboardCard struct {
	ID         string `json:"id"`
	Tab        string `json:"tab"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	QuestionID string `json:"questionId"`
	Markdown   string `json:"markdown"`
	X          int    `json:"x"`
	Y          int    `json:"y"`
	W          int    `json:"w"`
	H          int    `json:"h"`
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
	case CardText:
		if utf8.RuneCountInString(c.Markdown) > MaxCardMarkdownRunes {
			return fmt.Errorf("%w: card text is longer than %d characters", ErrInvalid, MaxCardMarkdownRunes)
		}
	default:
		return fmt.Errorf("%w: card type must be %q or %q", ErrInvalid, CardQuestion, CardText)
	}
	return nil
}

func checkDashboardID(id, what string) error {
	if n := len(id); n < 1 || n > maxDashboardIDLen {
		return fmt.Errorf("%w: %s needs 1 to %d characters", ErrInvalid, what, maxDashboardIDLen)
	}
	return nil
}
