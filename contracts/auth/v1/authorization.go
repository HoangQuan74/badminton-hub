// Package authv1 defines the versioned JSON authorization snapshot carried by access tokens.
package authv1

const (
	SnapshotVersion     = 1
	AccessTokenIssuer   = "identity"
	AccessTokenAudience = "badminton-api"
)

type Snapshot struct {
	Version     int          `json:"version"`
	IsAdmin     bool         `json:"is_admin"`
	Roles       []string     `json:"roles"`
	Permissions []Permission `json:"permissions"`
	VenueScopes []VenueScope `json:"venue_scopes"`
}

type Permission struct {
	Module string `json:"module"`
	Path   string `json:"path"`
	Action string `json:"action"`
}

type VenueScope struct {
	OrganizationID string `json:"organization_id"`
	VenueID        string `json:"venue_id"`
	Role           string `json:"role"`
}
