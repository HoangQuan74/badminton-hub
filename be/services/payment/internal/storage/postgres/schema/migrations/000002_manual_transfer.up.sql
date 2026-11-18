-- Manual bank transfers (MVP section 5). Customers transfer straight to the
-- venue's account and upload evidence; the venue's owner or staff decides.
-- payment_intents from 000001 was never written (the RPCs were unimplemented),
-- so new NOT NULL columns need no backfill.

-- Images (account QR codes, transfer evidence) are stored in PostgreSQL behind
-- the FileRepository port: small, written with the state change they belong to,
-- and never shared across services. Files are immutable.
CREATE TABLE payment.files (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('PAYMENT_QR', 'TRANSFER_EVIDENCE')),
    content_type TEXT NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png', 'image/webp')),
    size_bytes INTEGER NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 5242880),
    sha256 TEXT NOT NULL,
    content BYTEA NOT NULL,
    created_by UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- One receiving account per venue. Only the venue owner changes it in MVP.
CREATE TABLE payment.venue_payment_accounts (
    venue_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    bank_name TEXT NOT NULL CHECK (char_length(bank_name) BETWEEN 1 AND 100),
    account_number TEXT NOT NULL CHECK (account_number ~ '^[0-9A-Za-z]{4,30}$'),
    account_name TEXT NOT NULL CHECK (char_length(account_name) BETWEEN 1 AND 100),
    qr_file_id UUID REFERENCES payment.files(id),
    version BIGINT NOT NULL DEFAULT 1,
    updated_by UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Every account version is kept: who changed which number and when.
CREATE TABLE payment.venue_payment_account_changes (
    id UUID PRIMARY KEY,
    venue_id UUID NOT NULL,
    organization_id UUID NOT NULL,
    version BIGINT NOT NULL,
    bank_name TEXT NOT NULL,
    account_number TEXT NOT NULL,
    account_name TEXT NOT NULL,
    qr_file_id UUID REFERENCES payment.files(id),
    changed_by UUID NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (venue_id, version)
);

ALTER TABLE payment.payment_intents DROP CONSTRAINT payment_intents_status_check;
ALTER TABLE payment.payment_intents ADD CONSTRAINT payment_intents_status_check
    CHECK (status IN ('AWAITING_TRANSFER', 'PENDING_REVIEW', 'SUCCEEDED', 'FAILED', 'EXPIRED'));
ALTER TABLE payment.payment_intents ALTER COLUMN idempotency_key DROP NOT NULL;
ALTER TABLE payment.payment_intents
    ADD COLUMN venue_id UUID NOT NULL,
    ADD COLUMN court_id UUID NOT NULL,
    ADD COLUMN local_date DATE NOT NULL,
    ADD COLUMN start_minute SMALLINT NOT NULL,
    ADD COLUMN end_minute SMALLINT NOT NULL,
    ADD COLUMN starts_at TIMESTAMPTZ NOT NULL,
    -- The account shown to the customer, frozen when the payment started.
    ADD COLUMN payee JSONB NOT NULL,
    ADD COLUMN transfer_reference TEXT NOT NULL UNIQUE,
    ADD COLUMN evidence_file_id UUID REFERENCES payment.files(id),
    ADD COLUMN submitted_at TIMESTAMPTZ,
    ADD COLUMN reviewed_by UUID,
    ADD COLUMN reviewed_at TIMESTAMPTZ,
    ADD COLUMN review_note TEXT NOT NULL DEFAULT '',
    -- PENDING while a recorded decision still has to reach Booking.
    ADD COLUMN booking_sync TEXT NOT NULL DEFAULT 'NONE' CHECK (booking_sync IN ('NONE', 'PENDING', 'DONE')),
    ADD COLUMN booking_sync_attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN booking_sync_error TEXT,
    -- Review and decisions always rest on evidence and a named reviewer.
    ADD CONSTRAINT payment_intents_evidence_check
        CHECK (status IN ('AWAITING_TRANSFER', 'EXPIRED') OR evidence_file_id IS NOT NULL),
    ADD CONSTRAINT payment_intents_review_check
        CHECK (status NOT IN ('SUCCEEDED', 'FAILED') OR (reviewed_at IS NOT NULL AND reviewed_by IS NOT NULL));

-- At most one open payment per booking.
CREATE UNIQUE INDEX payment_intents_one_open_idx ON payment.payment_intents (booking_id)
    WHERE status IN ('AWAITING_TRANSFER', 'PENDING_REVIEW');
CREATE INDEX payment_intents_venue_idx ON payment.payment_intents (venue_id, status, created_at DESC);
CREATE INDEX payment_intents_booking_idx ON payment.payment_intents (booking_id, created_at DESC);
CREATE INDEX payment_intents_sync_idx ON payment.payment_intents (updated_at) WHERE booking_sync = 'PENDING';
