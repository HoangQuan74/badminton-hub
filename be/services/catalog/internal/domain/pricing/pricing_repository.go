package pricing

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

type ReplacePricingRulesParams struct {
	VenueID         string
	OrganizationID  string
	ActorID         string
	ExpectedVersion int32
	Rules           []model.PricingRule
}

type PricingRepository interface {
	GetVenueSchedule(ctx context.Context, venueID, fromDate string) (model.VenueSchedule, error)
	ListPricingRules(ctx context.Context, venueID string) ([]model.PricingRule, error)
	// ReplacePricingRules returns ErrVersionConflict when ExpectedVersion is stale.
	ReplacePricingRules(ctx context.Context, params ReplacePricingRulesParams) error
}

type CourtReader interface {
	GetCourt(ctx context.Context, courtID string) (model.Court, error)
	ListCourts(ctx context.Context, venueID, organizationID string, activeOnly bool) ([]model.Court, error)
}
