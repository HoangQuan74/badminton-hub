# Payment service

Payment owns payment intents, provider callbacks, refunds and payouts in the
`payment` schema. It never writes booking state.

Status: **skeleton**. The process starts, applies its migration
(`payment_intents`, `provider_callbacks`) and registers the `payment/v1`
contract; business RPCs answer `Unimplemented` until MVP section 5.

Planned boundary (see `docs/tasks/booking-hold.md`):

1. `CreatePaymentIntent(booking_id)` reads the amount from
   `Booking.GetPayableBooking` (signed with `PAYMENT_BOOKING_CONTEXT_SECRET`);
   clients never send amounts.
2. `HandleProviderCallback` verifies the provider signature and deduplicates by
   provider event ID.
3. Payment publishes `payment.succeeded.v1` / `payment.failed.v1`
   (`contracts/events`); Booking consumes them idempotently and moves the hold to
   `CONFIRMED` or `PAYMENT_FAILED`.
