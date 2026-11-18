package payment

import (
	"context"
	"errors"
	"strings"

	"github.com/kainguyen/badminton-hub/be/services/payment/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/domain/access"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
)

const startAttempts = 3

func requireCustomer(actor model.Actor) error {
	if strings.TrimSpace(actor.ID) == "" || actor.IsAdmin {
		return paymentException.ErrForbidden
	}
	return nil
}

// customerPayment returns the booking's latest payment when it belongs to the
// customer; other customers see not-found.
func (s *Service) customerPayment(ctx context.Context, actor model.Actor, bookingID string) (model.Payment, error) {
	if err := requireCustomer(actor); err != nil {
		return model.Payment{}, err
	}
	current, err := s.repository.GetLatestBookingPayment(ctx, strings.TrimSpace(bookingID))
	if err != nil {
		return model.Payment{}, err
	}
	if current.CustomerID != actor.ID {
		return model.Payment{}, paymentException.ErrNotFound
	}
	return current, nil
}

// StartBookingPayment returns the booking's live payment or starts one with a
// frozen copy of the venue account. The amount and deadline come from Booking.
func (s *Service) StartBookingPayment(ctx context.Context, actor model.Actor, bookingID string) (model.Payment, error) {
	bookingID = strings.TrimSpace(bookingID)
	current, err := s.customerPayment(ctx, actor, bookingID)
	switch {
	case err == nil:
		switch current.EffectiveStatus(s.now()) {
		case constant.PaymentStatusAwaitingTransfer, constant.PaymentStatusPendingReview, constant.PaymentStatusSucceeded:
			return current, nil
		}
	case !errors.Is(err, paymentException.ErrNotFound):
		return model.Payment{}, err
	}

	payable, err := s.booking.GetPayableBooking(ctx, bookingID)
	if err != nil {
		return model.Payment{}, err
	}
	if payable.CustomerID != actor.ID {
		return model.Payment{}, paymentException.ErrNotFound
	}
	if !payable.Payable || payable.HoldExpiresAt == nil || payable.TotalAmountVND <= 0 {
		return model.Payment{}, paymentException.ErrBookingNotPayable
	}
	account, err := s.repository.GetAccount(ctx, payable.VenueID)
	if errors.Is(err, paymentException.ErrNotFound) || (err == nil && account.OrganizationID != payable.OrganizationID) {
		return model.Payment{}, paymentException.ErrPaymentAccountNotConfigured
	}
	if err != nil {
		return model.Payment{}, err
	}

	for range startAttempts {
		inserted, err := s.repository.CreatePayment(ctx, model.Payment{
			ID: s.newID(), BookingID: payable.BookingID, CustomerID: payable.CustomerID, OrganizationID: payable.OrganizationID,
			VenueID: payable.VenueID, CourtID: payable.CourtID, LocalDate: payable.LocalDate, StartMinute: payable.StartMinute,
			EndMinute: payable.EndMinute, StartsAt: payable.StartsAt, AmountVND: payable.TotalAmountVND,
			Status: constant.PaymentStatusAwaitingTransfer, Method: constant.PaymentMethodManualTransfer, Payee: account,
			TransferReference: s.newReference(), ExpiresAt: *payable.HoldExpiresAt,
		})
		if err != nil {
			return model.Payment{}, err
		}
		// Either this insert or a concurrent one created the open payment; a
		// rare reference collision inserts nothing and retries.
		current, err := s.repository.GetLatestBookingPayment(ctx, bookingID)
		if err != nil && !errors.Is(err, paymentException.ErrNotFound) {
			return model.Payment{}, err
		}
		if err == nil && (inserted || current.Status == constant.PaymentStatusAwaitingTransfer || current.Status == constant.PaymentStatusPendingReview) {
			return current, nil
		}
	}
	return model.Payment{}, paymentException.ErrDependencyUnavailable
}

func (s *Service) GetBookingPayment(ctx context.Context, actor model.Actor, bookingID string) (model.Payment, error) {
	return s.customerPayment(ctx, actor, bookingID)
}

// SubmitEvidence stores the customer's transfer evidence after Booking moved
// the hold into review, so the court stays held while the venue checks it.
func (s *Service) SubmitEvidence(ctx context.Context, actor model.Actor, bookingID string, content []byte) (model.Payment, error) {
	current, err := s.customerPayment(ctx, actor, bookingID)
	if err != nil {
		return model.Payment{}, err
	}
	switch current.EffectiveStatus(s.now()) {
	case constant.PaymentStatusAwaitingTransfer:
	case constant.PaymentStatusExpired:
		return model.Payment{}, paymentException.ErrBookingNotPayable
	default:
		return model.Payment{}, paymentException.ErrEvidenceAlreadySubmitted
	}
	file, err := s.newFile(current.OrganizationID, constant.FilePurposeEvidence, content)
	if err != nil {
		return model.Payment{}, err
	}

	// Booking first: it is the authority on whether the hold is still alive.
	// Booking repeats the step safely, so a failed save below can be retried.
	if err := s.booking.SubmitPayment(ctx, current.BookingID, actor.ID, current.ID); err != nil {
		if errors.Is(err, paymentException.ErrBookingNotPayable) {
			if expireErr := s.repository.ExpirePayment(ctx, current.ID, []string{constant.PaymentStatusAwaitingTransfer}); expireErr != nil {
				return model.Payment{}, expireErr
			}
		}
		return model.Payment{}, err
	}
	submitted, err := s.repository.SubmitEvidence(ctx, current.ID, file, actor.ID)
	if err != nil {
		return model.Payment{}, err
	}
	updated, err := s.repository.GetPayment(ctx, current.ID)
	if err != nil {
		return model.Payment{}, err
	}
	if !submitted && updated.Status != constant.PaymentStatusPendingReview {
		return model.Payment{}, paymentException.ErrEvidenceAlreadySubmitted
	}
	return updated, nil
}

type FileKind int

const (
	FileKindQR FileKind = iota + 1
	FileKindEvidence
)

// GetBookingPaymentFile returns the payee QR or the customer's own evidence.
func (s *Service) GetBookingPaymentFile(ctx context.Context, actor model.Actor, bookingID string, kind FileKind) (model.File, error) {
	current, err := s.customerPayment(ctx, actor, bookingID)
	if err != nil {
		return model.File{}, err
	}
	fileID := current.EvidenceFileID
	if kind == FileKindQR {
		fileID = current.Payee.QRFileID
	} else if kind != FileKindEvidence {
		return model.File{}, paymentException.ErrInvalidInput
	}
	if fileID == "" {
		return model.File{}, paymentException.ErrNotFound
	}
	return s.file(ctx, fileID, current.OrganizationID)
}

var listableStatuses = map[string]bool{
	"": true, constant.PaymentStatusAwaitingTransfer: true, constant.PaymentStatusPendingReview: true,
	constant.PaymentStatusSucceeded: true, constant.PaymentStatusFailed: true, constant.PaymentStatusExpired: true,
}

// ListVenuePayments is the venue's review queue and history.
func (s *Service) ListVenuePayments(ctx context.Context, actor model.Actor, venueID, status string, limit int32) ([]model.Payment, error) {
	scope, err := access.RequireVenue(actor, strings.TrimSpace(venueID), false)
	if err != nil {
		return nil, err
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	if !listableStatuses[status] {
		return nil, paymentException.ErrInvalidInput
	}
	if limit <= 0 {
		limit = constant.ListPaymentsDefaultLimit
	}
	limit = min(limit, constant.ListPaymentsMaxLimit)
	return s.repository.ListVenuePayments(ctx, scope.VenueID, scope.OrganizationID, status, limit)
}

// tenantPayment hides payments of venues outside the actor's scope.
func (s *Service) tenantPayment(ctx context.Context, actor model.Actor, paymentID string) (model.Payment, error) {
	current, err := s.repository.GetPayment(ctx, strings.TrimSpace(paymentID))
	if err != nil {
		return model.Payment{}, err
	}
	scope, err := access.RequireVenue(actor, current.VenueID, false)
	if err != nil || scope.OrganizationID != current.OrganizationID {
		return model.Payment{}, paymentException.ErrNotFound
	}
	return current, nil
}

func (s *Service) GetTenantEvidence(ctx context.Context, actor model.Actor, paymentID string) (model.File, error) {
	current, err := s.tenantPayment(ctx, actor, paymentID)
	if err != nil {
		return model.File{}, err
	}
	if current.EvidenceFileID == "" {
		return model.File{}, paymentException.ErrNotFound
	}
	return s.file(ctx, current.EvidenceFileID, current.OrganizationID)
}

type ReviewInput struct {
	PaymentID string
	Approve   bool
	Note      string
}

// ReviewPayment records the venue's decision, then applies it to Booking. A
// repeated identical decision only retries the Booking step.
func (s *Service) ReviewPayment(ctx context.Context, actor model.Actor, input ReviewInput) (model.Payment, error) {
	input.Note = strings.TrimSpace(input.Note)
	if len([]rune(input.Note)) > constant.ReviewNoteMaxLength || (!input.Approve && input.Note == "") {
		return model.Payment{}, paymentException.ErrInvalidInput
	}
	current, err := s.tenantPayment(ctx, actor, input.PaymentID)
	if err != nil {
		return model.Payment{}, err
	}
	target := constant.PaymentStatusFailed
	if input.Approve {
		target = constant.PaymentStatusSucceeded
	}
	if current.Status == constant.PaymentStatusPendingReview {
		// A concurrent reviewer may decide first; the reloaded state decides.
		if _, err := s.repository.RecordDecision(ctx, current.ID, target, actor.ID, input.Note); err != nil {
			return model.Payment{}, err
		}
		if current, err = s.repository.GetPayment(ctx, current.ID); err != nil {
			return model.Payment{}, err
		}
	}
	if current.Status != target {
		return model.Payment{}, paymentException.ErrPaymentNotReviewable
	}
	if current.BookingSync != constant.BookingSyncPending {
		return current, nil
	}
	return s.applyToBooking(ctx, current)
}

// applyToBooking delivers a recorded decision. Booking refusing it (the review
// expired at the start time) closes the payment as EXPIRED; an unreachable
// Booking leaves it pending for Cron.
func (s *Service) applyToBooking(ctx context.Context, current model.Payment) (model.Payment, error) {
	approved := current.Status == constant.PaymentStatusSucceeded
	err := s.booking.ApplyPaymentDecision(ctx, current.BookingID, current.ID, approved, current.ReviewedBy, current.ReviewNote)
	var refused bool
	switch {
	case err == nil:
		err = s.repository.MarkBookingSynced(ctx, current.ID)
	case errors.Is(err, paymentException.ErrBookingNotPayable), errors.Is(err, paymentException.ErrNotFound):
		refused = true
		err = s.repository.ExpirePayment(ctx, current.ID, []string{constant.PaymentStatusSucceeded, constant.PaymentStatusFailed})
	default:
		message := err.Error()
		if len(message) > constant.SyncErrorMaxLength {
			message = message[:constant.SyncErrorMaxLength]
		}
		err = s.repository.MarkBookingSyncFailed(ctx, current.ID, message)
	}
	if err != nil {
		return model.Payment{}, err
	}
	updated, err := s.repository.GetPayment(ctx, current.ID)
	if err != nil {
		return model.Payment{}, err
	}
	if refused {
		return updated, paymentException.ErrBookingNotPayable
	}
	return updated, nil
}

// SyncBookingDecisions is the Cron job body: it retries decisions Booking has
// not acknowledged. Safe to run concurrently because Booking repeats steps.
func (s *Service) SyncBookingDecisions(ctx context.Context, limit int32) (synced, pending int, err error) {
	if limit <= 0 || limit > constant.SyncMaxLimit {
		limit = constant.SyncDefaultLimit
	}
	ids, err := s.repository.ListPendingBookingSync(ctx, limit)
	if err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		current, err := s.repository.GetPayment(ctx, id)
		if err != nil {
			return synced, pending, err
		}
		if current.BookingSync != constant.BookingSyncPending {
			continue
		}
		updated, err := s.applyToBooking(ctx, current)
		switch {
		case err != nil && !errors.Is(err, paymentException.ErrBookingNotPayable):
			return synced, pending, err
		case updated.BookingSync == constant.BookingSyncPending:
			pending++
		default:
			synced++
		}
	}
	return synced, pending, nil
}
