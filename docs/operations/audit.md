# Audit log

Kpivia records security-relevant events (sign-ins, permission changes, data source and content changes, queries, exports, settings changes) in a tamper-evident audit log in the metadata database. The design is in [security-compliance.md §5](../security-compliance.md#5-audit-logging-and-monitoring); the code is in [`internal/audit`](../../internal/audit).

## What is stored

Each event has an ID (UUIDv7), a sequence number, the time it occurred (UTC), the actor (type and ID), an action such as `auth.login` or `role.grant`, a target (type and ID), an outcome (`success`, `failure` or `denied`), the request ID and trace ID, and a small JSON object of non-personal details.

Personal data (the actor's display name or email, the client IP address and the user agent) is stored separately in `audit_event_personal`. The client IP is the TCP peer address; behind a reverse proxy it is the proxy's address until trusted-proxy handling lands.

## Integrity

- **Hash chain.** Every event stores `hash = SHA-256(prev_hash || canonical event)`. Changing, inserting, deleting or reordering any event breaks the chain from that point. The chain head (last sequence number and hash) is kept in `audit_chain_head`, so removing events from the end is detected too.
- **Append-only table.** Triggers reject `UPDATE`, `DELETE` and `TRUNCATE` on `audit_events` for every role, and the migration revokes those privileges from every role except the one that ran it (see [database.md](database.md#roles-least-privilege)). Use a separate migration role in production so that the running server cannot drop the triggers.
- **Personal data.** Each event commits to its personal data with a salted SHA-256 digest. Personal rows can be deleted (pseudonymisation, GDPR Art. 17) without breaking the chain, but not changed.

A database superuser can still rewrite the whole chain consistently. To detect that, keep a copy of the chain head outside the database: note the head hash that `kpivia audit verify` prints, or export events to a SIEM (export lands next, see issue #15). A rewritten history no longer contains a head you recorded earlier.

## Verifying

```sh
KPIVIA_DATABASE_URL=postgres://... kpivia audit verify        # human-readable
KPIVIA_DATABASE_URL=postgres://... kpivia audit verify -json  # for monitoring
```

The command reads the whole log in one consistent snapshot, exits with status 0 if the chain is intact and 1 if it found problems, and lists the first 100 problems with their sequence numbers. It only reads, so it can run with a read-only role. Run it on a schedule (for example daily from cron or a Kubernetes CronJob) and alert on a non-zero exit.

## Recording events from code

Modules depend on the `audit.Recorder` interface, which the composition root (`internal/app`) provides: an `audit.Store` on the metadata database, or `audit.Nop` without one. To record an event atomically with the change it describes, call `Store.RecordTx` inside the same transaction. Never put secrets, tokens, query parameters or personal data in `Details`.
