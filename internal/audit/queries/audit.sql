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
