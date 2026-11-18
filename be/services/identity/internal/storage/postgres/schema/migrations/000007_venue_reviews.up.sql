-- Venue publication: owner submits a DRAFT venue (PENDING_APPROVAL); a
-- platform admin publishes it or returns it to DRAFT. Reviews are audited.
CREATE TABLE identity.venue_reviews (
    id UUID PRIMARY KEY,
    venue_id UUID NOT NULL REFERENCES identity.venues(id),
    actor_id UUID NOT NULL,
    from_status TEXT NOT NULL,
    to_status TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX identity_venue_reviews_venue_idx ON identity.venue_reviews (venue_id, created_at);
CREATE INDEX identity_venues_status_idx ON identity.venues (status);
