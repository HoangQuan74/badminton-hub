-- name: ResolveCommissionRule :one
-- Most specific rule for the venue: VENUE, then ORGANIZATION, then PLATFORM.
SELECT id, scope, organization_id, venue_id, rate_bps, fixed_fee_vnd, min_fee_vnd, max_fee_vnd, note, version, updated_by, updated_at
FROM booking.commission_rules AS rule
WHERE (rule.scope = 'VENUE' AND rule.venue_id = sqlc.narg(venue_id)::uuid)
   OR (rule.scope = 'ORGANIZATION' AND rule.organization_id = sqlc.narg(organization_id)::uuid)
   OR rule.scope = 'PLATFORM'
ORDER BY CASE rule.scope WHEN 'VENUE' THEN 0 WHEN 'ORGANIZATION' THEN 1 ELSE 2 END
LIMIT 1;

-- name: ListCommissionRules :many
SELECT id, scope, organization_id, venue_id, rate_bps, fixed_fee_vnd, min_fee_vnd, max_fee_vnd, note, version, updated_by, updated_at
FROM booking.commission_rules
ORDER BY CASE scope WHEN 'PLATFORM' THEN 0 WHEN 'ORGANIZATION' THEN 1 ELSE 2 END, updated_at DESC, id;

-- name: LockCommissionRuleByTarget :one
SELECT id, scope, organization_id, venue_id, rate_bps, fixed_fee_vnd, min_fee_vnd, max_fee_vnd, note, version, updated_by, updated_at
FROM booking.commission_rules AS rule
WHERE rule.scope = sqlc.arg(scope)
  AND rule.organization_id IS NOT DISTINCT FROM sqlc.narg(organization_id)::uuid
  AND rule.venue_id IS NOT DISTINCT FROM sqlc.narg(venue_id)::uuid
FOR UPDATE;

-- name: LockCommissionRule :one
SELECT id, scope, organization_id, venue_id, rate_bps, fixed_fee_vnd, min_fee_vnd, max_fee_vnd, note, version, updated_by, updated_at
FROM booking.commission_rules WHERE id = $1
FOR UPDATE;

-- name: InsertCommissionRule :one
INSERT INTO booking.commission_rules (
    id, scope, organization_id, venue_id, rate_bps, fixed_fee_vnd, min_fee_vnd, max_fee_vnd, note, created_by, updated_by
) VALUES (
    sqlc.arg(id), sqlc.arg(scope), sqlc.narg(organization_id), sqlc.narg(venue_id), sqlc.arg(rate_bps), sqlc.arg(fixed_fee_vnd),
    sqlc.arg(min_fee_vnd), sqlc.narg(max_fee_vnd), sqlc.arg(note), sqlc.narg(actor_id), sqlc.narg(actor_id)
)
RETURNING id, scope, organization_id, venue_id, rate_bps, fixed_fee_vnd, min_fee_vnd, max_fee_vnd, note, version, updated_by, updated_at;

-- name: UpdateCommissionRule :one
UPDATE booking.commission_rules
SET rate_bps = sqlc.arg(rate_bps), fixed_fee_vnd = sqlc.arg(fixed_fee_vnd), min_fee_vnd = sqlc.arg(min_fee_vnd),
    max_fee_vnd = sqlc.narg(max_fee_vnd), note = sqlc.arg(note), version = version + 1,
    updated_by = sqlc.narg(actor_id), updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING id, scope, organization_id, venue_id, rate_bps, fixed_fee_vnd, min_fee_vnd, max_fee_vnd, note, version, updated_by, updated_at;

-- name: DeleteCommissionRule :exec
DELETE FROM booking.commission_rules WHERE id = $1;

-- name: InsertCommissionRuleChange :exec
INSERT INTO booking.commission_rule_changes (id, rule_id, action, version, rule, actor_id)
VALUES (sqlc.arg(id), sqlc.arg(rule_id), sqlc.arg(action), sqlc.arg(version), sqlc.arg(rule), sqlc.narg(actor_id));
