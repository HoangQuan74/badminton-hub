package exception

import "errors"

var (
	ErrUnauthenticated   = errors.New("authentication required")
	ErrImageStorage      = errors.New("image storage unavailable")
	ErrInvalidInput      = errors.New("invalid catalog input")
	ErrForbidden         = errors.New("catalog access forbidden")
	ErrNotFound          = errors.New("catalog resource not found")
	ErrCourtNameConflict = errors.New("court name already exists")
	ErrUnsupportedStatus = errors.New("unsupported court status")
)
