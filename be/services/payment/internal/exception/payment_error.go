package exception

import "errors"

var (
	ErrInvalidInput                = errors.New("invalid payment input")
	ErrForbidden                   = errors.New("payment access forbidden")
	ErrNotFound                    = errors.New("payment resource not found")
	ErrVersionConflict             = errors.New("payment account changed since it was read")
	ErrPaymentAccountNotConfigured = errors.New("venue payment account is not configured")
	ErrBookingNotPayable           = errors.New("booking is not payable")
	ErrEvidenceAlreadySubmitted    = errors.New("transfer evidence was already submitted")
	ErrPaymentNotReviewable        = errors.New("payment is not waiting for review")
	ErrImageInvalid                = errors.New("image must be JPEG, PNG or WebP up to 5 MiB")
	ErrDependencyUnavailable       = errors.New("dependency unavailable")
	ErrContextSecretTooShort       = errors.New("PAYMENT context secrets must contain at least 32 characters")
	ErrContextSecretReused         = errors.New("PAYMENT context secrets must be distinct")
)
