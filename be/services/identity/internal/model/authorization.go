package model

type AuthorizationSource struct {
	Status      string
	IsAdmin     bool
	RoleName    string
	Memberships []AuthorizationMembership
	Permissions []Permission
}

type AuthorizationMembership struct {
	OrganizationID     string `json:"organization_id"`
	OrganizationStatus string `json:"organization_status"`
	Role               string `json:"role"`
	Status             string `json:"status"`
	VenueID            string `json:"venue_id"`
	VenueStatus        string `json:"venue_status"`
	AssignmentStatus   string `json:"assignment_status"`
}
