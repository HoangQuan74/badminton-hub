// Package booking owns holds, bookings and the booking state machine.
package booking

import "github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"

// allowedTransitions is the server-owned booking state machine
// (docs/design/04-booking-state-machine.md). Creation enters PENDING_PAYMENT;
// manual transfers wait in PAYMENT_REVIEW until the venue decides.
var allowedTransitions = map[string][]string{
	constant.BookingStatusPendingPayment: {constant.BookingStatusPaymentReview, constant.BookingStatusConfirmed, constant.BookingStatusPaymentFailed, constant.BookingStatusExpired},
	constant.BookingStatusPaymentReview:  {constant.BookingStatusConfirmed, constant.BookingStatusPaymentFailed, constant.BookingStatusExpired},
	constant.BookingStatusConfirmed:      {constant.BookingStatusCheckedIn, constant.BookingStatusCancelled},
	constant.BookingStatusCheckedIn:      {constant.BookingStatusCompleted},
}

// CanTransition reports whether the state machine allows from -> to.
func CanTransition(from, to string) bool {
	for _, next := range allowedTransitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

// IsTerminal reports a state with no outgoing transition.
func IsTerminal(status string) bool {
	switch status {
	case constant.BookingStatusPaymentFailed, constant.BookingStatusExpired, constant.BookingStatusCompleted, constant.BookingStatusCancelled:
		return true
	}
	return false
}

// ReleasesCourt reports a state whose court time becomes free again.
func ReleasesCourt(status string) bool {
	switch status {
	case constant.BookingStatusPaymentFailed, constant.BookingStatusExpired, constant.BookingStatusCancelled:
		return true
	}
	return false
}
