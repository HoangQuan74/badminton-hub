-- The domain verifies venue scope from authenticated claims before these queries.

-- name: UpsertVenueProjection :execrows
-- Last-write-wins by Identity venue version; duplicates and stale events are no-ops.
INSERT INTO catalog.venue_schedules (venue_id, organization_id, timezone, venue_status, venue_version)
VALUES (sqlc.arg(venue_id), sqlc.arg(organization_id), sqlc.arg(timezone), sqlc.arg(venue_status), sqlc.arg(venue_version))
ON CONFLICT (venue_id) DO UPDATE SET
    organization_id = EXCLUDED.organization_id,
    timezone = EXCLUDED.timezone,
    venue_status = EXCLUDED.venue_status,
    venue_version = EXCLUDED.venue_version,
    synced_at = NOW()
WHERE catalog.venue_schedules.venue_version < EXCLUDED.venue_version;

-- name: GetVenueSchedule :one
SELECT venue_id, organization_id, timezone, venue_status, venue_version, hours_version, pricing_version
FROM catalog.venue_schedules WHERE venue_id = $1;

-- name: GetVenueScheduleForUpdate :one
SELECT venue_id, organization_id, timezone, venue_status, venue_version, hours_version, pricing_version
FROM catalog.venue_schedules WHERE venue_id = $1 FOR UPDATE;

-- name: ListOperatingHours :many
SELECT day_of_week, opens_minute, closes_minute
FROM catalog.operating_hours WHERE venue_id = $1 ORDER BY day_of_week;

-- name: DeleteOperatingHours :exec
DELETE FROM catalog.operating_hours WHERE venue_id = $1;

-- name: InsertOperatingHour :exec
INSERT INTO catalog.operating_hours (venue_id, day_of_week, opens_minute, closes_minute)
VALUES (sqlc.arg(venue_id), sqlc.arg(day_of_week), sqlc.arg(opens_minute), sqlc.arg(closes_minute));

-- name: BumpHoursVersion :execrows
UPDATE catalog.venue_schedules
SET hours_version = hours_version + 1, schedule_updated_by = sqlc.arg(actor_id), updated_at = NOW()
WHERE venue_id = sqlc.arg(venue_id) AND organization_id = sqlc.arg(organization_id)
  AND hours_version = sqlc.arg(expected_version);

-- name: ListScheduleExceptions :many
SELECT id, venue_id, local_date, is_closed, opens_minute, closes_minute, reason, created_at
FROM catalog.operating_hour_exceptions
WHERE venue_id = sqlc.arg(venue_id) AND local_date >= sqlc.arg(from_date)
ORDER BY local_date;

-- name: GetScheduleExceptionForDate :one
SELECT id, venue_id, local_date, is_closed, opens_minute, closes_minute, reason, created_at
FROM catalog.operating_hour_exceptions WHERE venue_id = sqlc.arg(venue_id) AND local_date = sqlc.arg(local_date);

-- name: GetScheduleException :one
SELECT id, venue_id, local_date, is_closed, opens_minute, closes_minute, reason, created_at
FROM catalog.operating_hour_exceptions WHERE id = $1;

-- name: CreateScheduleException :one
INSERT INTO catalog.operating_hour_exceptions (id, venue_id, local_date, is_closed, opens_minute, closes_minute, reason, created_by)
VALUES (sqlc.arg(id), sqlc.arg(venue_id), sqlc.arg(local_date), sqlc.arg(is_closed), sqlc.narg(opens_minute), sqlc.narg(closes_minute), sqlc.arg(reason), sqlc.arg(created_by))
RETURNING id, venue_id, local_date, is_closed, opens_minute, closes_minute, reason, created_at;

-- name: DeleteScheduleException :execrows
DELETE FROM catalog.operating_hour_exceptions WHERE id = sqlc.arg(id) AND venue_id = sqlc.arg(venue_id);

-- name: ListPricingRules :many
SELECT id, court_id, day_type, start_minute, end_minute, price_per_hour_vnd, priority
FROM catalog.pricing_rules WHERE venue_id = $1
ORDER BY day_type, start_minute, priority DESC, id;

-- name: DeletePricingRules :exec
DELETE FROM catalog.pricing_rules WHERE venue_id = $1;

-- name: InsertPricingRule :exec
INSERT INTO catalog.pricing_rules (id, venue_id, organization_id, court_id, day_type, start_minute, end_minute, price_per_hour_vnd, priority)
VALUES (sqlc.arg(id), sqlc.arg(venue_id), sqlc.arg(organization_id), sqlc.narg(court_id), sqlc.arg(day_type), sqlc.arg(start_minute), sqlc.arg(end_minute), sqlc.arg(price_per_hour_vnd), sqlc.arg(priority));

-- name: BumpPricingVersion :execrows
UPDATE catalog.venue_schedules
SET pricing_version = pricing_version + 1, schedule_updated_by = sqlc.arg(actor_id), updated_at = NOW()
WHERE venue_id = sqlc.arg(venue_id) AND organization_id = sqlc.arg(organization_id)
  AND pricing_version = sqlc.arg(expected_version);
