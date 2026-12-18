// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"fmt"

	"github.com/AxelBroberg/kpivia/internal/ai"
)

// newAI builds the query assistant, or nil when it is not enabled. The
// provider URL is checked here, so a misconfiguration stops the server from
// starting instead of failing the first question.
func (a *App) newAI() (*ai.Assistant, error) {
	c := a.Config.AI
	if !c.Enabled {
		return nil, nil
	}
	p, err := ai.NewOpenAICompatible(c.URL, c.Model, c.APIKey, c.Timeout)
	if err != nil {
		return nil, fmt.Errorf("KPIVIA_AI_URL: %w", err)
	}
	a.Logger.Info("ai assistant enabled", "provider", p.Name())
	return &ai.Assistant{Provider: p, Audit: a.Audit, ShareData: c.ShareData}, nil
}
