# Payment service

Payment owns venue receiving accounts, payments, transfer evidence and (later)
refunds and payouts in the `payment` schema. It never writes booking state.
Design and decisions: `docs/tasks/manual-payment.md`.

## Manual bank transfer (MVP section 5)

1. The venue owner sets the receiving account (`venue_payment_accounts`: bank,
   account number, holder name, QR image). Optimistic `version`; every version
   is kept in `venue_payment_account_changes`. Staff read it; a staff
   permission to change it is planned.
2. `StartBookingPayment` reads the amount and deadline from
   `Booking.GetPayableBooking` and freezes a copy of the account (`payee`) plus
   a transfer reference such as `BH7K2M9QXA`. One open payment per booking.
3. `SubmitTransferEvidence` stores the image and moves `AWAITING_TRANSFER` to
   `PENDING_REVIEW` after `Booking.SubmitPayment` moved the booking to
   `PAYMENT_REVIEW` (Booking first: it decides whether the hold is alive).
4. `ReviewPayment` (venue owner or staff) records `SUCCEEDED` or `FAILED` with
   `booking_sync = PENDING`, then calls `Booking.ApplyPaymentDecision`. Booking
   refusing it (the review expired at the start time) closes the payment as
   `EXPIRED`; an unreachable Booking leaves it pending and Cron retries it
   through `SyncBookingDecisions`.

Images (JPEG, PNG or WebP up to 5 MiB, detected from the bytes) live in
`payment.files` behind the repository port and are immutable. gRPC message
limits are raised to 6 MiB for them.

## Trust

- Gateway → Payment: `PAYMENT_GATEWAY_CONTEXT_SECRET` with the user's snapshot.
- Payment → Booking: `PAYMENT_BOOKING_CONTEXT_SECRET` = `BOOKING_PAYMENT_CONTEXT_SECRET`.
- Cron → Payment: `PAYMENT_CRON_CONTEXT_SECRET` = `CRON_PAYMENT_CONTEXT_SECRET`
  (only `SyncBookingDecisions`).

## Commands

```bash
make -C be generate                       # sqlc, including Payment
cd be/services/payment && go test ./...   # integration tests need TEST_PAYMENT_DATABASE_URL
```

Online providers with signed callbacks, refunds and payouts are later phases.
