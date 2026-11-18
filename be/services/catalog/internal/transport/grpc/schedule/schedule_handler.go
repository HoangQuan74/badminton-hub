package schedulegrpc

import (
	"context"

	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/pricing"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

func (s *ScheduleServer) GetVenueSchedule(ctx context.Context, request *catalogV2.GetVenueScheduleRequest) (*catalogV2.VenueScheduleResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := s.schedules.GetTenantSchedule(ctx, actor, request.GetVenueId())
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return scheduleResponse(result), nil
}

func (s *ScheduleServer) GetPublicVenueSchedule(ctx context.Context, request *catalogV2.GetVenueScheduleRequest) (*catalogV2.VenueScheduleResponse, error) {
	result, err := s.schedules.GetPublicSchedule(ctx, request.GetVenueId())
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return scheduleResponse(result), nil
}

func (s *ScheduleServer) ReplaceOperatingHours(ctx context.Context, request *catalogV2.ReplaceOperatingHoursRequest) (*catalogV2.VenueScheduleResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	days := make([]model.OperatingDay, 0, len(request.GetDays()))
	for _, day := range request.GetDays() {
		days = append(days, model.OperatingDay{DayOfWeek: day.GetDayOfWeek(), OpensMinute: day.GetOpensMinute(), ClosesMinute: day.GetClosesMinute()})
	}
	result, err := s.schedules.ReplaceOperatingHours(ctx, actor, request.GetVenueId(), request.GetExpectedVersion(), days)
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return scheduleResponse(result), nil
}

func (s *ScheduleServer) CreateScheduleException(ctx context.Context, request *catalogV2.CreateScheduleExceptionRequest) (*catalogV2.ScheduleExceptionResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := s.schedules.CreateScheduleException(ctx, actor, request.GetVenueId(), schedule.CreateExceptionInput{
		LocalDate:    request.GetLocalDate(),
		IsClosed:     request.GetIsClosed(),
		OpensMinute:  request.GetOpensMinute(),
		ClosesMinute: request.GetClosesMinute(),
		Reason:       request.GetReason(),
	})
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return &catalogV2.ScheduleExceptionResponse{Exception: exceptionMessage(result)}, nil
}

func (s *ScheduleServer) DeleteScheduleException(ctx context.Context, request *catalogV2.DeleteScheduleExceptionRequest) (*catalogV2.DeleteScheduleExceptionResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.schedules.DeleteScheduleException(ctx, actor, request.GetExceptionId()); err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return &catalogV2.DeleteScheduleExceptionResponse{}, nil
}

func (s *ScheduleServer) GetPricingRules(ctx context.Context, request *catalogV2.GetPricingRulesRequest) (*catalogV2.PricingRulesResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := s.pricing.GetTenantPricingRules(ctx, actor, request.GetVenueId())
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return pricingResponse(result), nil
}

func (s *ScheduleServer) ReplacePricingRules(ctx context.Context, request *catalogV2.ReplacePricingRulesRequest) (*catalogV2.PricingRulesResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	rules := make([]model.PricingRule, 0, len(request.GetRules()))
	for _, rule := range request.GetRules() {
		rules = append(rules, model.PricingRule{
			CourtID:         rule.GetCourtId(),
			DayType:         rule.GetDayType(),
			StartMinute:     rule.GetStartMinute(),
			EndMinute:       rule.GetEndMinute(),
			PricePerHourVND: rule.GetPricePerHourVnd(),
			Priority:        rule.GetPriority(),
		})
	}
	result, err := s.pricing.ReplacePricingRules(ctx, actor, request.GetVenueId(), request.GetExpectedVersion(), rules)
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return pricingResponse(result), nil
}

// QuotePrice serves tenant previews from the Gateway and authoritative quotes for Booking.
func (s *ScheduleServer) QuotePrice(ctx context.Context, request *catalogV2.QuotePriceRequest) (*catalogV2.PriceQuoteResponse, error) {
	input := pricing.QuoteInput{
		CourtID:     request.GetCourtId(),
		LocalDate:   request.GetLocalDate(),
		StartMinute: request.GetStartMinute(),
		EndMinute:   request.GetEndMinute(),
	}
	if err := s.authorizer.RequireServiceCaller(ctx, platformService.Booking); err == nil {
		result, err := s.pricing.QuoteForCourt(ctx, input)
		if err != nil {
			return nil, catalogException.MapScheduleError(err)
		}
		return quoteResponse(result), nil
	}

	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := s.pricing.QuoteTenantPrice(ctx, actor, request.GetVenueId(), input)
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return quoteResponse(result), nil
}

func (s *ScheduleServer) GetCourtPlacement(ctx context.Context, request *catalogV2.GetCourtPlacementRequest) (*catalogV2.CourtPlacementResponse, error) {
	if err := s.authorizer.RequireServiceCaller(ctx, platformService.Booking); err != nil {
		return nil, err
	}
	result, err := s.pricing.GetCourtPlacement(ctx, request.GetCourtId())
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	return &catalogV2.CourtPlacementResponse{
		CourtId:             result.CourtID,
		VenueId:             result.VenueID,
		OrganizationId:      result.OrganizationID,
		CourtStatus:         result.CourtStatus,
		SlotIntervalMinutes: result.SlotIntervalMinutes,
		Timezone:            result.Timezone,
		VenueStatus:         result.VenueStatus,
	}, nil
}

func (s *ScheduleServer) ListPricedSlots(ctx context.Context, request *catalogV2.ListPricedSlotsRequest) (*catalogV2.ListPricedSlotsResponse, error) {
	if err := s.authorizer.RequireServiceCaller(ctx, platformService.Booking); err != nil {
		return nil, err
	}
	items, err := s.pricing.ListPricedSlots(ctx, pricing.SlotQuery{
		VenueIDs:        request.GetVenueIds(),
		LocalDate:       request.GetLocalDate(),
		DurationMinutes: request.GetDurationMinutes(),
		FromMinute:      request.GetFromMinute(),
		ToMinute:        request.GetToMinute(),
	})
	if err != nil {
		return nil, catalogException.MapScheduleError(err)
	}
	response := &catalogV2.ListPricedSlotsResponse{Items: make([]*catalogV2.VenueSlots, 0, len(items))}
	for _, item := range items {
		venue := &catalogV2.VenueSlots{VenueId: item.VenueID, Timezone: item.Timezone, LocalDate: item.LocalDate, Slots: make([]*catalogV2.PricedSlot, 0, len(item.Slots))}
		for _, slot := range item.Slots {
			venue.Slots = append(venue.Slots, &catalogV2.PricedSlot{
				CourtId: slot.CourtID, CourtName: slot.CourtName, StartMinute: slot.StartMinute, EndMinute: slot.EndMinute,
				StartsAt: formatTime(slot.StartsAt), EndsAt: formatTime(slot.EndsAt), TotalVnd: slot.TotalVND,
			})
		}
		response.Items = append(response.Items, venue)
	}
	return response, nil
}
