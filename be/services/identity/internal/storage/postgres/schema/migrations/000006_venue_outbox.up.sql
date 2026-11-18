-- Venue changes are published to other services through a transactional outbox.
-- A trigger writes the outbox row in the same transaction as every venue write,
-- including seeds and backfills, so no write path can skip the event.

ALTER TABLE identity.venues ADD COLUMN version BIGINT NOT NULL DEFAULT 1;

CREATE TABLE identity.outbox_events (
    id UUID PRIMARY KEY,
    event_type TEXT NOT NULL,
    topic TEXT NOT NULL,
    message_key TEXT NOT NULL,
    aggregate_id UUID NOT NULL,
    organization_id UUID,
    payload JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT
);

CREATE INDEX identity_outbox_unpublished_idx
    ON identity.outbox_events (occurred_at, id) WHERE published_at IS NULL;

CREATE FUNCTION identity.bump_venue_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.version := OLD.version + 1;
    RETURN NEW;
END $$;

CREATE FUNCTION identity.enqueue_venue_upserted() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    event_id UUID := gen_random_uuid();
BEGIN
    INSERT INTO identity.outbox_events (
        id, event_type, topic, message_key, aggregate_id, organization_id, payload
    ) VALUES (
        event_id,
        'identity.venue.upserted.v1',
        'identity.events',
        NEW.id::text,
        NEW.id,
        NEW.organization_id,
        jsonb_build_object(
            'event_id', event_id,
            'event_type', 'identity.venue.upserted.v1',
            'occurred_at', to_char(NOW() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
            'organization_id', NEW.organization_id,
            'aggregate_id', NEW.id,
            'correlation_id', COALESCE(NULLIF(current_setting('app.correlation_id', true), ''), event_id::text),
            'payload', jsonb_build_object(
                'venue_id', NEW.id,
                'organization_id', NEW.organization_id,
                'timezone', NEW.timezone,
                'status', NEW.status,
                'version', NEW.version
            )
        )
    );
    RETURN NULL;
END $$;

CREATE TRIGGER venues_bump_version
    BEFORE UPDATE ON identity.venues
    FOR EACH ROW EXECUTE FUNCTION identity.bump_venue_version();

CREATE TRIGGER venues_enqueue_upserted
    AFTER INSERT OR UPDATE ON identity.venues
    FOR EACH ROW EXECUTE FUNCTION identity.enqueue_venue_upserted();

-- Backfill: publish the current state of every existing venue once.
INSERT INTO identity.outbox_events (id, event_type, topic, message_key, aggregate_id, organization_id, payload)
SELECT e.event_id, 'identity.venue.upserted.v1', 'identity.events', v.id::text, v.id, v.organization_id,
       jsonb_build_object(
           'event_id', e.event_id,
           'event_type', 'identity.venue.upserted.v1',
           'occurred_at', to_char(NOW() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
           'organization_id', v.organization_id,
           'aggregate_id', v.id,
           'correlation_id', 'migration-000006',
           'payload', jsonb_build_object(
               'venue_id', v.id, 'organization_id', v.organization_id,
               'timezone', v.timezone, 'status', v.status, 'version', v.version
           )
       )
FROM identity.venues AS v
CROSS JOIN LATERAL (SELECT gen_random_uuid() AS event_id) AS e;
