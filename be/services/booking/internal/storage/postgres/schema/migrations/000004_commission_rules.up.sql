-- Platform commission rules. A hold resolves the most specific rule
-- (VENUE > ORGANIZATION > PLATFORM) and snapshots it on the booking.
CREATE TABLE booking.commission_rules (
    id UUID PRIMARY KEY,
    scope TEXT NOT NULL CHECK (scope IN ('PLATFORM', 'ORGANIZATION', 'VENUE')),
    organization_id UUID,
    venue_id UUID,
    rate_bps INTEGER NOT NULL CHECK (rate_bps BETWEEN 0 AND 10000),
    fixed_fee_vnd BIGINT NOT NULL DEFAULT 0 CHECK (fixed_fee_vnd >= 0),
    min_fee_vnd BIGINT NOT NULL DEFAULT 0 CHECK (min_fee_vnd >= 0),
    max_fee_vnd BIGINT CHECK (max_fee_vnd >= 0),
    note TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    created_by UUID,
    updated_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT commission_rules_target_check CHECK (
        (scope = 'PLATFORM' AND organization_id IS NULL AND venue_id IS NULL)
        OR (scope = 'ORGANIZATION' AND organization_id IS NOT NULL AND venue_id IS NULL)
        OR (scope = 'VENUE' AND venue_id IS NOT NULL AND organization_id IS NULL)
    ),
    CONSTRAINT commission_rules_fee_bounds_check CHECK (max_fee_vnd IS NULL OR max_fee_vnd >= min_fee_vnd)
);

-- One rule per target.
CREATE UNIQUE INDEX commission_rules_platform_idx ON booking.commission_rules (scope) WHERE scope = 'PLATFORM';
CREATE UNIQUE INDEX commission_rules_organization_idx ON booking.commission_rules (organization_id) WHERE scope = 'ORGANIZATION';
CREATE UNIQUE INDEX commission_rules_venue_idx ON booking.commission_rules (venue_id) WHERE scope = 'VENUE';

-- Every version of every rule, including deletions, for audit and disputes.
CREATE TABLE booking.commission_rule_changes (
    id UUID PRIMARY KEY,
    rule_id UUID NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('UPSERT', 'DELETE')),
    version INTEGER NOT NULL,
    rule JSONB NOT NULL,
    actor_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX commission_rule_changes_rule_idx ON booking.commission_rule_changes (rule_id, created_at);

-- Starting platform rate from docs/02-business-model.md; admins change it.
INSERT INTO booking.commission_rules (id, scope, rate_bps, note)
VALUES ('00000000-0000-0000-0000-00000000c0de', 'PLATFORM', 500, 'Initial platform rate');

-- Rule applied to the booking; NULL on bookings created before commissions.
ALTER TABLE booking.bookings ADD COLUMN commission_snapshot JSONB;

-- Older bookings carried no commission: the venue receives the full amount.
UPDATE booking.bookings SET venue_receivable_vnd = total_amount_vnd - platform_fee_vnd
WHERE commission_snapshot IS NULL AND venue_receivable_vnd = 0;
