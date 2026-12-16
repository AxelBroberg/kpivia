// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"fmt"

	"github.com/AxelBroberg/kpivia/internal/dataapp"
	"github.com/AxelBroberg/kpivia/internal/delivery"
)

// newDataApp builds the approval flows and webhooks of data apps. It needs
// the content and input services, so it is built after them. Webhooks go
// through the same egress policy as scheduled deliveries.
func (a *App) newDataApp() (*dataapp.Service, error) {
	aud, ok := a.Audit.(dataapp.Auditor)
	if a.DB == nil || a.Content == nil || a.Input == nil || a.AuthzService == nil || !ok {
		return nil, nil //nolint:nilnil // the module is optional without a database
	}
	egress, err := delivery.NewEgress(a.Config.Delivery.EgressAllow)
	if err != nil {
		return nil, fmt.Errorf("data apps: %w", err)
	}
	return dataapp.New(dataapp.Deps{
		DB: a.DB, Subject: a.subject, Apps: a.Content, Inputs: a.Input, Roles: a.AuthzService,
		Audit: aud, Crypto: a.Crypto, Delivery: delivery.NewRouter(nil, egress), PublicURL: a.Config.PublicURL,
	}), nil
}
