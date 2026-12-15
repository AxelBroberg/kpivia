-- name: LockChainHead :one
-- Locks the chain head until the transaction ends; serialises appends.
SELECT seq, hash
FROM audit_chain_head
WHERE singleton
FOR UPDATE;

-- name: GetChainHead :one
SELECT seq, hash
FROM audit_chain_head
WHERE singleton;

-- name: AdvanceChainHead :exec
UPDATE audit_chain_head
SET seq = @seq, hash = @hash, updated_at = now()
WHERE singleton;

-- name: InsertEvent :exec
INSERT INTO audit_events (
    seq, id, occurred_at, actor_type, actor_id, action, target_type, target_id,
    outcome, request_id, trace_id, details, personal_digest, prev_hash, hash
) VALUES (
    @seq, @id, @occurred_at, @actor_type, @actor_id, @action, @target_type, @target_id,
    @outcome, @request_id, @trace_id, @details, @personal_digest, @prev_hash, @hash
);

-- name: InsertPersonal :exec
INSERT INTO audit_event_personal (seq, salt, actor_name, client_ip, user_agent)
VALUES (@seq, @salt, @actor_name, @client_ip, @user_agent);

-- name: EnsureExportCursor :exec
INSERT INTO audit_export_cursors (sink) VALUES (@sink)
ON CONFLICT (sink) DO NOTHING;

-- name: LockExportCursor :one
-- Skips the row if another replica is exporting to this sink right now.
SELECT seq FROM audit_export_cursors
WHERE sink = @sink
FOR UPDATE SKIP LOCKED;

-- name: AdvanceExportCursor :exec
UPDATE audit_export_cursors SET seq = @seq, updated_at = now()
WHERE sink = @sink;

-- name: ListEventsAfter :many
-- Events after a sequence number, with personal data where it still exists.
SELECT e.seq, e.id, e.occurred_at, e.actor_type, e.actor_id, e.action,
       e.target_type, e.target_id, e.outcome, e.request_id, e.trace_id,
       e.details, e.personal_digest, e.prev_hash, e.hash,
       p.actor_name, p.client_ip, p.user_agent
FROM audit_events e
LEFT JOIN audit_event_personal p ON p.seq = e.seq
WHERE e.seq > @after_seq AND (@to_seq::bigint = 0 OR e.seq <= @to_seq::bigint)
ORDER BY e.seq
LIMIT @max_events;

-- name: LatestCheckpoint :one
SELECT seq, hash FROM audit_checkpoints ORDER BY seq DESC LIMIT 1;

-- name: Prune :one
SELECT audit_prune(@cutoff::timestamptz)::bigint AS removed;

-- name: Pseudonymise :execrows
-- Removes personal data of events that occurred before the cutoff.
DELETE FROM audit_event_personal p
USING audit_events e
WHERE e.seq = p.seq AND e.occurred_at < @cutoff::timestamptz;
