package model

import "time"

type Court struct {
	ID                  string
	VenueID             string
	OrganizationID      string
	Name                string
	Status              string
	SlotIntervalMinutes int32
	CreatedAt           time.Time
	UpdatedAt           time.Time
}
