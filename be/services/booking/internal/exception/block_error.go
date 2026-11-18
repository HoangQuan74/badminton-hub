package exception

import (
	"errors"

	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

var (
	ErrInvalidInput          = errors.New("invalid booking input")
	ErrForbidden             = errors.New("booking access forbidden")
	ErrNotFound              = errors.New("booking resource not found")
	ErrBlockAlreadyReleased  = errors.New("court block already released")
	ErrIdempotencyKeyReused  = errors.New("idempotency key was used with a different request")
	ErrDependencyUnavailable = errors.New("dependency unavailable")
	ErrCourtTimeUnavailable  = errors.New("court time is unavailable")
)

// CourtTimeConflictError carries the active occupancies that overlap a request.
type CourtTimeConflictError struct {
	Conflicts []model.TimeRange
}

func (e *CourtTimeConflictError) Error() string { return ErrCourtTimeUnavailable.Error() }

func (e *CourtTimeConflictError) Unwrap() error { return ErrCourtTimeUnavailable }

var (
	ErrBookingSlotUnavailable = errors.New("booking slot is unavailable")
	ErrPriceNotConfigured     = errors.New("price is not configured for the requested time")
	ErrOutsideOperatingHours  = errors.New("requested time is outside operating hours")
	ErrInvalidSlotAlignment   = errors.New("requested time does not match the court slot interval")
	ErrServiceCallerForbidden = errors.New("service caller is not allowed")
	// ErrBookingNotPayable: the booking cannot take this payment step (hold
	// expired, already decided otherwise, or not in the expected state).
	ErrBookingNotPayable = errors.New("booking is not payable")
	// ErrVersionConflict: the caller edited a stale version of a resource.
	ErrVersionConflict = errors.New("resource version conflict")
)
