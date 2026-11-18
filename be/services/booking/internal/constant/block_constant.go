package constant

const (
	RoleTenantOwner = "tenant_owner"
	RoleTenantStaff = "tenant_staff"
	RoleVenueStaff  = "venue_staff"

	OccupancyKindBlock   = "BLOCK"
	OccupancyKindBooking = "BOOKING"

	BlockReasonMaintenance = "MAINTENANCE"
	BlockReasonPrivateUse  = "PRIVATE_USE"
	BlockReasonOther       = "OTHER"

	BlockNoteMaxRunes               = 500
	IdempotencyKeyMinLength         = 8
	IdempotencyKeyMaxLength         = 128
	OperationCreateCourtBlock       = "create_court_block"
	MinuteStep                int32 = 15
	MinutesPerDay             int32 = 1440

	CourtStatusActive   = "ACTIVE"
	VenueStatusArchived = "ARCHIVED"
)
