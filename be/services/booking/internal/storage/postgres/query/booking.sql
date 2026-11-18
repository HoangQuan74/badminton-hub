-- name: InsertBooking :exec
INSERT INTO booking.bookings (
    id, organization_id, venue_id, court_id, customer_id, source, status, timezone, local_date,
    start_minute, end_minute, starts_at, ends_at, hold_expires_at, base_amount_vnd, total_amount_vnd,
    pricing_snapshot, cancellation_policy_code, created_by, platform_fee_vnd, venue_receivable_vnd, commission_snapshot
) VALUES (
    sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(venue_id), sqlc.arg(court_id), sqlc.narg(customer_id), sqlc.arg(source), sqlc.arg(status),
    sqlc.arg(timezone), sqlc.arg(local_date), sqlc.arg(start_minute), sqlc.arg(end_minute), sqlc.arg(starts_at), sqlc.arg(ends_at),
    sqlc.narg(hold_expires_at), sqlc.arg(base_amount_vnd), sqlc.arg(total_amount_vnd), sqlc.arg(pricing_snapshot),
    sqlc.arg(cancellation_policy_code), sqlc.arg(created_by), sqlc.arg(platform_fee_vnd), sqlc.arg(venue_receivable_vnd),
    sqlc.narg(commission_snapshot)
);

-- name: InsertBookingTransition :exec
INSERT INTO booking.booking_transitions (id, booking_id, from_status, to_status, actor_type, actor_id, reason)
VALUES (sqlc.arg(id), sqlc.arg(booking_id), sqlc.narg(from_status), sqlc.arg(to_status), sqlc.arg(actor_type), sqlc.narg(actor_id), sqlc.arg(reason));

-- name: GetBooking :one
SELECT id, organization_id, venue_id, court_id, customer_id, source, status, timezone, local_date, start_minute, end_minute,
       starts_at, ends_at, hold_expires_at, total_amount_vnd, pricing_snapshot, cancellation_policy_code, created_at,
       platform_fee_vnd, venue_receivable_vnd, commission_snapshot
FROM booking.bookings WHERE id = $1;

-- name: ListCustomerBookings :many
-- Keyset pagination on (created_at, id) descending.
SELECT id, organization_id, venue_id, court_id, customer_id, source, status, timezone, local_date, start_minute, end_minute,
       starts_at, ends_at, hold_expires_at, total_amount_vnd, pricing_snapshot, cancellation_policy_code, created_at,
       platform_fee_vnd, venue_receivable_vnd, commission_snapshot
FROM booking.bookings
WHERE customer_id = sqlc.arg(customer_id)
  AND (sqlc.narg(before_created_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(before_created_at)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ExpireOverdueHoldsForCourt :many
-- Lazy expiry under the court lock so a stale hold (or a review nobody
-- decided before the start time) never blocks a new one.
UPDATE booking.bookings AS b SET status = 'EXPIRED', hold_expires_at = NULL, updated_at = NOW()
FROM (
    SELECT pending.id, pending.status FROM booking.bookings AS pending
    WHERE pending.court_id = sqlc.arg(court_id) AND pending.status IN ('PENDING_PAYMENT', 'PAYMENT_REVIEW') AND pending.hold_expires_at <= NOW()
    FOR UPDATE
) AS previous
WHERE b.id = previous.id
RETURNING b.id, previous.status AS from_status;

-- name: ExpireOverdueHolds :many
-- Cron batch; SKIP LOCKED lets lazy expiry and other runners proceed.
UPDATE booking.bookings AS b SET status = 'EXPIRED', hold_expires_at = NULL, updated_at = NOW()
FROM (
    SELECT pending.id, pending.status FROM booking.bookings AS pending
    WHERE pending.status IN ('PENDING_PAYMENT', 'PAYMENT_REVIEW') AND pending.hold_expires_at <= NOW()
    ORDER BY pending.hold_expires_at
    LIMIT sqlc.arg(row_limit)
    FOR UPDATE SKIP LOCKED
) AS previous
WHERE b.id = previous.id
RETURNING b.id, previous.status AS from_status;

-- name: LockBooking :one
SELECT id, organization_id, venue_id, court_id, customer_id, source, status, timezone, local_date, start_minute, end_minute,
       starts_at, ends_at, hold_expires_at, total_amount_vnd, pricing_snapshot, cancellation_policy_code, created_at,
       platform_fee_vnd, venue_receivable_vnd, commission_snapshot
FROM booking.bookings WHERE id = $1
FOR UPDATE;

-- name: UpdateBookingStatus :exec
UPDATE booking.bookings SET status = sqlc.arg(status), hold_expires_at = sqlc.narg(hold_expires_at), updated_at = NOW()
WHERE id = sqlc.arg(id);

-- name: InsertBookingOutboxEvent :exec
INSERT INTO booking.outbox_events (id, event_type, topic, message_key, aggregate_id, organization_id, payload, occurred_at)
VALUES (sqlc.arg(id), sqlc.arg(event_type), sqlc.arg(topic), sqlc.arg(message_key), sqlc.arg(aggregate_id), sqlc.narg(organization_id), sqlc.arg(payload), sqlc.arg(occurred_at));

-- name: DeactivateOccupancies :exec
UPDATE booking.court_occupancies SET active = FALSE WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND active;

-- name: TryJobLock :one
SELECT pg_try_advisory_xact_lock(hashtextextended(sqlc.arg(job)::text, 0));

-- name: ListActiveOccupanciesForVenues :many
-- Overdue holds are ignored so availability is correct even before expiry runs.
SELECT o.venue_id, o.court_id, lower(o.period)::timestamptz AS starts_at, upper(o.period)::timestamptz AS ends_at
FROM booking.court_occupancies AS o
LEFT JOIN booking.bookings AS b ON b.id = o.id
WHERE o.venue_id = ANY(sqlc.arg(venue_ids)::uuid[]) AND o.active
  AND o.period && tstzrange(sqlc.arg(from_at)::timestamptz, sqlc.arg(to_at)::timestamptz, '[)')
  AND NOT (b.status IS NOT NULL AND b.status IN ('PENDING_PAYMENT', 'PAYMENT_REVIEW') AND b.hold_expires_at <= NOW());
