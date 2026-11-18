package constant

import "time"

const (
	BookingStatusPendingPayment = "PENDING_PAYMENT"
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

	DefaultHoldTTL             = 5 * time.Minute
	BookingListDefaultLimit    = 20
	BookingListMaxLimit        = 50
	ExpireHoldsDefaultLimit    = 200
	SearchMaxVenues            = 50
	VenueStatusPublished       = "PUBLISHED"
	TransitionReasonCreated    = "hold_created"
	TransitionReasonHoldExpiry = "hold_expired"
)
