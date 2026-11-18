DROP TRIGGER IF EXISTS venues_enqueue_upserted ON identity.venues;
DROP TRIGGER IF EXISTS venues_bump_version ON identity.venues;
DROP FUNCTION IF EXISTS identity.enqueue_venue_upserted();
DROP FUNCTION IF EXISTS identity.bump_venue_version();
DROP TABLE IF EXISTS identity.outbox_events;
ALTER TABLE identity.venues DROP COLUMN IF EXISTS version;
