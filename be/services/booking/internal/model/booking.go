package model

import "time"

type PriceLine struct {
	RuleID          string `json:"rule_id"`
	StartMinute     int32  `json:"start_minute"`
	EndMinute       int32  `json:"end_minute"`
	PricePerHourVND int64  `json:"price_per_hour_vnd"`
	AmountVND       int64  `json:"amount_vnd"`
}

// PriceQuote is Catalog's authoritative price for one court and time range.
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

// PricingSnapshot is stored on the booking so later price changes never apply.
type PricingSnapshot struct {
	PricingVersion int32       `json:"pricing_version"`
	TotalVND       int64       `json:"total_vnd"`
	Lines          []PriceLine `json:"lines"`
}

type Booking struct {
	ID                     string
	CourtID                string
	VenueID                string
	OrganizationID         string
	CustomerID             string
	Source                 string
	Status                 string
	Timezone               string
	LocalDate              string
	StartMinute            int32
	EndMinute              int32
	StartsAt               time.Time
	EndsAt                 time.Time
	HoldExpiresAt          *time.Time
	TotalAmountVND         int64
	PriceLines             []PriceLine
	CancellationPolicyCode string
	CreatedAt              time.Time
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

type Occupancy struct {
	VenueID  string
	CourtID  string
	StartsAt time.Time
	EndsAt   time.Time
}

type VenueAvailability struct {
	VenueID        string
	AvailableSlots int32
	MinPriceVND    int64
}
