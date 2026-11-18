# Booking service

Booking owns the court timeline: court blocks now, and holds, bookings and
their transitions later. It owns the `booking` PostgreSQL schema, its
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

## Dependencies and trust

- Gateway → Booking: context signed with `BOOKING_GATEWAY_CONTEXT_SECRET`
  (issuer `user-gateway`, audience `booking`), carrying the user's
  authorization snapshot.
- Booking → Catalog: `GetCourtPlacement` with a context signed by
  `BOOKING_CATALOG_CONTEXT_SECRET` (issuer `booking`). Booking resolves a
  court's venue, tenant and timezone from Catalog and never trusts IDs from
  callers. Catalog failures fail the request with `DEPENDENCY_UNAVAILABLE`.
- Create commands require an idempotency key scoped by actor and operation;
  `booking.idempotency_keys` stores the request hash and resulting resource.

## Commands

```bash
make -C be generate                       # sqlc, including Booking
cd be/services/booking && go test ./...   # integration tests need TEST_BOOKING_DATABASE_URL
```
