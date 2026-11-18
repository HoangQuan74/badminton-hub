package constant

const (
	DayTypeWeekday = "WEEKDAY"
	DayTypeWeekend = "WEEKEND"

	ScheduleMinuteStep    int32 = 15
	ScheduleMinutesPerDay int32 = 1440

	ScheduleExceptionReasonMaxRunes       = 200
	PricingRulesMax                       = 200
	PricingPriorityMax              int32 = 100
	PricingMaxPricePerHourVND       int64 = 100_000_000

	// MVP applies one fixed cancellation policy; Booking snapshots the code.
	CancellationPolicyDefault = "DEFAULT_V1"

	VenueStatusPublished = "PUBLISHED"
	VenueStatusArchived  = "ARCHIVED"

	VenueUpsertedEventType = "identity.venue.upserted.v1"
	IdentityEventsTopic    = "identity.events"
)
