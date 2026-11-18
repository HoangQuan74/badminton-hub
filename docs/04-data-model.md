# Data Model

## Conventions

- UUID primary keys.
- UTC timestamps in PostgreSQL.
- `created_at` and `updated_at` on mutable business entities.
- Monetary values stored as integer VND amounts.
- Tenant-owned rows include `organization_id` where practical.
- Soft deletion only where business history must remain accessible.

## Core Entities

### users

- `id`
- `email`
- `password_hash`
- `full_name`
- `phone`
- `status`
- `created_at`, `updated_at`

### organizations

- `id`
- `name`
- `slug`
- `status`
- `created_at`, `updated_at`

Commission terms are not stored on the organization: Booking owns them in
`commission_rules` (below).

### organization_members

- `organization_id`
- `user_id`
- `role`: owner or staff
- `status`
- unique `(organization_id, user_id)`

### venues

- `id`
- `organization_id`
- `name`
- `slug`
- `timezone`
- `address`
- `latitude`, `longitude`
- `status`
- `version`: increases on every write; carried by `identity.venue.upserted.v1`

MVP has no per-venue cancellation policy. Booking applies the fixed `DEFAULT_V1`
policy and stores its code and financial breakdown on the booking.

### courts

- `id`
- `organization_id`
- `venue_id`
- `name`
- `status`
- `slot_interval_minutes`

### venue_schedules (Catalog)

Catalog's projection of the Identity venue plus schedule/pricing versions. The
Catalog consumer writes the projection fields from `identity.venue.upserted.v1`;
APIs never write them.

- `venue_id` (PK), `organization_id`, `timezone`, `venue_status`
- `venue_version`: last applied Identity venue version (last-write-wins)
- `hours_version`, `pricing_version`: optimistic-lock versions for full-set replacement

### operating_hours (Catalog)

- `venue_id`
- `day_of_week` (0 = Sunday)
- `opens_minute`, `closes_minute`: venue-local minutes of day, multiples of 15,
  `opens < closes <= 1440`; no overnight ranges in MVP
- primary key `(venue_id, day_of_week)`; a missing day is closed

### operating_hour_exceptions (Catalog)

- `id`, `venue_id`, `local_date`
- `is_closed`, or replacement `opens_minute`/`closes_minute`
- `reason`, `created_by`
- unique `(venue_id, local_date)`

### pricing_rules (Catalog)

- `id`
- `organization_id`
- `venue_id`
- optional `court_id` (court-specific rules win over venue-wide rules)
- `day_type`: `WEEKDAY` or `WEEKEND`
- `start_minute`, `end_minute`
- `price_per_hour_vnd`
- `priority` (peak-hour rules use a higher priority)
- `effective_from`/`effective_to` are deferred; bookings snapshot prices

### court_occupancies (Booking)

The single court timeline shared by blocks and bookings.

- `id`, `organization_id`, `venue_id`, `court_id`
- `kind`: `BLOCK` or `BOOKING`
- `period`: `tstzrange` `[starts_at, ends_at)`
- `active`
- `EXCLUDE USING gist (court_id WITH =, period WITH &&) WHERE (active)`

### court_blocks (Booking)

- `id` (references `court_occupancies.id`)
- `reason`: `MAINTENANCE`, `PRIVATE_USE` or `OTHER`; `note`
- `created_by`, `created_at`
- optional `released_by`, `released_at` (blocks are released, never hard-deleted)

### outbox_events (per event-producing service)

- `id`, `event_type`, `aggregate_id`, optional `organization_id`
- `payload` JSONB (full event envelope)
- `occurred_at`, optional `published_at`, `attempts`, `last_error`
- Written in the same transaction as the business change; published by the
  owning service's relay.

### bookings (Booking)

Implemented in Booking migration `000002`; the ID equals the
`court_occupancies` row (`kind = BOOKING`). Fields below plus `timezone`,
`local_date`, `start_minute`, `end_minute`, `pricing_snapshot` (rule lines and
`pricing_version`) and `cancellation_policy_code`. `hold_expires_at` is set
exactly while `PENDING_PAYMENT` (hold deadline) or `PAYMENT_REVIEW` (equal to
`starts_at`; migration `000003`). Booking also keeps `booking.outbox_events`.


- `id`
- `organization_id`
- `venue_id`
- `court_id`
- optional `customer_id`
- `source`: online or walk_in
- `status`
- `starts_at`, `ends_at`
- optional `hold_expires_at`
- `base_amount_vnd`
- `discount_amount_vnd`
- `platform_fee_vnd`
- `venue_receivable_vnd`
- `total_amount_vnd`
- `pricing_snapshot` JSONB
- optional `contact_name`, `contact_phone`
- `created_by`
- `created_at`, `updated_at`

### booking_transitions (Booking)

- `booking_id`, nullable `from_status` (creation), `to_status`
- `actor_type`: `CUSTOMER`, `STAFF`, `SYSTEM` or `PAYMENT`; nullable `actor_id`
- `reason`, `created_at`

### venue_reviews (Identity)

- `venue_id`, `actor_id`, `from_status`, `to_status`, `note`, `created_at`
- Written for every submit (owner) and review (admin) decision.

### venue_payment_accounts (Payment)

- `venue_id` (PK), `organization_id`, `bank_name`, `account_number`,
  `account_name`, optional `qr_file_id`, `version`, `updated_by`
- Every version is copied to `venue_payment_account_changes`.

### files (Payment)

- `id`, `organization_id`, `purpose` (`PAYMENT_QR` or `TRANSFER_EVIDENCE`),
  `content_type`, `size_bytes` (at most 5 MiB), `sha256`, `content`,
  `created_by`; immutable

### payment_intents (Payment)

Implemented as `payment.payment_intents` (migrations `000001`, `000002`).

- `id`, `booking_id`, `customer_id`, `organization_id`, `venue_id`, `court_id`
- booking snapshot: `local_date`, `start_minute`, `end_minute`, `starts_at`
- `amount_vnd` (from Booking), `provider` (`MANUAL_TRANSFER`)
- `status`: `AWAITING_TRANSFER`, `PENDING_REVIEW`, `SUCCEEDED`, `FAILED`, `EXPIRED`
- `payee` JSONB (account snapshot), unique `transfer_reference`, `expires_at`
- optional `evidence_file_id`, `submitted_at`, `reviewed_by`, `reviewed_at`; `review_note`
- `booking_sync` (`NONE`, `PENDING`, `DONE`), `booking_sync_attempts`, `booking_sync_error`
- at most one open payment per booking; at most one `SUCCEEDED` per booking

### payment_events

- `id`
- `provider`
- `provider_event_id`
- `payload_hash`
- `processed_at`
- unique `(provider, provider_event_id)`

### refunds

- `id`
- `booking_id`
- `payment_id`
- `status`
- `amount_vnd`
- `reason`
- `created_at`, `updated_at`

### payouts

- `id`
- `organization_id`
- `period_start`, `period_end`
- `gross_amount_vnd`
- `refund_amount_vnd`
- `platform_fee_vnd`
- `net_amount_vnd`
- `status`
- `created_at`, `updated_at`

### idempotency_keys

- `id`
- `actor_id`
- `scope`
- `key`
- `request_hash`
- `response_status`
- `response_body` JSONB
- `expires_at`
- unique `(actor_id, scope, key)`

### outbox_events

- `id`
- `aggregate_type`
- `aggregate_id`
- `event_type`
- `payload` JSONB
- `status`
- `attempts`
- `available_at`
- optional `published_at`

### processed_events

- `consumer_name`
- `event_id`
- `processed_at`
- unique `(consumer_name, event_id)`

### audit_logs

- `id`
- optional `organization_id`
- `actor_id`
- `action`
- `entity_type`
- `entity_id`
- `metadata` JSONB
- `created_at`

## Important Constraints

- Unique user email.
- Unique organization slug.
- Unique public venue slug.
- `starts_at < ends_at` for bookings and blocks.
- Non-negative monetary values.
- Valid booking-state transitions enforced by application logic and tested.
- PostgreSQL exclusion constraint on `booking.court_occupancies` prevents overlapping active blocks and bookings for the same court.
- Tenant repository methods require organization context for owner/staff operations.

### commission_rules (Booking)

Platform commission for online bookings. Details: `docs/tasks/commission.md`.

- `id`, `scope`: `PLATFORM`, `ORGANIZATION` or `VENUE`; one rule per target
- `organization_id` (ORGANIZATION) or `venue_id` (VENUE)
- `rate_bps` (0..10000), `fixed_fee_vnd`, `min_fee_vnd`, `max_fee_vnd` (nullable cap)
- `note`, `version` (optimistic lock), `created_by`, `updated_by`, timestamps
- `commission_rule_changes`: every upsert and delete with the full rule and actor

A hold resolves VENUE > ORGANIZATION > PLATFORM and stores
`bookings.platform_fee_vnd`, `bookings.venue_receivable_vnd` and
`bookings.commission_snapshot` (rule ID, scope, version, terms).
