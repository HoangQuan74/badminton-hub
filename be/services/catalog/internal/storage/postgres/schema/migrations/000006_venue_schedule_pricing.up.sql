-- Catalog owns operating hours, schedule exceptions and pricing rules.
-- venue_schedules also holds Catalog's projection of identity.venue.upserted.v1;
-- only the event consumer writes the projection columns.

CREATE TABLE catalog.venue_schedules (
    venue_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    timezone TEXT NOT NULL,
    venue_status TEXT NOT NULL,
    venue_version BIGINT NOT NULL CHECK (venue_version > 0),
    hours_version INTEGER NOT NULL DEFAULT 0,
    pricing_version INTEGER NOT NULL DEFAULT 0,
    schedule_updated_by UUID,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE catalog.operating_hours (
    venue_id UUID NOT NULL REFERENCES catalog.venue_schedules(venue_id),
    day_of_week SMALLINT NOT NULL CHECK (day_of_week BETWEEN 0 AND 6),
    opens_minute SMALLINT NOT NULL CHECK (opens_minute BETWEEN 0 AND 1425 AND opens_minute % 15 = 0),
    closes_minute SMALLINT NOT NULL CHECK (closes_minute BETWEEN 15 AND 1440 AND closes_minute % 15 = 0),
    CHECK (opens_minute < closes_minute),
    PRIMARY KEY (venue_id, day_of_week)
);

CREATE TABLE catalog.operating_hour_exceptions (
    id UUID PRIMARY KEY,
    venue_id UUID NOT NULL REFERENCES catalog.venue_schedules(venue_id),
    local_date DATE NOT NULL,
    is_closed BOOLEAN NOT NULL,
    opens_minute SMALLINT CHECK (opens_minute BETWEEN 0 AND 1425 AND opens_minute % 15 = 0),
    closes_minute SMALLINT CHECK (closes_minute BETWEEN 15 AND 1440 AND closes_minute % 15 = 0),
    reason TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (
        (is_closed AND opens_minute IS NULL AND closes_minute IS NULL)
        OR (NOT is_closed AND opens_minute IS NOT NULL AND closes_minute IS NOT NULL AND opens_minute < closes_minute)
    ),
    UNIQUE (venue_id, local_date)
);

CREATE TABLE catalog.pricing_rules (
    id UUID PRIMARY KEY,
    venue_id UUID NOT NULL REFERENCES catalog.venue_schedules(venue_id),
    organization_id UUID NOT NULL,
    court_id UUID,
    day_type TEXT NOT NULL CHECK (day_type IN ('WEEKDAY', 'WEEKEND')),
    start_minute SMALLINT NOT NULL CHECK (start_minute BETWEEN 0 AND 1425 AND start_minute % 15 = 0),
    end_minute SMALLINT NOT NULL CHECK (end_minute BETWEEN 15 AND 1440 AND end_minute % 15 = 0),
    price_per_hour_vnd BIGINT NOT NULL CHECK (price_per_hour_vnd > 0),
    priority SMALLINT NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (start_minute < end_minute)
);

CREATE INDEX pricing_rules_venue_idx ON catalog.pricing_rules (venue_id);
