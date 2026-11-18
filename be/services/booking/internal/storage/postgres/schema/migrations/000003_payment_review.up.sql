-- Manual bank transfers (MVP section 5): after the customer submits transfer
-- evidence the booking waits in PAYMENT_REVIEW. The court stays held until the
-- venue decides or the booking start time (hold_expires_at = starts_at).
ALTER TABLE booking.bookings DROP CONSTRAINT bookings_status_check;
ALTER TABLE booking.bookings ADD CONSTRAINT bookings_status_check CHECK (status IN (
    'PENDING_PAYMENT', 'PAYMENT_REVIEW', 'CONFIRMED', 'PAYMENT_FAILED', 'EXPIRED', 'CHECKED_IN', 'COMPLETED', 'CANCELLED'));
ALTER TABLE booking.bookings DROP CONSTRAINT bookings_check1;
ALTER TABLE booking.bookings ADD CONSTRAINT bookings_hold_expiry_check
    CHECK ((status IN ('PENDING_PAYMENT', 'PAYMENT_REVIEW')) = (hold_expires_at IS NOT NULL));

DROP INDEX booking.bookings_pending_expiry_idx;
CREATE INDEX bookings_pending_expiry_idx ON booking.bookings (hold_expires_at)
    WHERE status IN ('PENDING_PAYMENT', 'PAYMENT_REVIEW');

-- Booking integration events, written in the same transaction as the change
-- and relayed to Kafka (topic booking.events) by the Booking process.
CREATE TABLE booking.outbox_events (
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

CREATE INDEX booking_outbox_unpublished_idx
    ON booking.outbox_events (occurred_at, id) WHERE published_at IS NULL;
