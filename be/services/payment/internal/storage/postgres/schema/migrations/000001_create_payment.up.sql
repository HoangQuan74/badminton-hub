-- Payment owns intents, provider callbacks and (later) refunds and payouts.
-- It never writes booking state; it reads the payable amount from Booking.
CREATE SCHEMA IF NOT EXISTS payment;

CREATE TABLE payment.payment_intents (
    id UUID PRIMARY KEY,
    booking_id UUID NOT NULL,
    customer_id UUID NOT NULL,
    organization_id UUID NOT NULL,
    amount_vnd BIGINT NOT NULL CHECK (amount_vnd > 0),
    status TEXT NOT NULL CHECK (status IN ('REQUIRES_ACTION', 'SUCCEEDED', 'FAILED', 'EXPIRED')),
    provider TEXT NOT NULL,
    provider_reference TEXT,
    idempotency_key TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (customer_id, idempotency_key)
);

-- At most one successful payment per booking.
CREATE UNIQUE INDEX payment_intents_one_success_idx ON payment.payment_intents (booking_id) WHERE status = 'SUCCEEDED';

-- Provider callbacks are deduplicated by the provider's event ID.
CREATE TABLE payment.provider_callbacks (
    provider TEXT NOT NULL,
    provider_event_id TEXT NOT NULL,
    payment_intent_id UUID REFERENCES payment.payment_intents(id),
    payload JSONB NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (provider, provider_event_id)
);
