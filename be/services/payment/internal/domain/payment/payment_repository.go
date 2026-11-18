package payment

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
)

// PaymentRepository stores accounts, files and payments. Every method that
// changes state with a file writes both in one transaction.
type PaymentRepository interface {
	// GetAccount returns ErrNotFound when the venue has no account.
	GetAccount(ctx context.Context, venueID string) (model.PaymentAccount, error)
	// CreateAccount returns ErrVersionConflict when an account already exists.
	CreateAccount(ctx context.Context, account model.PaymentAccount, actorID string) (model.PaymentAccount, error)
	// UpdateAccount returns ErrVersionConflict when expectedVersion is stale.
	UpdateAccount(ctx context.Context, account model.PaymentAccount, expectedVersion int64, actorID string) (model.PaymentAccount, error)
	// SetAccountQR stores the image and points the account at it; it returns
	// ErrPaymentAccountNotConfigured when the venue has no account.
	SetAccountQR(ctx context.Context, venueID, organizationID string, file model.File, actorID string) (model.PaymentAccount, error)
	GetFile(ctx context.Context, fileID string) (model.File, error)

	// CreatePayment inserts the payment unless the booking already has an open
	// one; it reports whether the row was inserted.
	CreatePayment(ctx context.Context, payment model.Payment) (bool, error)
	GetPayment(ctx context.Context, paymentID string) (model.Payment, error)
	// GetLatestBookingPayment returns ErrNotFound when the booking has none.
	GetLatestBookingPayment(ctx context.Context, bookingID string) (model.Payment, error)
	ListVenuePayments(ctx context.Context, venueID, organizationID, status string, limit int32) ([]model.Payment, error)
	// SubmitEvidence stores the file and moves AWAITING_TRANSFER to
	// PENDING_REVIEW; false means the payment was no longer awaiting transfer.
	SubmitEvidence(ctx context.Context, paymentID string, file model.File, actorID string) (bool, error)
	// RecordDecision moves PENDING_REVIEW to status and marks the decision for
	// Booking; false means the payment was no longer pending review.
	RecordDecision(ctx context.Context, paymentID, status, reviewerID, note string) (bool, error)
	ExpirePayment(ctx context.Context, paymentID string, fromStatuses []string) error
	MarkBookingSynced(ctx context.Context, paymentID string) error
	MarkBookingSyncFailed(ctx context.Context, paymentID, message string) error
	ListPendingBookingSync(ctx context.Context, limit int32) ([]string, error)
}

// BookingGateway is Booking's payment contract. Errors are ErrNotFound,
// ErrBookingNotPayable (Booking refused), ErrInvalidInput or
// ErrDependencyUnavailable (retryable).
type BookingGateway interface {
	GetPayableBooking(ctx context.Context, bookingID string) (model.PayableBooking, error)
	SubmitPayment(ctx context.Context, bookingID, customerID, paymentID string) error
	ApplyPaymentDecision(ctx context.Context, bookingID, paymentID string, approved bool, actorID, note string) error
}
