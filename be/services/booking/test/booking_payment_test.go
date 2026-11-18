package test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	bookingDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/booking"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

func paymentService(stored model.Booking) (*bookingDomain.Service, *bookingRepositoryStub) {
	repository := &bookingRepositoryStub{stored: stored}
	service := bookingDomain.NewService(repository, &catalogStub{}, &commissionStub{}, 0, func() string { return "00000000-0000-4000-8000-0000000000e1" }).
		WithClock(func() time.Time { return bookingNow })
	return service, repository
}

func pendingBooking(status string, holdUntil time.Time) model.Booking {
	starts := bookingNow.Add(3 * time.Hour)
	return model.Booking{
		ID: "booking", CustomerID: "customer", OrganizationID: "org", VenueID: "venue", CourtID: "court", Status: status,
		StartsAt: starts, EndsAt: starts.Add(time.Hour), HoldExpiresAt: &holdUntil, TotalAmountVND: 120_000,
	}
}

func TestSubmitPaymentMovesLiveHoldToReview(t *testing.T) {
	service, repository := paymentService(pendingBooking("PENDING_PAYMENT", bookingNow.Add(time.Minute)))
	got, err := service.SubmitPayment(context.Background(), "booking", "customer", "payment-1")
	if err != nil || got.Status != "PAYMENT_REVIEW" || got.HoldExpiresAt == nil || !got.HoldExpiresAt.Equal(got.StartsAt) {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if repository.change.ActorType != "CUSTOMER" || repository.change.Reason != "payment_submitted:payment-1" || repository.change.ReleaseCourt {
		t.Fatalf("change=%+v", repository.change)
	}
	// Repeating it in review is a no-op.
	if again, err := service.SubmitPayment(context.Background(), "booking", "customer", "payment-1"); err != nil || again.Status != "PAYMENT_REVIEW" || repository.change != nil {
		t.Fatalf("again=%+v change=%+v err=%v", again, repository.change, err)
	}
}

func TestSubmitPaymentRejectsOtherCustomersAndDeadHolds(t *testing.T) {
	tests := []struct {
		name     string
		booking  model.Booking
		customer string
		want     error
	}{
		{"other customer", pendingBooking("PENDING_PAYMENT", bookingNow.Add(time.Minute)), "intruder", bookingException.ErrNotFound},
		{"hold expired", pendingBooking("PENDING_PAYMENT", bookingNow), "customer", bookingException.ErrBookingNotPayable},
		{"already expired", pendingBooking("EXPIRED", bookingNow.Add(time.Minute)), "customer", bookingException.ErrBookingNotPayable},
		{"already confirmed", pendingBooking("CONFIRMED", bookingNow.Add(time.Minute)), "customer", bookingException.ErrBookingNotPayable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, _ := paymentService(test.booking)
			if _, err := service.SubmitPayment(context.Background(), "booking", test.customer, "payment-1"); !errors.Is(err, test.want) {
				t.Fatalf("err=%v want %v", err, test.want)
			}
		})
	}
	service, _ := paymentService(pendingBooking("PENDING_PAYMENT", bookingNow.Add(time.Minute)))
	if _, err := service.SubmitPayment(context.Background(), "booking", "customer", " "); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("missing payment err=%v", err)
	}
}

func TestApplyPaymentDecision(t *testing.T) {
	review := pendingBooking("PAYMENT_REVIEW", bookingNow.Add(3*time.Hour))

	service, repository := paymentService(review)
	confirmed, err := service.ApplyPaymentDecision(context.Background(), bookingDomain.PaymentDecision{BookingID: "booking", PaymentID: "payment-1", Approved: true, ActorID: "staff"})
	if err != nil || confirmed.Status != "CONFIRMED" || confirmed.HoldExpiresAt != nil || repository.change.ReleaseCourt || repository.change.ActorType != "STAFF" {
		t.Fatalf("confirmed=%+v change=%+v err=%v", confirmed, repository.change, err)
	}
	event := repository.change.Event
	if event == nil || event.EventType != "booking.confirmed.v1" || event.Topic != "booking.events" || event.Key != "booking" {
		t.Fatalf("event=%+v", event)
	}
	var envelope struct {
		EventType string         `json:"event_type"`
		Payload   map[string]any `json:"payload"`
	}
	if err := json.Unmarshal(event.Payload, &envelope); err != nil || envelope.EventType != "booking.confirmed.v1" ||
		envelope.Payload["payment_id"] != "payment-1" || envelope.Payload["total_amount_vnd"] != float64(120_000) {
		t.Fatalf("envelope=%+v err=%v", envelope, err)
	}
	// Retrying the same decision is a no-op; the opposite one is refused.
	if again, err := service.ApplyPaymentDecision(context.Background(), bookingDomain.PaymentDecision{BookingID: "booking", PaymentID: "payment-1", Approved: true, ActorID: "staff"}); err != nil || again.Status != "CONFIRMED" || repository.change != nil {
		t.Fatalf("retry=%+v err=%v", again, err)
	}
	if _, err := service.ApplyPaymentDecision(context.Background(), bookingDomain.PaymentDecision{BookingID: "booking", PaymentID: "payment-1", ActorID: "staff"}); !errors.Is(err, bookingException.ErrBookingNotPayable) {
		t.Fatalf("reject after confirm err=%v", err)
	}

	service, repository = paymentService(review)
	failed, err := service.ApplyPaymentDecision(context.Background(), bookingDomain.PaymentDecision{BookingID: "booking", PaymentID: "payment-1", ActorID: "staff", Note: "no money"})
	if err != nil || failed.Status != "PAYMENT_FAILED" || !repository.change.ReleaseCourt || repository.change.Event != nil || repository.change.Reason != "payment_rejected:payment-1 no money" {
		t.Fatalf("failed=%+v change=%+v err=%v", failed, repository.change, err)
	}

	// Pending holds without evidence and reviews past the start time cannot be decided.
	for _, booking := range []model.Booking{pendingBooking("PENDING_PAYMENT", bookingNow.Add(time.Minute)), pendingBooking("PAYMENT_REVIEW", bookingNow)} {
		service, _ = paymentService(booking)
		if _, err := service.ApplyPaymentDecision(context.Background(), bookingDomain.PaymentDecision{BookingID: "booking", PaymentID: "payment-1", Approved: true, ActorID: "staff"}); !errors.Is(err, bookingException.ErrBookingNotPayable) {
			t.Fatalf("status=%s err=%v", booking.Status, err)
		}
	}
}
