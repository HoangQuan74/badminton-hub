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
