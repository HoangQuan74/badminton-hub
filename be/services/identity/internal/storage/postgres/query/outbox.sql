-- name: ClaimIdentityOutboxEvents :many
SELECT id, topic, message_key, event_type, payload, attempts
FROM identity.outbox_events
WHERE published_at IS NULL
ORDER BY occurred_at, id
LIMIT sqlc.arg(batch_size)
FOR UPDATE SKIP LOCKED;

-- name: MarkIdentityOutboxEventsPublished :exec
UPDATE identity.outbox_events SET published_at = NOW(), last_error = NULL
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: MarkIdentityOutboxEventsFailed :exec
UPDATE identity.outbox_events SET attempts = attempts + 1, last_error = sqlc.arg(last_error)
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: GetIdentityOutboxBacklog :one
SELECT COUNT(*)::bigint AS pending,
       COALESCE(EXTRACT(EPOCH FROM NOW() - MIN(occurred_at)), 0)::double precision AS oldest_age_seconds
FROM identity.outbox_events
WHERE published_at IS NULL;
