# Cron Process

Runs scheduled commands through the owning service's contract and keeps no
business state.

- `expire_holds` calls `Booking.ExpireHolds` every `CRON_HOLD_EXPIRY_INTERVAL`
  (default 30s) and drains overdue holds in batches of `CRON_HOLD_EXPIRY_BATCH`.
  Booking takes a PostgreSQL advisory job lock and expires rows with
  `FOR UPDATE SKIP LOCKED`, so overlapping Cron replicas are harmless.
- Cron signs a service context with `CRON_BOOKING_CONTEXT_SECRET`, which must
  equal Booking's `BOOKING_CRON_CONTEXT_SECRET`.
- `sync_payment_decisions` (enabled when `CRON_PAYMENT_GRPC_TARGET` and
  `CRON_PAYMENT_CONTEXT_SECRET` are set) calls `Payment.SyncBookingDecisions`
  every `CRON_PAYMENT_SYNC_INTERVAL` (default 30s). It re-sends venue payment
  decisions that Booking has not acknowledged; Booking repeats steps safely.
  The secret must equal Payment's `PAYMENT_CRON_CONTEXT_SECRET`.
