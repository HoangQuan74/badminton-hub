-- Holds and bookings occupy the court through court_occupancies (kind BOOKING),
-- so the same exclusion constraint prevents overlaps with blocks and bookings.
CREATE TABLE booking.bookings (
    id UUID PRIMARY KEY REFERENCES booking.court_occupancies(id),
    organization_id UUID NOT NULL,
    venue_id UUID NOT NULL,
    court_id UUID NOT NULL,
    customer_id UUID,
    source TEXT NOT NULL CHECK (source IN ('ONLINE', 'WALK_IN')),
    status TEXT NOT NULL CHECK (status IN ('PENDING_PAYMENT', 'CONFIRMED', 'PAYMENT_FAILED', 'EXPIRED', 'CHECKED_IN', 'COMPLETED', 'CANCELLED')),
    timezone TEXT NOT NULL,
    local_date DATE NOT NULL,
    start_minute SMALLINT NOT NULL CHECK (start_minute BETWEEN 0 AND 1425 AND start_minute % 15 = 0),
    end_minute SMALLINT NOT NULL CHECK (end_minute BETWEEN 15 AND 1440 AND end_minute % 15 = 0),
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    hold_expires_at TIMESTAMPTZ,
    base_amount_vnd BIGINT NOT NULL CHECK (base_amount_vnd >= 0),
    discount_amount_vnd BIGINT NOT NULL DEFAULT 0 CHECK (discount_amount_vnd >= 0),
    platform_fee_vnd BIGINT NOT NULL DEFAULT 0 CHECK (platform_fee_vnd >= 0),
    venue_receivable_vnd BIGINT NOT NULL DEFAULT 0 CHECK (venue_receivable_vnd >= 0),
    total_amount_vnd BIGINT NOT NULL CHECK (total_amount_vnd >= 0),
    pricing_snapshot JSONB NOT NULL,
    cancellation_policy_code TEXT NOT NULL,
    created_by UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (start_minute < end_minute AND starts_at < ends_at),
    CHECK ((status = 'PENDING_PAYMENT') = (hold_expires_at IS NOT NULL)),
    CHECK (source <> 'ONLINE' OR customer_id IS NOT NULL)
);

CREATE INDEX bookings_customer_created_idx ON booking.bookings (customer_id, created_at DESC, id DESC);
CREATE INDEX bookings_pending_expiry_idx ON booking.bookings (hold_expires_at) WHERE status = 'PENDING_PAYMENT';

-- Every state change is audited; from_status is NULL on creation.
CREATE TABLE booking.booking_transitions (
    id UUID PRIMARY KEY,
    booking_id UUID NOT NULL REFERENCES booking.bookings(id),
    from_status TEXT,
    to_status TEXT NOT NULL,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('CUSTOMER', 'STAFF', 'SYSTEM', 'PAYMENT')),
    actor_id UUID,
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX booking_transitions_booking_idx ON booking.booking_transitions (booking_id, created_at);
