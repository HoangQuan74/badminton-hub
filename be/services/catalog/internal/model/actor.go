package model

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
