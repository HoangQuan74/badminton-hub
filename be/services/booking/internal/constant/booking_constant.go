package constant

import "time"

const (
	BookingStatusPendingPayment = "PENDING_PAYMENT"
	BookingStatusPaymentReview  = "PAYMENT_REVIEW"
	BookingStatusConfirmed      = "CONFIRMED"
	BookingStatusPaymentFailed  = "PAYMENT_FAILED"
	BookingStatusExpired        = "EXPIRED"
	BookingStatusCheckedIn      = "CHECKED_IN"
	BookingStatusCompleted      = "COMPLETED"
	BookingStatusCancelled      = "CANCELLED"

	BookingSourceOnline = "ONLINE"
	BookingSourceWalkIn = "WALK_IN"

	ActorTypeCustomer = "CUSTOMER"
	ActorTypeStaff    = "STAFF"
	ActorTypeSystem   = "SYSTEM"
	ActorTypePayment  = "PAYMENT"

	OperationCreateBookingHold = "create_booking_hold"
	JobExpireHolds             = "booking.expire_holds"

	// MVP applies one fixed cancellation policy; the code is snapshotted.
	CancellationPolicyDefault = "DEFAULT_V1"

	// Customers transfer money manually, so the hold covers the transfer and
	// the evidence upload.
	DefaultHoldTTL             = 15 * time.Minute
	BookingListDefaultLimit    = 20
	BookingListMaxLimit        = 50
	ExpireHoldsDefaultLimit    = 200
	SearchMaxVenues            = 50
	VenueStatusPublished       = "PUBLISHED"
	TransitionReasonCreated    = "hold_created"
	TransitionReasonHoldExpiry = "hold_expired"

	// Payment reasons carry the payment ID: "payment_submitted:<id>".
	TransitionReasonPaymentSubmitted = "payment_submitted"
	TransitionReasonPaymentApproved  = "payment_approved"
	TransitionReasonPaymentRejected  = "payment_rejected"
	PaymentNoteMaxLength             = 500

	EventBookingConfirmed = "booking.confirmed.v1"
	TopicBookingEvents    = "booking.events"
)
