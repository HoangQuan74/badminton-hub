package handler

import (
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

type catalogVenueResponse struct {
	ID             string             `json:"id"`
	OrganizationID string             `json:"organization_id"`
	Name           string             `json:"name"`
	Slug           string             `json:"slug"`
	Address        string             `json:"address"`
	Timezone       string             `json:"timezone"`
	Status         string             `json:"status"`
	Courts         []*catalogV2.Court `json:"courts"`
}

type catalogVenuesResponse struct {
	Items []catalogVenueResponse `json:"items"`
}

type catalogVenueDetailResponse struct {
	Venue catalogVenueResponse `json:"venue"`
}

func mapCatalogVenue(venue *identityV1.TenantVenue, courts []*catalogV2.Court) catalogVenueResponse {
	if courts == nil {
		courts = make([]*catalogV2.Court, 0)
	}
	return catalogVenueResponse{
		ID:             venue.GetId(),
		OrganizationID: venue.GetOrganizationId(),
		Name:           venue.GetName(),
		Slug:           venue.GetSlug(),
		Address:        venue.GetAddress(),
		Timezone:       venue.GetTimezone(),
		Status:         venue.GetStatus(),
		Courts:         courts,
	}
}
