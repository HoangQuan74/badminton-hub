package exception

import "errors"

var (
	ErrGatewayContextSecretTooShort = errors.New("CATALOG_GATEWAY_CONTEXT_SECRET must contain at least 32 characters")
	ErrDatabaseURLRequired          = errors.New("CATALOG_DATABASE_URL is required")
	ErrBookingContextSecretInvalid  = errors.New("CATALOG_BOOKING_CONTEXT_SECRET must contain at least 32 characters and differ from the gateway secret")
)
