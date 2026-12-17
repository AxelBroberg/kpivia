// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/api"
	"github.com/AxelBroberg/kpivia/internal/auth"
	"github.com/AxelBroberg/kpivia/internal/datasource/uploads"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/platform/mail"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// newSchedule wires scheduled reports. It needs the database, the content
// service and encryption keys (channel URLs are secrets).
func (a *App) newSchedule() error {
	if a.DB == nil || a.Content == nil || a.Authz == nil || a.Queries == nil || a.Crypto == nil {
		return nil
	}
	c := a.Config
	var mailer mail.Sender
	if c.SMTP.Enabled() {
		m, err := mail.NewSMTP(mail.Config{
			Host: c.SMTP.Host, Port: c.SMTP.Port, Username: c.SMTP.Username, Password: c.SMTP.Password,
			From: c.SMTP.From, TLS: mail.TLSMode(c.SMTP.TLS),
		})
		if err != nil {
			return fmt.Errorf("schedule: %w", err)
		}
		mailer = a.brandedMail(m)
	}
	egress, err := delivery.NewEgress(c.Delivery.EgressAllow)
	if err != nil {
		return fmt.Errorf("schedule: %w", err)
	}
	dir := schedule.NewDBDirectory(a.DB, func(ctx context.Context, u schedule.UserRef) context.Context {
		return auth.WithPrincipal(ctx, &auth.Principal{
			User:   auth.User{ID: u.ID, Kind: auth.KindUser, Email: u.Email, DisplayName: u.Name, Status: auth.StatusActive, FormatRegion: u.FormatRegion},
			Method: auth.MethodPassword,
		})
	})
	a.Schedule = schedule.New(schedule.Deps{
		DB: a.DB, Checker: a.Authz, Subject: a.subject, Content: a.Content, Directory: dir,
		Runner: schedule.Chain{
			schedule.SQLRunner{Engine: a.Queries, Checker: a.Authz, Principal: a.principal},
			api.NewSemanticRunner(api.Deps{
				DataSources: a.DataSources, Queries: a.Queries, Principal: a.principal,
				AuthzService: a.AuthzService, Authz: a.Authz, Semantic: a.Semantic,
			}),
		},
		Reports: api.NewReportRenderer(api.Deps{
			DataSources: a.DataSources, Queries: a.Queries, Principal: a.principal,
			AuthzService: a.AuthzService, Authz: a.Authz, Semantic: a.Semantic,
		}),
		Digests: api.NewDigestRunner(api.Deps{
			DataSources: a.DataSources, Queries: a.Queries, Principal: a.principal,
			AuthzService: a.AuthzService, Authz: a.Authz, Semantic: a.Semantic,
		}),
		Delivery:     delivery.NewRouter(mailer, egress),
		Materialiser: uploadsMaterialiser{a.Uploads},
		Crypto:       a.Crypto, Audit: a.Audit, Logger: a.Logger, PublicURL: c.PublicURL, DefaultLanguage: c.DefaultLanguage,
		MaxAttachmentBytes:  int64(c.Delivery.MaxAttachmentMB) << 20,
		AllowSendAsOwner:    c.Schedule.SendAsOwner,
		EmailEnabled:        mailer != nil,
		AllowedEmailDomains: c.Schedule.AllowedEmailDomains,
	})
	schedule.Register(a.jobRegistry, a.Schedule)
	schedule.RegisterAlerts(a.jobRegistry, a.Schedule)
	schedule.RegisterRefresh(a.jobRegistry, a.Schedule)
	schedule.RegisterFollows(a.jobRegistry, a.Schedule)
	return nil
}

// uploadsMaterialiser replaces a table of an uploads data source with a CSV.
type uploadsMaterialiser struct{ svc *uploads.Service }

func (m uploadsMaterialiser) Materialise(ctx context.Context, source uuid.UUID, table string, retentionDays int, csv []byte) error {
	if m.svc == nil {
		return errors.New("uploads are not available")
	}
	st, err := m.svc.Stage(ctx, source, "materialised.csv", bytes.NewReader(csv))
	if err != nil {
		return err
	}
	defer st.Remove()
	_, err = m.svc.Load(ctx, st, uploads.LoadInput{Table: table, Mode: uploads.ModeReplace, RetentionDays: retentionDays})
	return err
}
