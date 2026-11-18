package exception

import "errors"

var (
	ErrGatewayContextSecretTooShort = errors.New("CATALOG_GATEWAY_CONTEXT_SECRET must contain at least 32 characters")
	ErrDatabaseURLRequired          = errors.New("CATALOG_DATABASE_URL is required")
)
