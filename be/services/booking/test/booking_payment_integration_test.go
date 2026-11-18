package test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	bookingDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/booking"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
)

func TestManualPaymentLifecycleInPostgres(t *testing.T) {
	f := newHoldFixture(t)
	ctx := context.Background()
	staffID := uuid.NewString()

	approved, _, err := f.service.CreateHold(ctx, f.customer, f.hold(600, 660))
	if err != nil {
		t.Fatal(err)
	}
	paymentID := uuid.NewString()
	if _, err := f.service.ApplyPaymentDecision(ctx, bookingDomain.PaymentDecision{BookingID: approved.ID, PaymentID: paymentID, Approved: true, ActorID: staffID}); !errors.Is(err, bookingException.ErrBookingNotPayable) {
		t.Fatalf("decision before evidence err=%v", err)
	}
	review, err := f.service.SubmitPayment(ctx, approved.ID, f.customer.ID, paymentID)
	if err != nil || review.Status != "PAYMENT_REVIEW" || review.HoldExpiresAt == nil || !review.HoldExpiresAt.Equal(review.StartsAt) {
		t.Fatalf("review=%+v err=%v", review, err)
	}
	// The review keeps the court even after the original hold deadline.
	if _, _, err := f.service.CreateHold(ctx, f.customer, f.hold(600, 660)); !errors.Is(err, bookingException.ErrBookingSlotUnavailable) {
		t.Fatalf("hold over review err=%v", err)
	}
	if expired, _, err := f.service.ExpireHolds(ctx, 100); err != nil {
		t.Fatalf("expire err=%v count=%d", err, expired)
	}
	confirmed, err := f.service.ApplyPaymentDecision(ctx, bookingDomain.PaymentDecision{BookingID: approved.ID, PaymentID: paymentID, Approved: true, ActorID: staffID})
	if err != nil || confirmed.Status != "CONFIRMED" || confirmed.HoldExpiresAt != nil {
		t.Fatalf("confirmed=%+v err=%v", confirmed, err)
	}
	if again, err := f.service.ApplyPaymentDecision(ctx, bookingDomain.PaymentDecision{BookingID: approved.ID, PaymentID: paymentID, Approved: true, ActorID: staffID}); err != nil || again.Status != "CONFIRMED" {
		t.Fatalf("retry=%+v err=%v", again, err)
	}
	var events int
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM booking.outbox_events WHERE aggregate_id = $1 AND event_type = 'booking.confirmed.v1' AND topic = 'booking.events' AND payload->'payload'->>'payment_id' = $2`, approved.ID, paymentID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("confirmed events=%d err=%v", events, err)
	}
	var trail string
	if err := f.pool.QueryRow(ctx, `SELECT string_agg(COALESCE(from_status, '-') || '>' || to_status || ':' || actor_type, ',' ORDER BY created_at) FROM booking.booking_transitions WHERE booking_id = $1`, approved.ID).Scan(&trail); err != nil ||
		trail != "->PENDING_PAYMENT:CUSTOMER,PENDING_PAYMENT>PAYMENT_REVIEW:CUSTOMER,PAYMENT_REVIEW>CONFIRMED:STAFF" {
		t.Fatalf("trail=%s err=%v", trail, err)
	}

	// A rejection frees the court.
	rejected, _, err := f.service.CreateHold(ctx, f.customer, f.hold(720, 780))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SubmitPayment(ctx, rejected.ID, f.customer.ID, paymentID); err != nil {
		t.Fatal(err)
	}
	failed, err := f.service.ApplyPaymentDecision(ctx, bookingDomain.PaymentDecision{BookingID: rejected.ID, PaymentID: paymentID, ActorID: staffID, Note: "not received"})
	if err != nil || failed.Status != "PAYMENT_FAILED" {
		t.Fatalf("failed=%+v err=%v", failed, err)
	}
	if _, _, err := f.service.CreateHold(ctx, f.customer, f.hold(720, 780)); err != nil {
		t.Fatalf("hold after rejection err=%v", err)
	}

	// A review nobody decided before the start time expires and frees the court.
	late, _, err := f.service.CreateHold(ctx, f.customer, f.hold(840, 900))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SubmitPayment(ctx, late.ID, f.customer.ID, paymentID); err != nil {
		t.Fatal(err)
	}
	f.expireNow(t, late.ID)
	if _, _, err := f.service.ExpireHolds(ctx, 100); err != nil {
		t.Fatal(err)
	}
	expired, err := f.service.GetMyBooking(ctx, f.customer, late.ID)
	if err != nil || expired.Status != "EXPIRED" {
		t.Fatalf("late=%+v err=%v", expired, err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM booking.booking_transitions WHERE booking_id = $1 AND from_status = 'PAYMENT_REVIEW' AND to_status = 'EXPIRED'`, late.ID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("review expiry transition=%d err=%v", events, err)
	}
	if _, err := f.service.ApplyPaymentDecision(ctx, bookingDomain.PaymentDecision{BookingID: late.ID, PaymentID: paymentID, Approved: true, ActorID: staffID}); !errors.Is(err, bookingException.ErrBookingNotPayable) {
		t.Fatalf("approve after expiry err=%v", err)
	}
}
