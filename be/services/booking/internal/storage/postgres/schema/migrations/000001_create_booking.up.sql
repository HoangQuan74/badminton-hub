-- Booking owns the court timeline. Blocks now, and bookings later, occupy a
-- court through court_occupancies so one exclusion constraint prevents every
-- overlap. btree_gist may need to be created by a privileged role first.
CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE SCHEMA IF NOT EXISTS booking;

CREATE TABLE booking.court_occupancies (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    venue_id UUID NOT NULL,
    court_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('BLOCK', 'BOOKING')),
    period TSTZRANGE NOT NULL CHECK (NOT isempty(period) AND lower_inc(period) AND NOT upper_inc(period)
        AND NOT lower_inf(period) AND NOT upper_inf(period)),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT court_occupancies_no_overlap EXCLUDE USING gist (court_id WITH =, period WITH &&) WHERE (active)
);

CREATE INDEX court_occupancies_venue_period_idx ON booking.court_occupancies USING gist (venue_id, period);

CREATE TABLE booking.court_blocks (
    id UUID PRIMARY KEY REFERENCES booking.court_occupancies(id),
    reason TEXT NOT NULL CHECK (reason IN ('MAINTENANCE', 'PRIVATE_USE', 'OTHER')),
    note TEXT NOT NULL DEFAULT '',
    timezone TEXT NOT NULL,
    local_date DATE NOT NULL,
    start_minute SMALLINT NOT NULL CHECK (start_minute BETWEEN 0 AND 1425 AND start_minute % 15 = 0),
    end_minute SMALLINT NOT NULL CHECK (end_minute BETWEEN 15 AND 1440 AND end_minute % 15 = 0),
    created_by UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    released_by UUID,
    released_at TIMESTAMPTZ,
    CHECK (start_minute < end_minute),
    CHECK ((released_by IS NULL) = (released_at IS NULL))
);

CREATE INDEX court_blocks_local_date_idx ON booking.court_blocks (local_date);

-- Command idempotency scoped by actor and operation. The request hash detects
-- a reused key with a different body.
CREATE TABLE booking.idempotency_keys (
    actor_id UUID NOT NULL,
    operation TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    resource_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (actor_id, operation, idempotency_key)
);
