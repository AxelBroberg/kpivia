// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Package schedule runs scheduled report subscriptions: a saved question is
// evaluated on a cron schedule and delivered by email, Slack, Teams or
// webhook (internal/delivery).
//
// # Permission safety
//
// A recipient never receives data they could not open themselves. Every run
// evaluates the question once per recipient, with that recipient as the
// subject: they must be an active user who holds content.read (and
// export.download when a file is attached), can view the question and can
// view its data source. Recipients that are not accounts (an email address
// without a user, a Slack/Teams/webhook channel) only get data when the
// subscription is flagged send-as-owner, in which case the query runs as the
// owner. Send-as-owner is off by default, needs the schedules.admin
// permission, must be enabled by KPIVIA_SCHEDULE_SEND_AS_OWNER and is
// audited. Otherwise such recipients get a notice with a link and no data.
// An email address that belongs to an active user is evaluated as that user.
//
// # Scheduling
//
// A periodic River job claims due subscriptions (FOR UPDATE SKIP LOCKED),
// advances next_run_at and enqueues one run job per subscription. Job
// arguments carry IDs only. A run records one delivery row per recipient, so
// a retried job never sends twice.
package schedule
