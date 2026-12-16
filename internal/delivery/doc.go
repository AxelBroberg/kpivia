// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package delivery sends reports and alert notifications to people and
// systems: email (SMTP), Slack, Microsoft Teams and signed webhooks, all
// behind the Delivery interface.
//
// # What this package does not decide
//
// Delivery only moves a finished Message. Whether a recipient may receive the
// data in it is decided by the caller (internal/schedule) before the message
// is built, by running the query as the recipient. Nothing here evaluates
// permissions.
//
// # Egress protection
//
// Slack, Teams and webhook targets are URLs chosen by users, so they are a
// server-side request forgery vector. The HTTP client therefore
//
//   - accepts only https URLs without credentials in them,
//   - resolves the host itself at connect time and dials the vetted IP (a DNS
//     answer cannot change between check and connection),
//   - denies loopback, private (RFC 1918, CGNAT, unique local), link-local and
//     cloud metadata addresses by default; an administrator can allow
//     specific ranges with KPIVIA_DELIVERY_EGRESS_ALLOW (metadata and
//     link-local addresses stay denied regardless),
//   - never follows redirects and ignores proxy environment variables, and
//   - bounds the response size and time.
//
// # Webhook signatures
//
// Webhook requests carry X-Kpivia-Signature: t=<unix seconds>,v1=<hex>, where
// v1 is HMAC-SHA256 over "<t>." followed by the exact request body, keyed with
// the channel's secret. Receivers should reject timestamps far from now.
package delivery
