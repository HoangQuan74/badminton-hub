# Booking State Machine

```mermaid
stateDiagram-v2
    [*] --> PENDING_PAYMENT: Hold created
    PENDING_PAYMENT --> PAYMENT_REVIEW: Transfer evidence submitted
    PENDING_PAYMENT --> CONFIRMED: Payment succeeds
    PENDING_PAYMENT --> PAYMENT_FAILED: Payment fails
    PENDING_PAYMENT --> EXPIRED: Hold timeout
    PAYMENT_REVIEW --> CONFIRMED: Venue approves the transfer
    PAYMENT_REVIEW --> PAYMENT_FAILED: Venue rejects the transfer
    PAYMENT_REVIEW --> EXPIRED: Undecided at the start time
    CONFIRMED --> CHECKED_IN: Staff checks in
    CHECKED_IN --> COMPLETED: Session ends
    CONFIRMED --> CANCELLED: Valid cancellation
    PAYMENT_FAILED --> [*]
    EXPIRED --> [*]
    CANCELLED --> [*]
    COMPLETED --> [*]
```

## Rules

- The server owns transitions.
- Every transition is validated and audited.
- Payment callbacks are idempotent.
- An expired hold cannot become confirmed automatically.
- `PAYMENT_REVIEW` (manual bank transfer) keeps the court held until the venue
  decides or the booking starts; `hold_expires_at` equals `starts_at` then.
- `PAYMENT_FAILED` and `EXPIRED` free the court.
- A completed or cancelled booking is terminal.
