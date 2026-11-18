package model

import "time"

type Actor struct {
	ID          string
	IsAdmin     bool
	VenueScopes []VenueScope
}

type VenueScope struct {
	OrganizationID string
	VenueID        string
	Role           string
}

// CourtPlacement is the owner data Catalog returns for a court.
type CourtPlacement struct {
	CourtID             string
	VenueID             string
	OrganizationID      string
	CourtStatus         string
	SlotIntervalMinutes int32
	Timezone            string
	VenueStatus         string
}

type CourtBlock struct {
	ID             string
	CourtID        string
	VenueID        string
	OrganizationID string
	StartsAt       time.Time
	EndsAt         time.Time
	LocalDate      string
	StartMinute    int32
	EndMinute      int32
	Timezone       string
	Reason         string
	Note           string
	Active         bool
	CreatedBy      string
	CreatedAt      time.Time
	ReleasedAt     *time.Time
}

// TimeRange is an active occupancy that blocked a request.
type TimeRange struct {
	Kind     string
	StartsAt time.Time
	EndsAt   time.Time
}
