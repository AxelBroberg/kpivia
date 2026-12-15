package app

import (
	"context"
	"fmt"

	"github.com/AxelBroberg/kpivia/internal/auth"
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
		mailer = m
	}
	egress, err := delivery.NewEgress(c.Delivery.EgressAllow)
	if err != nil {
		return fmt.Errorf("schedule: %w", err)
	}
	dir := schedule.NewDBDirectory(a.DB, func(ctx context.Context, u schedule.UserRef) context.Context {
		return auth.WithPrincipal(ctx, &auth.Principal{
			User:   auth.User{ID: u.ID, Kind: auth.KindUser, Email: u.Email, DisplayName: u.Name, Status: auth.StatusActive},
			Method: auth.MethodPassword,
		})
	})
	a.Schedule = schedule.New(schedule.Deps{
		DB: a.DB, Checker: a.Authz, Subject: a.subject, Content: a.Content, Directory: dir,
		Runner:   schedule.SQLRunner{Engine: a.Queries, Checker: a.Authz, Principal: a.principal},
		Delivery: delivery.NewRouter(mailer, egress),
		Crypto:   a.Crypto, Audit: a.Audit, Logger: a.Logger, PublicURL: c.PublicURL,
		MaxAttachmentBytes: int64(c.Delivery.MaxAttachmentMB) << 20,
		AllowSendAsOwner:   c.Schedule.SendAsOwner,
		EmailEnabled:       mailer != nil,
	})
	schedule.Register(a.jobRegistry, a.Schedule)
	return nil
}
