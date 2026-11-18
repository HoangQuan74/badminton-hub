package catalogclient

import (
	"context"
	"time"

	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const catalogScheduleDomain = "badminton.catalog.schedule"

// QuotePrice returns Catalog's authoritative price; Booking never computes it.
func (d *CourtDirectory) QuotePrice(ctx context.Context, courtID, localDate string, startMinute, endMinute int32) (model.PriceQuote, error) {
	ctx, cancel, err := d.serviceContext(ctx)
	if err != nil {
		return model.PriceQuote{}, err
	}
	defer cancel()
	response, err := d.client.QuotePrice(ctx, &catalogV2.QuotePriceRequest{CourtId: courtID, LocalDate: localDate, StartMinute: startMinute, EndMinute: endMinute})
	if err != nil {
		return model.PriceQuote{}, catalogError(err)
	}
	startsAt, startErr := time.Parse(time.RFC3339, response.GetStartsAt())
	endsAt, endErr := time.Parse(time.RFC3339, response.GetEndsAt())
	if startErr != nil || endErr != nil {
		return model.PriceQuote{}, bookingException.ErrDependencyUnavailable
	}
	lines := make([]model.PriceLine, 0, len(response.GetLines()))
	for _, line := range response.GetLines() {
		lines = append(lines, model.PriceLine{RuleID: line.GetRuleId(), StartMinute: line.GetStartMinute(), EndMinute: line.GetEndMinute(), PricePerHourVND: line.GetPricePerHourVnd(), AmountVND: line.GetAmountVnd()})
	}
	return model.PriceQuote{
		CourtID: response.GetCourtId(), VenueID: response.GetVenueId(), OrganizationID: response.GetOrganizationId(),
		Timezone: response.GetTimezone(), LocalDate: response.GetLocalDate(), StartMinute: response.GetStartMinute(), EndMinute: response.GetEndMinute(),
		StartsAt: startsAt, EndsAt: endsAt, TotalVND: response.GetTotalVnd(), Lines: lines, PricingVersion: response.GetPricingVersion(),
	}, nil
}

func (d *CourtDirectory) ListPricedSlots(ctx context.Context, venueIDs []string, localDate string, durationMinutes, fromMinute, toMinute int32) ([]model.VenueSlots, error) {
	ctx, cancel, err := d.serviceContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	response, err := d.client.ListPricedSlots(ctx, &catalogV2.ListPricedSlotsRequest{VenueIds: venueIDs, LocalDate: localDate, DurationMinutes: durationMinutes, FromMinute: fromMinute, ToMinute: toMinute})
	if err != nil {
		return nil, catalogError(err)
	}
	items := make([]model.VenueSlots, 0, len(response.GetItems()))
	for _, venue := range response.GetItems() {
		item := model.VenueSlots{VenueID: venue.GetVenueId(), Timezone: venue.GetTimezone(), LocalDate: venue.GetLocalDate(), Slots: make([]model.PricedSlot, 0, len(venue.GetSlots()))}
		for _, slot := range venue.GetSlots() {
			startsAt, startErr := time.Parse(time.RFC3339, slot.GetStartsAt())
			endsAt, endErr := time.Parse(time.RFC3339, slot.GetEndsAt())
			if startErr != nil || endErr != nil {
				return nil, bookingException.ErrDependencyUnavailable
			}
			item.Slots = append(item.Slots, model.PricedSlot{CourtID: slot.GetCourtId(), CourtName: slot.GetCourtName(), StartMinute: slot.GetStartMinute(), EndMinute: slot.GetEndMinute(), StartsAt: startsAt, EndsAt: endsAt, TotalVND: slot.GetTotalVnd()})
		}
		items = append(items, item)
	}
	return items, nil
}

func (d *CourtDirectory) serviceContext(ctx context.Context) (context.Context, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	ctx, err := d.codec.OutgoingContext(ctx, platformService.Booking, nil, time.Time{})
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return ctx, cancel, nil
}

// catalogError keeps Catalog's customer-relevant reasons and hides the rest.
func catalogError(err error) error {
	value := status.Convert(err)
	for _, detail := range value.Details() {
		if info, ok := detail.(*errdetails.ErrorInfo); ok && info.Domain == catalogScheduleDomain {
			switch info.Reason {
			case "PRICE_NOT_CONFIGURED":
				return bookingException.ErrPriceNotConfigured
			case "OUTSIDE_OPERATING_HOURS":
				return bookingException.ErrOutsideOperatingHours
			case "INVALID_SLOT_ALIGNMENT":
				return bookingException.ErrInvalidSlotAlignment
			}
		}
	}
	switch value.Code() {
	case codes.NotFound:
		return bookingException.ErrNotFound
	case codes.InvalidArgument:
		return bookingException.ErrInvalidInput
	default:
		return bookingException.ErrDependencyUnavailable
	}
}
