-- Reverts only when no booking uses PAYMENT_REVIEW; otherwise the constraint
-- re-creation fails and the rollback stops.
DROP TABLE booking.outbox_events;

DROP INDEX booking.bookings_pending_expiry_idx;
CREATE INDEX bookings_pending_expiry_idx ON booking.bookings (hold_expires_at) WHERE status = 'PENDING_PAYMENT';

ALTER TABLE booking.bookings DROP CONSTRAINT bookings_hold_expiry_check;
ALTER TABLE booking.bookings ADD CONSTRAINT bookings_check1
    CHECK ((status = 'PENDING_PAYMENT') = (hold_expires_at IS NOT NULL));
ALTER TABLE booking.bookings DROP CONSTRAINT bookings_status_check;
ALTER TABLE booking.bookings ADD CONSTRAINT bookings_status_check CHECK (status IN (
    'PENDING_PAYMENT', 'CONFIRMED', 'PAYMENT_FAILED', 'EXPIRED', 'CHECKED_IN', 'COMPLETED', 'CANCELLED'));
