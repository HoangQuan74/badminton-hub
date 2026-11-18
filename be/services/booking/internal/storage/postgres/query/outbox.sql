-- name: ClaimBookingOutboxEvents :many
SELECT id, topic, message_key, event_type, payload, attempts
FROM booking.outbox_events
WHERE published_at IS NULL
ORDER BY occurred_at, id
LIMIT sqlc.arg(batch_size)
FOR UPDATE SKIP LOCKED;

-- name: MarkBookingOutboxEventsPublished :exec
UPDATE booking.outbox_events SET published_at = NOW(), last_error = NULL
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: MarkBookingOutboxEventsFailed :exec
UPDATE booking.outbox_events SET attempts = attempts + 1, last_error = sqlc.arg(last_error)
WHERE id = ANY(sqlc.arg(ids)::uuid[]);
