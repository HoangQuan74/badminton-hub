// Package catalogclient reads court ownership from the Catalog service.
package catalogclient

import (
	"context"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// CourtDirectory signs a Booking service context; Catalog accepts it only for
// service RPCs, never as a tenant user.
type CourtDirectory struct {
	client  catalogV2.CatalogScheduleServiceClient
	codec   *authcontext.Codec
	timeout time.Duration
}

func NewCourtDirectory(client catalogV2.CatalogScheduleServiceClient, codec *authcontext.Codec, timeout time.Duration) *CourtDirectory {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &CourtDirectory{client: client, codec: codec, timeout: timeout}
}

func (d *CourtDirectory) GetCourtPlacement(ctx context.Context, courtID string) (model.CourtPlacement, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	ctx, err := d.codec.OutgoingContext(ctx, platformService.Booking, nil, time.Time{})
	if err != nil {
		return model.CourtPlacement{}, err
	}
	response, err := d.client.GetCourtPlacement(ctx, &catalogV2.GetCourtPlacementRequest{CourtId: courtID})
	switch status.Code(err) {
	case codes.OK:
	case codes.NotFound, codes.InvalidArgument:
		return model.CourtPlacement{}, bookingException.ErrNotFound
	case codes.FailedPrecondition:
		// The venue projection has not reached Catalog yet.
		return model.CourtPlacement{}, bookingException.ErrDependencyUnavailable
	default:
		return model.CourtPlacement{}, bookingException.ErrDependencyUnavailable
	}
	return model.CourtPlacement{
		CourtID:             response.GetCourtId(),
		VenueID:             response.GetVenueId(),
		OrganizationID:      response.GetOrganizationId(),
		CourtStatus:         response.GetCourtStatus(),
		SlotIntervalMinutes: response.GetSlotIntervalMinutes(),
		Timezone:            response.GetTimezone(),
		VenueStatus:         response.GetVenueStatus(),
	}, nil
}
