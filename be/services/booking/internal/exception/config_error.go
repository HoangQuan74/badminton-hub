package exception

import "errors"

var (
	ErrContextSecretTooShort = errors.New("BOOKING_GATEWAY_CONTEXT_SECRET and BOOKING_CATALOG_CONTEXT_SECRET must contain at least 32 characters")
	ErrContextSecretReused   = errors.New("BOOKING_GATEWAY_CONTEXT_SECRET and BOOKING_CATALOG_CONTEXT_SECRET must differ")
)
