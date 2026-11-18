DROP INDEX payment.payment_intents_sync_idx;
DROP INDEX payment.payment_intents_booking_idx;
DROP INDEX payment.payment_intents_venue_idx;
DROP INDEX payment.payment_intents_one_open_idx;
ALTER TABLE payment.payment_intents
    DROP CONSTRAINT payment_intents_review_check,
    DROP CONSTRAINT payment_intents_evidence_check,
    DROP COLUMN booking_sync_error,
    DROP COLUMN booking_sync_attempts,
    DROP COLUMN booking_sync,
    DROP COLUMN review_note,
    DROP COLUMN reviewed_at,
    DROP COLUMN reviewed_by,
    DROP COLUMN submitted_at,
    DROP COLUMN evidence_file_id,
    DROP COLUMN transfer_reference,
    DROP COLUMN payee,
    DROP COLUMN starts_at,
    DROP COLUMN end_minute,
    DROP COLUMN start_minute,
    DROP COLUMN local_date,
    DROP COLUMN court_id,
    DROP COLUMN venue_id;
-- Fails when manual payments exist, which stops an unsafe rollback.
ALTER TABLE payment.payment_intents ALTER COLUMN idempotency_key SET NOT NULL;
ALTER TABLE payment.payment_intents DROP CONSTRAINT payment_intents_status_check;
ALTER TABLE payment.payment_intents ADD CONSTRAINT payment_intents_status_check
    CHECK (status IN ('REQUIRES_ACTION', 'SUCCEEDED', 'FAILED', 'EXPIRED'));
DROP TABLE payment.venue_payment_account_changes;
DROP TABLE payment.venue_payment_accounts;
DROP TABLE payment.files;
