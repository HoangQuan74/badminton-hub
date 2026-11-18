package constant

const (
	CourtStatusActive   = "ACTIVE"
	CourtStatusInactive = "INACTIVE"

	CourtNameMaxBytes                     = 80
	CourtDefaultSlotIntervalMinutes int32 = 30
	CourtMinSlotIntervalMinutes     int32 = 15
	CourtMaxSlotIntervalMinutes     int32 = 180
	CourtSlotIntervalStepMinutes    int32 = 15
)
