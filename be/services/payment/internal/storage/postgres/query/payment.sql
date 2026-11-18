-- name: GetVenuePaymentAccount :one
SELECT venue_id, organization_id, bank_name, account_number, account_name, qr_file_id, version, updated_at
FROM payment.venue_payment_accounts WHERE venue_id = $1;

-- name: InsertVenuePaymentAccount :one
INSERT INTO payment.venue_payment_accounts (venue_id, organization_id, bank_name, account_number, account_name, updated_by)
VALUES (sqlc.arg(venue_id), sqlc.arg(organization_id), sqlc.arg(bank_name), sqlc.arg(account_number), sqlc.arg(account_name), sqlc.arg(updated_by))
ON CONFLICT (venue_id) DO NOTHING
RETURNING venue_id, organization_id, bank_name, account_number, account_name, qr_file_id, version, updated_at;

-- name: UpdateVenuePaymentAccount :one
-- Optimistic lock: the caller sends the version it read.
UPDATE payment.venue_payment_accounts
SET bank_name = sqlc.arg(bank_name), account_number = sqlc.arg(account_number), account_name = sqlc.arg(account_name),
    version = version + 1, updated_by = sqlc.arg(updated_by), updated_at = NOW()
WHERE venue_id = sqlc.arg(venue_id) AND organization_id = sqlc.arg(organization_id) AND version = sqlc.arg(expected_version)
RETURNING venue_id, organization_id, bank_name, account_number, account_name, qr_file_id, version, updated_at;

-- name: SetVenuePaymentQR :one
UPDATE payment.venue_payment_accounts
SET qr_file_id = sqlc.arg(qr_file_id), version = version + 1, updated_by = sqlc.arg(updated_by), updated_at = NOW()
WHERE venue_id = sqlc.arg(venue_id) AND organization_id = sqlc.arg(organization_id)
RETURNING venue_id, organization_id, bank_name, account_number, account_name, qr_file_id, version, updated_at;

-- name: InsertVenuePaymentAccountChange :exec
INSERT INTO payment.venue_payment_account_changes (id, venue_id, organization_id, version, bank_name, account_number, account_name, qr_file_id, changed_by)
SELECT sqlc.arg(id), account.venue_id, account.organization_id, account.version, account.bank_name, account.account_number,
       account.account_name, account.qr_file_id, account.updated_by
FROM payment.venue_payment_accounts AS account WHERE account.venue_id = sqlc.arg(venue_id);

-- name: InsertPaymentFile :exec
INSERT INTO payment.files (id, organization_id, purpose, content_type, size_bytes, sha256, content, created_by)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(purpose), sqlc.arg(content_type), sqlc.arg(size_bytes), sqlc.arg(sha256), sqlc.arg(content), sqlc.arg(created_by));

-- name: GetPaymentFile :one
SELECT id, organization_id, purpose, content_type, content FROM payment.files WHERE id = $1;

-- name: InsertPaymentIntent :execrows
-- The partial unique index allows one open payment per booking; a concurrent
-- start inserts nothing and the caller reads the winner.
INSERT INTO payment.payment_intents (
    id, booking_id, customer_id, organization_id, venue_id, court_id, local_date, start_minute, end_minute, starts_at,
    amount_vnd, status, provider, payee, transfer_reference, expires_at
) VALUES (
    sqlc.arg(id), sqlc.arg(booking_id), sqlc.arg(customer_id), sqlc.arg(organization_id), sqlc.arg(venue_id), sqlc.arg(court_id),
    sqlc.arg(local_date), sqlc.arg(start_minute), sqlc.arg(end_minute), sqlc.arg(starts_at), sqlc.arg(amount_vnd), 'AWAITING_TRANSFER',
    'MANUAL_TRANSFER', sqlc.arg(payee), sqlc.arg(transfer_reference), sqlc.arg(expires_at)
) ON CONFLICT DO NOTHING;

-- name: GetPaymentIntent :one
SELECT id, booking_id, customer_id, organization_id, venue_id, court_id, local_date, start_minute, end_minute, starts_at,
       amount_vnd, status, provider, payee, transfer_reference, evidence_file_id, expires_at, submitted_at, reviewed_by, reviewed_at,
       review_note, booking_sync, created_at
FROM payment.payment_intents WHERE id = $1;

-- name: GetLatestBookingPayment :one
SELECT id, booking_id, customer_id, organization_id, venue_id, court_id, local_date, start_minute, end_minute, starts_at,
       amount_vnd, status, provider, payee, transfer_reference, evidence_file_id, expires_at, submitted_at, reviewed_by, reviewed_at,
       review_note, booking_sync, created_at
FROM payment.payment_intents WHERE booking_id = $1
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: ListVenuePayments :many
SELECT id, booking_id, customer_id, organization_id, venue_id, court_id, local_date, start_minute, end_minute, starts_at,
       amount_vnd, status, provider, payee, transfer_reference, evidence_file_id, expires_at, submitted_at, reviewed_by, reviewed_at,
       review_note, booking_sync, created_at
FROM payment.payment_intents
WHERE venue_id = sqlc.arg(venue_id) AND organization_id = sqlc.arg(organization_id)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
ORDER BY submitted_at DESC NULLS LAST, created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: SubmitPaymentEvidence :execrows
UPDATE payment.payment_intents
SET evidence_file_id = sqlc.arg(evidence_file_id), status = 'PENDING_REVIEW', submitted_at = NOW(), updated_at = NOW()
WHERE id = sqlc.arg(id) AND status = 'AWAITING_TRANSFER';

-- name: RecordPaymentDecision :execrows
UPDATE payment.payment_intents
SET status = sqlc.arg(status), reviewed_by = sqlc.arg(reviewed_by), reviewed_at = NOW(), review_note = sqlc.arg(review_note),
    booking_sync = 'PENDING', updated_at = NOW()
WHERE id = sqlc.arg(id) AND status = 'PENDING_REVIEW';

-- name: ExpirePaymentIntent :execrows
-- Booking refused the payment (hold or review expired); nothing is left to sync.
UPDATE payment.payment_intents
SET status = 'EXPIRED', booking_sync = CASE WHEN booking_sync = 'PENDING' THEN 'DONE' ELSE booking_sync END,
    booking_sync_error = NULL, updated_at = NOW()
WHERE id = sqlc.arg(id) AND status = ANY(sqlc.arg(from_statuses)::text[]);

-- name: MarkBookingSynced :exec
UPDATE payment.payment_intents SET booking_sync = 'DONE', booking_sync_error = NULL, updated_at = NOW()
WHERE id = $1 AND booking_sync = 'PENDING';

-- name: MarkBookingSyncFailed :exec
UPDATE payment.payment_intents
SET booking_sync_attempts = booking_sync_attempts + 1, booking_sync_error = sqlc.arg(error), updated_at = NOW()
WHERE id = sqlc.arg(id) AND booking_sync = 'PENDING';

-- name: ListPendingBookingSync :many
SELECT id FROM payment.payment_intents WHERE booking_sync = 'PENDING' ORDER BY updated_at LIMIT sqlc.arg(row_limit);
