# Scheduled reports and alerts

A report subscription evaluates a saved question on a cron schedule and
delivers it by email, Slack, Microsoft Teams or a signed webhook. Delivery
channels, SSRF protection and webhook signatures are described in
[delivery.md](delivery.md).

## Running it

Subscriptions run in processes with the worker role (`KPIVIA_ROLES` containing
`worker`). A River periodic job looks for due subscriptions every minute,
advances `next_run_at` and enqueues one run job per subscription. Job arguments
contain only a run ID. A server that was down runs a missed subscription once,
not once per missed occurrence. Run jobs retry up to four times; a retry does
not send again to recipients that already received the report.

Schedules are five-field cron expressions evaluated in an IANA time zone (so
daylight saving time is followed). Runs must be at least five minutes apart.

## Who receives data

Every recipient gets what they could open themselves. For each recipient the
run evaluates the question with that recipient as the subject:

| Recipient | Evaluated as | Without access |
|---|---|---|
| A Kpivia user | that user | skipped (`no_access`), nothing is sent |
| An email address of an active account | that account | skipped (`no_access`) |
| An email address without an account, or a Slack/Teams/webhook channel | nobody | a notice with a link, no data and no file |
| The same, with *send as owner* | the subscription owner | skipped if the owner lost access |

A recipient needs `content.read`, view access on the question and on its data
source, and `export.download` when a file is attached. Disabled users are
skipped. Run history shows a short reason per recipient, never data.

**Send as owner** lets people without an account (an external email address or
a channel) receive data the owner may see. It is off by default, needs
`KPIVIA_SCHEDULE_SEND_AS_OWNER=true` and the `schedules.admin` permission to
turn on for a subscription, and is audited (`schedule.create` and
`schedule.update` record `send_as_owner`; every send is a `report.send` event).
Leave it off unless the audience of the channel is meant to see everything the
owner sees.

## Permissions

| Permission | Built-in roles | Allows |
|---|---|---|
| `schedules.manage` | Analyst, Editor, Admin | create and manage your own subscriptions |
| `schedules.admin` | Admin | see and change everyone's subscriptions, manage delivery channels, enable send-as-owner |

## Attachments

CSV and XLSX are supported. Text cells that start with `=`, `+`, `-` or `@` are
neutralised in CSV. Results over `KPIVIA_DELIVERY_MAX_ATTACHMENT_MB` are not
attached; the message links to the report instead. A run reads at most 100 000
rows. PDF and PNG need the renderer sidecar of the dashboard export work and
are not available yet.

SQL and semantic questions both run. A semantic question takes the same path
as `POST /api/v1/semantic/query`: it is compiled for the recipient, so their
row and column data policies apply, and they need view access to the model's
data source. A recipient who is denied gets nothing, never the owner's result.

## Audit events

`schedule.create`, `schedule.update`, `schedule.delete`, `schedule.run`
(manual), `report.send` (per recipient, with status and reason, never data or
addresses) and `delivery.channel.create|update|delete`.

## Troubleshooting

- Nothing is sent: check that a worker process runs and that `next_run_at` of
  the subscription is in the future (`GET /api/v1/subscriptions`).
- `unavailable` in the run history: the email channel is not configured
  (`KPIVIA_SMTP_*`) or the destination is blocked by the egress policy.
- `delivery_failed`: the endpoint answered with an error; the run retries.

## Alerts

An alert evaluates a saved question on a cron schedule (at least five minutes
apart) and notifies recipients when a condition holds.

Conditions:

- `threshold`: aggregate (`first`, `sum`, `min`, `max`, `avg`, `count`) of a
  result column compared with a value (`gt`, `gte`, `lt`, `lte`, `eq`, `neq`).
- `change`: the same aggregate compared with the previous evaluation, firing
  on an increase, decrease or either by at least a percentage. The first
  evaluation only records the baseline.
- `missing`: never fires, only reports `no_data` when the result is empty.

Every condition reports `no_data` when the result has no rows or the value is
NULL, so each alert is a small state machine per recipient: `ok`, `firing` or
`no_data`.

Because the condition is data, it is evaluated once per recipient, as that
recipient, and the state is kept per recipient. Someone who cannot see the
question is never notified, and a recipient without an account is only
evaluated when *send as owner* is enabled (see above); there is no link-only
notice for alerts. The owner sees their own state, and for other recipients
only that a notice was sent or failed, since their state may reflect data the
owner cannot see.

Notices are de-duplicated: a message goes out when the state differs from what
the recipient was last told (including recovery, unless switched off), and
again while firing only after `repeatMinutes` (0 means never). A failed
delivery is retried at the next evaluation. **Snooze** holds notices back until
a time at most 30 days ahead; evaluation and history continue, and a state
that still holds when the snooze ends is announced then.

Audit events: `alert.create`, `alert.update`, `alert.delete`, `alert.snooze`,
`alert.evaluate` (manual) and `alert.notify` (per recipient, with the state,
never values or addresses).

## Cache refresh and materialisation

Administrators (`schedules.admin`) can schedule two kinds of refresh jobs on
a saved question (`/api/v1/refresh-jobs`).

**Cache warming** re-runs the question for a list of users and stores the
fresh result in the query result cache, so their first dashboard load is fast.
Results are cached per user (or per data policy), so each listed user is
evaluated as that user: someone who cannot see the question or its data source
is skipped and nothing is cached for them. The lifetime of the refreshed
result can be set (up to 24 hours); 0 uses `KPIVIA_QUERY_CACHE_TTL`.
Currently SQL questions are supported.

**Materialisation** runs the question as the administrator who created the job
and replaces a table in an uploads data source (DuckDB) with the result, which
dashboards and questions can then query cheaply. Everyone who has access to
that data source can read the table, so choose a data source whose audience
may see the question's data. The job needs `datasources.manage` and stops with
`no_access` if its creator loses that permission. A result over
1 000 000 rows fails (`too_large`) instead of loading a partial table. Types
are inferred by DuckDB from CSV. Set `retentionDays` to drop the table after
that many days without a refresh; uploads retention handles the cleanup.

The last status and a short detail (counts or a reason code, never data) show
on the job. Audit events: `refresh.create`, `refresh.update`, `refresh.delete`,
`refresh.run` (manual) and `refresh.complete` (system, with status).
