package model

import "time"

// VenueProjection is Catalog's read-only copy of the Identity venue fields it needs.
type VenueProjection struct {
	VenueID        string
	OrganizationID string
	Timezone       string
	Status         string
	Version        int64
}

type VenueSchedule struct {
	VenueID        string
	OrganizationID string
	Timezone       string
	VenueStatus    string
	HoursVersion   int32
	PricingVersion int32
	Days           []OperatingDay
	Exceptions     []ScheduleException
}

// OperatingDay uses venue-local minutes of day; 0 = Sunday.
type OperatingDay struct {
	DayOfWeek    int32
	OpensMinute  int32
	ClosesMinute int32
}

type ScheduleException struct {
	ID           string
	VenueID      string
	LocalDate    string
	IsClosed     bool
	OpensMinute  int32
	ClosesMinute int32
	Reason       string
	CreatedAt    time.Time
}

type PricingRule struct {
	ID              string
	CourtID         string
	DayType         string
	StartMinute     int32
	EndMinute       int32
	PricePerHourVND int64
	Priority        int32
}

type UncoveredRange struct {
	CourtID     string
	DayType     string
	StartMinute int32
	EndMinute   int32
}

type PricingRules struct {
	VenueID   string
	Version   int32
	Rules     []PricingRule
	Uncovered []UncoveredRange
}

type PriceLine struct {
	RuleID          string
	StartMinute     int32
	EndMinute       int32
	PricePerHourVND int64
	AmountVND       int64
}

type PriceQuote struct {
	CourtID        string
	VenueID        string
	OrganizationID string
	Timezone       string
	LocalDate      string
	StartMinute    int32
	EndMinute      int32
	StartsAt       time.Time
	EndsAt         time.Time
	TotalVND       int64
	Lines          []PriceLine
	PricingVersion int32
}

type CourtPlacement struct {
	CourtID             string
	VenueID             string
	OrganizationID      string
	CourtStatus         string
	SlotIntervalMinutes int32
	Timezone            string
	VenueStatus         string
}

type PricedSlot struct {
	CourtID     string
	CourtName   string
	StartMinute int32
	EndMinute   int32
	StartsAt    time.Time
	EndsAt      time.Time
	TotalVND    int64
}

type VenueSlots struct {
	VenueID   string
	Timezone  string
	LocalDate string
	Slots     []PricedSlot
}
