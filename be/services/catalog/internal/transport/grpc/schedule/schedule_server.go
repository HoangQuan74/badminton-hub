package schedulegrpc

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/pricing"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/helper"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
)

type ScheduleService interface {
	GetTenantSchedule(ctx context.Context, actor model.Actor, venueID string) (model.VenueSchedule, error)
	GetPublicSchedule(ctx context.Context, venueID string) (model.VenueSchedule, error)
	ReplaceOperatingHours(ctx context.Context, actor model.Actor, venueID string, expectedVersion int32, days []model.OperatingDay) (model.VenueSchedule, error)
	CreateScheduleException(ctx context.Context, actor model.Actor, venueID string, input schedule.CreateExceptionInput) (model.ScheduleException, error)
	DeleteScheduleException(ctx context.Context, actor model.Actor, exceptionID string) error
}

type PricingService interface {
	GetTenantPricingRules(ctx context.Context, actor model.Actor, venueID string) (model.PricingRules, error)
	ReplacePricingRules(ctx context.Context, actor model.Actor, venueID string, expectedVersion int32, rules []model.PricingRule) (model.PricingRules, error)
	QuoteTenantPrice(ctx context.Context, actor model.Actor, venueID string, input pricing.QuoteInput) (model.PriceQuote, error)
	QuoteForCourt(ctx context.Context, input pricing.QuoteInput) (model.PriceQuote, error)
	GetCourtPlacement(ctx context.Context, courtID string) (model.CourtPlacement, error)
	ListPricedSlots(ctx context.Context, query pricing.SlotQuery) ([]model.VenueSlots, error)
}

type Authorizer interface {
	grpcHelper.TenantAuthorizer
	grpcHelper.ServiceAuthorizer
}

type ScheduleServer struct {
	catalogV2.UnimplementedCatalogScheduleServiceServer
	schedules  ScheduleService
	pricing    PricingService
	authorizer Authorizer
}

func NewScheduleServer(schedules ScheduleService, pricing PricingService, authorizer Authorizer) *ScheduleServer {
	return &ScheduleServer{schedules: schedules, pricing: pricing, authorizer: authorizer}
}
