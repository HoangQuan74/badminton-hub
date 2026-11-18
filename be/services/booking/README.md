# Booking service

Booking owns the court timeline (court blocks, holds, bookings and their
transitions) and the platform commission rules applied to online bookings. It owns the `booking` PostgreSQL schema, its
migrations under `internal/storage/postgres/schema/migrations` and `BOOKING_*`
configuration. It never queries another service's schema.

## Court timeline

`booking.court_occupancies` holds every active occupancy of a court
(`kind = BLOCK` today, `BOOKING` later) with
`EXCLUDE USING gist (court_id WITH =, period WITH &&) WHERE (active)`. That
constraint is the overlap boundary; a per-court `pg_advisory_xact_lock` only
serializes writers so concurrent conflicts report `COURT_TIME_UNAVAILABLE`
instead of deadlocking. New occupancy kinds must insert through the same lock
and table.

## Holds and bookings

`booking.bookings` rows share their ID with a `court_occupancies` row
(`kind = BOOKING`). A hold is `PENDING_PAYMENT` until `hold_expires_at`
(`BOOKING_HOLD_TTL`, default 15m, long enough for a manual bank transfer).
When the customer submits transfer evidence, Payment calls `SubmitPayment` and
the booking waits in `PAYMENT_REVIEW` with `hold_expires_at = starts_at`; the
venue's decision arrives through `ApplyPaymentDecision` (`CONFIRMED`, or
`PAYMENT_FAILED` which frees the court). A review nobody decided expires at the
start time like any other hold. Both RPCs return the current booking when the
same step is repeated and answer `BOOKING_NOT_PAYABLE` otherwise. The state machine lives in
`internal/domain/booking/booking_state.go`; every change writes
`booking_transitions`. Overdue holds on a court are expired lazily under the
court lock and in batches by Cron (`ExpireHolds`); availability ignores overdue
holds, so correctness never waits for Cron. Prices come from Catalog
`QuotePrice` and are stored in `pricing_snapshot`.

## Commission

`booking.commission_rules` holds the platform commission (`PLATFORM`,
`ORGANIZATION` or `VENUE` scope; rate in basis points, flat fee, minimum and
optional cap). `CreateHold` resolves the most specific rule and stores
`platform_fee_vnd`, `venue_receivable_vnd` and `commission_snapshot`, so rule
changes apply only to new holds. Platform admins manage rules through
`BookingCommissionService` (Admin Gateway context); the venue's owner and staff
read their effective rule. Every change is recorded in
`commission_rule_changes`. Details: `docs/tasks/commission.md`.

Confirmation writes `booking.confirmed.v1` to `booking.outbox_events` in the
same transaction. The in-process relay publishes it to the `booking.events`
topic (key `booking_id`) when `BOOKING_KAFKA_BROKERS` is set; otherwise events
stay pending.

## Dependencies and trust

- Gateway → Booking: context signed with `BOOKING_GATEWAY_CONTEXT_SECRET`
  (issuer `user-gateway`, audience `booking`), carrying the user's
  authorization snapshot.
- Booking → Catalog: `GetCourtPlacement` with a context signed by
  `BOOKING_CATALOG_CONTEXT_SECRET` (issuer `booking`). Booking resolves a
  court's venue, tenant and timezone from Catalog and never trusts IDs from
  callers. Catalog failures fail the request with `DEPENDENCY_UNAVAILABLE`.
- Cron → Booking (`ExpireHolds`) and Payment → Booking (`GetPayableBooking`,
  `SubmitPayment`, `ApplyPaymentDecision`)
  use their own signed contexts (`BOOKING_CRON_CONTEXT_SECRET`,
  `BOOKING_PAYMENT_CONTEXT_SECRET`); they never act as users.
- Admin Gateway → Booking (commission rules): context signed with
  `BOOKING_ADMIN_CONTEXT_SECRET` (issuer `admin-gateway`); Booking requires
  `is_admin` in the snapshot.
- Create commands require an idempotency key scoped by actor and operation;
  `booking.idempotency_keys` stores the request hash and resulting resource.

## Commands

```bash
make -C be generate                       # sqlc, including Booking
cd be/services/booking && go test ./...   # integration tests need TEST_BOOKING_DATABASE_URL
```
