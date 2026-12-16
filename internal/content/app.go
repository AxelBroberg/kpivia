// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// KindApp is a data app: pages of cards with role-based visibility, plus the
// actions, optional approval flow and outbound webhooks of ADR-0024. Only the
// definition is stored here; requests and their immutable trail live in
// internal/app requests tables, never in a content version.
const KindApp = "app"

// Limits of a data app definition.
const (
	MaxAppPages    = 20
	MaxAppCards    = 200
	MaxAppActions  = 20
	MaxAppHooks    = 10
	maxAppLabelLen = 100
)

// CardRequests lists the approval requests of an app and offers its actions.
const CardRequests = "requests"

// App action types.
const (
	ActionSubmit  = "submit"
	ActionApprove = "approve"
	ActionReject  = "reject"
	ActionComment = "comment"
	ActionAssign  = "assign"
)

// AppEvents are the events a webhook can subscribe to. They equal the action
// types: a webhook fires after the action succeeded and was recorded.
var appEvents = map[string]bool{
	ActionSubmit: true, ActionApprove: true, ActionReject: true,
	ActionComment: true, ActionAssign: true,
}

// appRoles are the built-in roles a visibleTo list may name.
var appRoles = map[string]bool{"viewer": true, "analyst": true, "editor": true, "admin": true, "auditor": true}

type appDefinition struct {
	SchemaVersion int          `json:"schemaVersion"`
	Pages         []appPage    `json:"pages"`
	Cards         []appCard    `json:"cards"`
	Actions       []appAction  `json:"actions"`
	Approval      *appApproval `json:"approval"`
	Webhooks      []appWebhook `json:"webhooks"`
}

type appPage struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	VisibleTo []string `json:"visibleTo"`
}

type appCard struct {
	dashboardCard
	VisibleTo []string `json:"visibleTo"`
}

type appAction struct {
	ID             string   `json:"id"`
	Type           string   `json:"type"`
	Label          string   `json:"label"`
	VisibleTo      []string `json:"visibleTo"`
	RequireComment bool     `json:"requireComment"`
	// Webhooks lists the webhook ids this action triggers.
	Webhooks []string `json:"webhooks"`
}

type appApproval struct {
	InputTableID  string   `json:"inputTableId"`
	ApproverRoles []string `json:"approverRoles"`
}

type appWebhook struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// ValidateApp checks the structure of a data app definition, as documented by
// the DataAppDefinition schema in api/openapi.yaml. Visibility lists narrow
// what the interface shows; they never grant access: every read and write
// still passes the viewer's own permissions and the data policies of ADR-0007.
// A webhook URL is checked for shape here (https, no credentials); the egress
// policy that blocks private and metadata addresses is enforced when it fires.
func ValidateApp(definition json.RawMessage) error {
	if len(definition) > MaxDefinitionSize {
		return fmt.Errorf("%w: app definition is larger than %d KiB", ErrInvalid, MaxDefinitionSize>>10)
	}
	var d appDefinition
	if err := json.Unmarshal(definition, &d); err != nil {
		return fmt.Errorf("%w: app definition: fields have the wrong types", ErrInvalid)
	}
	if d.SchemaVersion != 1 {
		return fmt.Errorf("%w: app schemaVersion must be 1", ErrInvalid)
	}
	if len(d.Pages) < 1 || len(d.Pages) > MaxAppPages {
		return fmt.Errorf("%w: an app needs 1 to %d pages", ErrInvalid, MaxAppPages)
	}
	pages := make(map[string]bool, len(d.Pages))
	for _, p := range d.Pages {
		if err := checkDashboardID(p.ID, "page id"); err != nil {
			return err
		}
		if pages[p.ID] {
			return fmt.Errorf("%w: duplicate page id", ErrInvalid)
		}
		pages[p.ID] = true
		if n := utf8.RuneCountInString(p.Name); n < 1 || n > maxDashboardNameLen {
			return fmt.Errorf("%w: a page name needs 1 to %d characters", ErrInvalid, maxDashboardNameLen)
		}
		if err := checkRoles(p.VisibleTo); err != nil {
			return err
		}
	}
	if len(d.Cards) > MaxAppCards {
		return fmt.Errorf("%w: an app has at most %d cards", ErrInvalid, MaxAppCards)
	}
	seen := make(map[string]bool, len(d.Cards))
	for _, c := range d.Cards {
		if seen[c.ID] {
			return fmt.Errorf("%w: duplicate card id", ErrInvalid)
		}
		seen[c.ID] = true
		if err := checkRoles(c.VisibleTo); err != nil {
			return err
		}
		dc := c.dashboardCard
		if dc.Type == CardRequests {
			// A requests card has no payload; check placement as a text card.
			dc.Type = CardText
		}
		if err := validateCard(dc, pages); err != nil {
			return err
		}
	}
	hooks := make(map[string]bool, len(d.Webhooks))
	if len(d.Webhooks) > MaxAppHooks {
		return fmt.Errorf("%w: an app has at most %d webhooks", ErrInvalid, MaxAppHooks)
	}
	for _, h := range d.Webhooks {
		if err := checkDashboardID(h.ID, "webhook id"); err != nil {
			return err
		}
		if hooks[h.ID] {
			return fmt.Errorf("%w: duplicate webhook id", ErrInvalid)
		}
		hooks[h.ID] = true
		if n := utf8.RuneCountInString(h.Name); n < 1 || n > maxAppLabelLen {
			return fmt.Errorf("%w: a webhook name needs 1 to %d characters", ErrInvalid, maxAppLabelLen)
		}
		u, err := url.Parse(h.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(h.URL) > 2048 || strings.ContainsAny(h.URL, "\r\n ") {
			return fmt.Errorf("%w: a webhook url must be a plain https URL without credentials", ErrInvalid)
		}
	}
	if len(d.Actions) > MaxAppActions {
		return fmt.Errorf("%w: an app has at most %d actions", ErrInvalid, MaxAppActions)
	}
	actions := make(map[string]bool, len(d.Actions))
	for _, a := range d.Actions {
		if err := checkDashboardID(a.ID, "action id"); err != nil {
			return err
		}
		if actions[a.ID] {
			return fmt.Errorf("%w: duplicate action id", ErrInvalid)
		}
		actions[a.ID] = true
		if !appEvents[a.Type] {
			return fmt.Errorf("%w: action type must be submit, approve, reject, comment or assign", ErrInvalid)
		}
		if n := utf8.RuneCountInString(a.Label); n < 1 || n > maxAppLabelLen {
			return fmt.Errorf("%w: an action label needs 1 to %d characters", ErrInvalid, maxAppLabelLen)
		}
		if err := checkRoles(a.VisibleTo); err != nil {
			return err
		}
		for _, w := range a.Webhooks {
			if !hooks[w] {
				return fmt.Errorf("%w: an action names a webhook that does not exist", ErrInvalid)
			}
		}
		if a.Type != ActionComment && d.Approval == nil {
			return fmt.Errorf("%w: submit, approve, reject and assign actions need an approval flow", ErrInvalid)
		}
	}
	if d.Approval != nil {
		if !uuidPattern.MatchString(d.Approval.InputTableID) {
			return fmt.Errorf("%w: approval.inputTableId must be a UUID", ErrInvalid)
		}
		if len(d.Approval.ApproverRoles) == 0 {
			return fmt.Errorf("%w: approval needs at least one approver role", ErrInvalid)
		}
		if err := checkRoles(d.Approval.ApproverRoles); err != nil {
			return err
		}
	}
	return nil
}

func checkRoles(roles []string) error {
	if len(roles) > len(appRoles) {
		return fmt.Errorf("%w: too many roles", ErrInvalid)
	}
	for _, r := range roles {
		if !appRoles[r] {
			return fmt.Errorf("%w: unknown role %q", ErrInvalid, r)
		}
	}
	return nil
}
