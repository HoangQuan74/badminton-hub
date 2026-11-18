package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/exception"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

func (h *CatalogHandler) venueCourts(ctx context.Context, venue *identityV1.TenantVenue, public bool) ([]*catalogV2.Court, error) {
	if public {
		result, err := h.courts.ListActiveVenueCourts(ctx, &catalogV2.ListActiveVenueCourtsRequest{
			VenueId:        venue.GetId(),
			OrganizationId: venue.GetOrganizationId(),
		})
		if err != nil {
			return nil, err
		}
		return result.GetItems(), nil
	}

	result, err := h.courts.ListTenantCourts(ctx, &catalogV2.ListTenantCourtsRequest{VenueId: venue.GetId()})
	if err != nil {
		return nil, err
	}
	return result.GetItems(), nil
}

func (h *CatalogHandler) writeVenueDetail(c *gin.Context, venue *identityV1.TenantVenue, public bool) {
	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.VenueErrors)
		return
	}

	courts, err := h.venueCourts(ctx, venue, public)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.VenueErrors)
		return
	}

	c.JSON(http.StatusOK, catalogVenueDetailResponse{Venue: mapCatalogVenue(venue, courts)})
}

func (h *CatalogHandler) writeVenueList(c *gin.Context, venues []*identityV1.TenantVenue, public bool) {
	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.VenueErrors)
		return
	}

	items := make([]catalogVenueResponse, 0, len(venues))
	for _, venue := range venues {
		courts, err := h.venueCourts(ctx, venue, public)
		if err != nil {
			exception.WriteGRPC(c, nil, err, http.StatusOK, exception.VenueErrors)
			return
		}

		items = append(items, mapCatalogVenue(venue, courts))
	}

	c.JSON(http.StatusOK, catalogVenuesResponse{Items: items})
}
