package exception

import "errors"

var (
	ErrContextSecretTooShort = errors.New("BOOKING_GATEWAY_CONTEXT_SECRET and BOOKING_CATALOG_CONTEXT_SECRET must contain at least 32 characters")
	ErrContextSecretReused   = errors.New("Booking context secrets must be distinct and at least 32 characters")
	ErrHoldTTLInvalid        = errors.New("BOOKING_HOLD_TTL must be between 1m and 30m")
)
