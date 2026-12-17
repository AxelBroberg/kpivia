// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package branding

import (
	"context"
	"strings"

	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
)

// defaultName is the name the product ships with.
const defaultName = "Kpivia"

// Mailer wraps a mail.Sender and applies the branding to every message: the
// product name replaces "Kpivia" in the subject and body, and the header and
// footer texts are added around the body.
type Mailer struct {
	Inner kmail.Sender
	Svc   *Service
}

// Send implements mail.Sender. Branding that cannot be read does not stop an
// email: it goes out unbranded.
func (m Mailer) Send(ctx context.Context, msg kmail.Message) error {
	if p, err := m.Svc.Get(ctx); err == nil {
		msg = Apply(p.Settings, msg)
	}
	return m.Inner.Send(ctx, msg)
}

// Apply returns msg with s applied.
func Apply(s Settings, msg kmail.Message) kmail.Message {
	if s.ProductName != "" && s.ProductName != defaultName {
		msg.Subject = strings.ReplaceAll(msg.Subject, defaultName, s.ProductName)
		msg.Text = strings.ReplaceAll(msg.Text, defaultName, s.ProductName)
	}
	if s.EmailHeader != "" {
		msg.Text = s.EmailHeader + "\n\n" + msg.Text
	}
	if s.EmailFooter != "" {
		msg.Text = strings.TrimRight(msg.Text, "\n") + "\n\n-- \n" + s.EmailFooter + "\n"
	}
	return msg
}
