package app

import (
	"github.com/AxelBroberg/kpivia/internal/input"
)

// newInput builds governed input tables. They need the database, the
// authorisation services and an audit store that records inside transactions.
func (a *App) newInput() *input.Service {
	aud, ok := a.Audit.(input.Auditor)
	if a.DB == nil || a.Authz == nil || a.AuthzService == nil || !ok {
		return nil
	}
	return input.New(input.Deps{DB: a.DB, Checker: a.Authz, Subject: a.subject, Grants: a.AuthzService, Audit: aud})
}
