-- The domain authorizes the venue scope before these queries run.

-- name: ClaimIdempotencyKey :execrows
INSERT INTO booking.idempotency_keys (actor_id, operation, idempotency_key, request_hash)
VALUES (sqlc.arg(actor_id), sqlc.arg(operation), sqlc.arg(idempotency_key), sqlc.arg(request_hash))
ON CONFLICT DO NOTHING;

-- name: GetIdempotencyKey :one
SELECT request_hash, resource_id FROM booking.idempotency_keys
WHERE actor_id = sqlc.arg(actor_id) AND operation = sqlc.arg(operation) AND idempotency_key = sqlc.arg(idempotency_key);

-- name: SetIdempotencyResource :exec
UPDATE booking.idempotency_keys SET resource_id = sqlc.arg(resource_id)
WHERE actor_id = sqlc.arg(actor_id) AND operation = sqlc.arg(operation) AND idempotency_key = sqlc.arg(idempotency_key);

-- name: LockCourtTimeline :exec
-- Serializes writers per court so concurrent conflicting inserts report an
-- exclusion violation instead of deadlocking; the constraint stays authoritative.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(court_id)::uuid::text, 0));

-- name: InsertCourtOccupancy :exec
INSERT INTO booking.court_occupancies (id, organization_id, venue_id, court_id, kind, period)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(venue_id), sqlc.arg(court_id), sqlc.arg(kind),
        tstzrange(sqlc.arg(starts_at)::timestamptz, sqlc.arg(ends_at)::timestamptz, '[)'));

-- name: InsertCourtBlock :exec
INSERT INTO booking.court_blocks (id, reason, note, timezone, local_date, start_minute, end_minute, created_by)
VALUES (sqlc.arg(id), sqlc.arg(reason), sqlc.arg(note), sqlc.arg(timezone), sqlc.arg(local_date), sqlc.arg(start_minute), sqlc.arg(end_minute), sqlc.arg(created_by));

-- name: GetCourtBlock :one
SELECT b.id, o.organization_id, o.venue_id, o.court_id,
       lower(o.period)::timestamptz AS starts_at, upper(o.period)::timestamptz AS ends_at, o.active,
       b.reason, b.note, b.timezone, b.local_date, b.start_minute, b.end_minute,
       b.created_by, b.created_at, b.released_by, b.released_at
FROM booking.court_blocks AS b JOIN booking.court_occupancies AS o ON o.id = b.id
WHERE b.id = $1;

-- name: ListCourtBlocksByVenueDate :many
SELECT b.id, o.organization_id, o.venue_id, o.court_id,
       lower(o.period)::timestamptz AS starts_at, upper(o.period)::timestamptz AS ends_at, o.active,
       b.reason, b.note, b.timezone, b.local_date, b.start_minute, b.end_minute,
       b.created_by, b.created_at, b.released_by, b.released_at
FROM booking.court_blocks AS b JOIN booking.court_occupancies AS o ON o.id = b.id
WHERE o.venue_id = sqlc.arg(venue_id) AND o.organization_id = sqlc.arg(organization_id) AND b.local_date = sqlc.arg(local_date)
ORDER BY o.court_id, lower(o.period), b.created_at;

-- name: DeactivateOccupancy :execrows
UPDATE booking.court_occupancies SET active = FALSE
WHERE id = sqlc.arg(id) AND organization_id = sqlc.arg(organization_id) AND active;

-- name: MarkCourtBlockReleased :exec
UPDATE booking.court_blocks SET released_by = sqlc.arg(released_by), released_at = NOW()
WHERE id = sqlc.arg(id) AND released_at IS NULL;

-- name: ListOverlappingOccupancies :many
SELECT kind, lower(period)::timestamptz AS starts_at, upper(period)::timestamptz AS ends_at
FROM booking.court_occupancies
WHERE court_id = sqlc.arg(court_id) AND active
  AND period && tstzrange(sqlc.arg(starts_at)::timestamptz, sqlc.arg(ends_at)::timestamptz, '[)')
ORDER BY lower(period);
