# Audit log

Kpivia records security-relevant events (sign-ins, permission changes, data source and content changes, queries, exports, settings changes) in a tamper-evident audit log in the metadata database. The design is in [security-compliance.md §5](../security-compliance.md#5-audit-logging-and-monitoring); the code is in [`internal/audit`](../../internal/audit).

## What is stored

Each event has an ID (UUIDv7), a sequence number, the time it occurred (UTC), the actor (type and ID), an action such as `auth.login` or `role.grant`, a target (type and ID), an outcome (`success`, `failure` or `denied`), the request ID and trace ID, and a small JSON object of non-personal details.

Personal data (the actor's display name or email, the client IP address and the user agent) is stored separately in `audit_event_personal`. The client IP is the TCP peer address; behind a reverse proxy it is the proxy's address until trusted-proxy handling lands.

## Integrity

- **Hash chain.** Every event stores `hash = SHA-256(prev_hash || canonical event)`. Changing, inserting, deleting or reordering any event breaks the chain from that point. The chain head (last sequence number and hash) is kept in `audit_chain_head`, so removing events from the end is detected too.
- **Append-only table.** Triggers reject `UPDATE`, `DELETE` and `TRUNCATE` on `audit_events` for every role, and the migration revokes those privileges from every role except the one that ran it (see [database.md](database.md#roles-least-privilege)). Use a separate migration role in production so that the running server cannot drop the triggers.
- **Personal data.** Each event commits to its personal data with a salted SHA-256 digest. Personal rows can be deleted (pseudonymisation, GDPR Art. 17) without breaking the chain, but not changed.

A database superuser can still rewrite the whole chain consistently. To detect that, keep a copy of the chain head outside the database: note the head hash that `kpivia audit verify` prints, or export events to a SIEM (below): every exported event carries its hash and the previous hash. A rewritten history no longer contains a head you recorded earlier.

## Retention and pseudonymisation

| Variable                               | Default | Meaning                                                                                               |
| -------------------------------------- | ------- | ----------------------------------------------------------------------------------------------------- |
| `KPIVIA_AUDIT_PSEUDONYMISE_AFTER_DAYS` | `180`   | Remove personal data (actor name, client IP, user agent) from events older than this. `0` never does. |
| `KPIVIA_AUDIT_RETENTION_DAYS`          | `365`   | Delete events older than this. `0` keeps them forever; the minimum is 30.                             |

The server applies both hourly. Pseudonymisation deletes rows of `audit_event_personal`; the chain stays valid because events commit to that data only through a salted digest. Deletion removes the oldest events as a contiguous prefix of the chain (an old event after a newer one waits until everything before it may go) through the `audit_prune` database function, which refuses cutoffs younger than 30 days and stores a checkpoint (the last removed event's sequence number and hash) in `audit_checkpoints`. Verification then starts from the latest checkpoint. The application role can call `audit_prune` but cannot delete events or write checkpoints itself. Both steps are recorded as `audit.pseudonymise` and `audit.prune` events.

Exported copies in your SIEM are not affected; apply the same retention there.

## Verifying

```sh
KPIVIA_DATABASE_URL=postgres://... kpivia audit verify        # human-readable
KPIVIA_DATABASE_URL=postgres://... kpivia audit verify -json  # for monitoring
```

The command reads the whole log in one consistent snapshot, exits with status 0 if the chain is intact and 1 if it found problems, and lists the first 100 problems with their sequence numbers. It only reads, so it can run with a read-only role. Run it on a schedule (for example daily from cron or a Kubernetes CronJob) and alert on a non-zero exit.

## Reading the log in Kpivia

Users with the `audit.read` permission (the Admin and Auditor roles) can page through events with `GET /api/v1/audit/events`, filtered by action (exact, or a prefix such as `auth.`), actor, target, outcome and time range, and run the chain check with `GET /api/v1/audit/verification`. Responses use the same JSON form as the SIEM export below.

## Exporting to a SIEM

Kpivia forwards audit events to any combination of three sinks. All are off by default; nothing leaves the host until you configure one.

| Variable                             | Default | Meaning                                                                                                                                                                                                                                                              |
| ------------------------------------ | ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_AUDIT_EXPORT_WEBHOOK_URL`    | (unset) | HTTPS URL that receives batches as `POST` with JSON body `{"events": [...]}`. Plain HTTP is accepted only for loopback addresses. Redirects are not followed.                                                                                                        |
| `KPIVIA_AUDIT_EXPORT_WEBHOOK_SECRET` | (unset) | Required with the URL, at least 32 characters. Each request carries `Kpivia-Signature: t=<unix seconds>,v1=<hex HMAC-SHA256(secret, t + "." + body)>`; verify it in constant time and reject old timestamps.                                                         |
| `KPIVIA_AUDIT_EXPORT_SYSLOG_ADDR`    | (unset) | `tcp+tls://host:6514` (RFC 5425, recommended), `tcp://host:601` or `udp://host:514`. Messages are RFC 5424, facility authpriv, severity notice (success) or warning (failure, denied), MSGID the action, and the event JSON as MSG.                                  |
| `KPIVIA_AUDIT_EXPORT_OTLP`           | `false` | Send events as OpenTelemetry log records to the collector configured by `OTEL_EXPORTER_OTLP_{LOGS_}ENDPOINT`, `_PROTOCOL`, `_HEADERS` and so on. The body is the event JSON; attributes `kpivia.audit.*` carry the sequence number, action, outcome, actor and hash. |
| `KPIVIA_AUDIT_EXPORT_PERSONAL`       | `true`  | Include actor names, client IPs and user agents. SIEM correlation usually needs them; set `false` to export pseudonymous events only.                                                                                                                                |
| `KPIVIA_AUDIT_EXPORT_INTERVAL`       | `5s`    | How often exporters look for new events.                                                                                                                                                                                                                             |

Delivery is ordered and at least once: each sink has a cursor in the database (`audit_export_cursors`), advanced only after the sink accepted a batch, with exponential backoff up to five minutes on failure. With several replicas, one at a time exports to each sink. A newly configured sink starts with the first event in the log, so the SIEM receives the full history. Receivers should deduplicate on `seq` or `id`.

Each exported event looks like this:

```json
{
  "seq": 42,
  "id": "0193e0b2-…",
  "occurredAt": "2026-12-15T20:00:00.123456Z",
  "actor": { "type": "user", "id": "0193…", "name": "ada@example.com" },
  "action": "role.assign",
  "target": { "type": "group", "id": "0193…" },
  "outcome": "success",
  "requestId": "…",
  "traceId": "…",
  "details": { "role": "editor" },
  "client": { "ip": "192.0.2.1", "userAgent": "…" },
  "personalDigest": "…",
  "prevHash": "…",
  "hash": "…"
}
```

For a one-off export or an archive, write JSON Lines to standard output:

```sh
kpivia audit export > audit.jsonl                    # everything
kpivia audit export -after 1000 -to 2000             # a range of sequence numbers
kpivia audit export -personal=false > pseudonymous.jsonl
```

## Recording events from code

Modules depend on the `audit.Recorder` interface, which the composition root (`internal/app`) provides: an `audit.Store` on the metadata database, or `audit.Nop` without one. To record an event atomically with the change it describes, call `Store.RecordTx` inside the same transaction. Never put secrets, tokens, query parameters or personal data in `Details`.
