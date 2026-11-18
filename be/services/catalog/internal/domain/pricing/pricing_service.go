package pricing

import (
	"context"
	"strings"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/access"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

type Service struct {
	repository PricingRepository
	courts     CourtReader
}

func NewService(repository PricingRepository, courts CourtReader) *Service {
	return &Service{repository: repository, courts: courts}
}

func (s *Service) GetTenantPricingRules(ctx context.Context, actor model.Actor, venueID string) (model.PricingRules, error) {
	current, err := s.requireVenue(ctx, actor, venueID, false)
	if err != nil {
		return model.PricingRules{}, err
	}
	return s.pricingRules(ctx, current)
}

func (s *Service) ReplacePricingRules(ctx context.Context, actor model.Actor, venueID string, expectedVersion int32, rules []model.PricingRule) (model.PricingRules, error) {
	if expectedVersion < 0 {
		return model.PricingRules{}, catalogException.ErrInvalidInput
	}
	current, err := s.requireVenue(ctx, actor, venueID, true)
	if err != nil {
		return model.PricingRules{}, err
	}
	courts, err := s.courts.ListCourts(ctx, current.VenueID, current.OrganizationID, false)
	if err != nil {
		return model.PricingRules{}, err
	}
	venueCourts := map[string]bool{}
	for _, court := range courts {
		venueCourts[court.ID] = true
	}

	normalized := make([]model.PricingRule, 0, len(rules))
	for _, rule := range rules {
		rule.ID = ""
		rule.CourtID = strings.TrimSpace(rule.CourtID)
		rule.DayType = strings.ToUpper(strings.TrimSpace(rule.DayType))
		normalized = append(normalized, rule)
	}
	if err := ValidateRules(normalized, venueCourts); err != nil {
		return model.PricingRules{}, err
	}

	if err := s.repository.ReplacePricingRules(ctx, ReplacePricingRulesParams{
		VenueID:         current.VenueID,
		OrganizationID:  current.OrganizationID,
		ActorID:         actor.ID,
		ExpectedVersion: expectedVersion,
		Rules:           normalized,
	}); err != nil {
		return model.PricingRules{}, err
	}

	current, err = s.repository.GetVenueSchedule(ctx, current.VenueID, "")
	if err != nil {
		return model.PricingRules{}, err
	}
	return s.pricingRules(ctx, current)
}

type QuoteInput struct {
	CourtID     string
	LocalDate   string
	StartMinute int32
	EndMinute   int32
}

// QuoteTenantPrice previews a price for staff of the court's venue.
func (s *Service) QuoteTenantPrice(ctx context.Context, actor model.Actor, venueID string, input QuoteInput) (model.PriceQuote, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.PriceQuote{}, catalogException.ErrForbidden
	}
	court, err := s.courts.GetCourt(ctx, strings.TrimSpace(input.CourtID))
	if err != nil {
		return model.PriceQuote{}, err
	}
	scope, err := access.RequireVenue(actor, court.VenueID, false)
	if err != nil || court.VenueID != venueID || scope.OrganizationID != court.OrganizationID {
		return model.PriceQuote{}, catalogException.ErrNotFound
	}
	return s.Quote(ctx, court, input)
}

// QuoteForCourt prices a court for a trusted service caller such as Booking.
func (s *Service) QuoteForCourt(ctx context.Context, input QuoteInput) (model.PriceQuote, error) {
	court, err := s.courts.GetCourt(ctx, strings.TrimSpace(input.CourtID))
	if err != nil {
		return model.PriceQuote{}, err
	}
	return s.Quote(ctx, court, input)
}

// Quote validates opening hours and slot alignment, then prices the range.
func (s *Service) Quote(ctx context.Context, court model.Court, input QuoteInput) (model.PriceQuote, error) {
	if court.Status != constant.CourtStatusActive {
		return model.PriceQuote{}, catalogException.ErrNotFound
	}
	if !schedule.ValidMinuteRange(input.StartMinute, input.EndMinute) {
		return model.PriceQuote{}, catalogException.ErrInvalidInput
	}
	base, err := s.repository.GetVenueSchedule(ctx, court.VenueID, "")
	if err != nil {
		return model.PriceQuote{}, err
	}
	if base.OrganizationID != court.OrganizationID || base.VenueStatus == constant.VenueStatusArchived {
		return model.PriceQuote{}, catalogException.ErrNotFound
	}
	location, err := schedule.LoadLocation(base.Timezone)
	if err != nil {
		return model.PriceQuote{}, err
	}
	date, err := schedule.ParseLocalDate(input.LocalDate, location)
	if err != nil {
		return model.PriceQuote{}, err
	}
	current, err := s.repository.GetVenueSchedule(ctx, court.VenueID, schedule.FormatLocalDate(date))
	if err != nil {
		return model.PriceQuote{}, err
	}

	opens, closes, open := schedule.HoursForDate(current, date)
	if !open || input.StartMinute < opens || input.EndMinute > closes {
		return model.PriceQuote{}, catalogException.ErrOutsideOperatingHours
	}
	interval := court.SlotIntervalMinutes
	if interval <= 0 {
		interval = constant.CourtDefaultSlotIntervalMinutes
	}
	if (input.StartMinute-opens)%interval != 0 || (input.EndMinute-input.StartMinute)%interval != 0 {
		return model.PriceQuote{}, catalogException.ErrInvalidSlotAlignment
	}

	rules, err := s.repository.ListPricingRules(ctx, court.VenueID)
	if err != nil {
		return model.PriceQuote{}, err
	}
	lines, total, err := PriceRange(rules, court.ID, schedule.DayType(date), input.StartMinute, input.EndMinute)
	if err != nil {
		return model.PriceQuote{}, err
	}

	return model.PriceQuote{
		CourtID:        court.ID,
		VenueID:        court.VenueID,
		OrganizationID: court.OrganizationID,
		Timezone:       current.Timezone,
		LocalDate:      schedule.FormatLocalDate(date),
		StartMinute:    input.StartMinute,
		EndMinute:      input.EndMinute,
		StartsAt:       schedule.LocalInstant(date, input.StartMinute).UTC(),
		EndsAt:         schedule.LocalInstant(date, input.EndMinute).UTC(),
		TotalVND:       total,
		Lines:          lines,
		PricingVersion: current.PricingVersion,
	}, nil
}

// GetCourtPlacement resolves a court's owner data for a trusted service caller.
func (s *Service) GetCourtPlacement(ctx context.Context, courtID string) (model.CourtPlacement, error) {
	if strings.TrimSpace(courtID) == "" {
		return model.CourtPlacement{}, catalogException.ErrInvalidInput
	}
	court, err := s.courts.GetCourt(ctx, courtID)
	if err != nil {
		return model.CourtPlacement{}, err
	}
	current, err := s.repository.GetVenueSchedule(ctx, court.VenueID, "")
	if err != nil {
		return model.CourtPlacement{}, err
	}
	if current.OrganizationID != court.OrganizationID {
		return model.CourtPlacement{}, catalogException.ErrNotFound
	}
	return model.CourtPlacement{
		CourtID:             court.ID,
		VenueID:             court.VenueID,
		OrganizationID:      court.OrganizationID,
		CourtStatus:         court.Status,
		SlotIntervalMinutes: court.SlotIntervalMinutes,
		Timezone:            current.Timezone,
		VenueStatus:         current.VenueStatus,
	}, nil
}

func (s *Service) pricingRules(ctx context.Context, current model.VenueSchedule) (model.PricingRules, error) {
	rules, err := s.repository.ListPricingRules(ctx, current.VenueID)
	if err != nil {
		return model.PricingRules{}, err
	}
	courts, err := s.courts.ListCourts(ctx, current.VenueID, current.OrganizationID, true)
	if err != nil {
		return model.PricingRules{}, err
	}
	courtIDs := make([]string, 0, len(courts))
	for _, court := range courts {
		courtIDs = append(courtIDs, court.ID)
	}
	return model.PricingRules{
		VenueID:   current.VenueID,
		Version:   current.PricingVersion,
		Rules:     rules,
		Uncovered: Uncovered(current.Days, rules, courtIDs),
	}, nil
}

func (s *Service) requireVenue(ctx context.Context, actor model.Actor, venueID string, requireOwner bool) (model.VenueSchedule, error) {
	if strings.TrimSpace(actor.ID) == "" {
		return model.VenueSchedule{}, catalogException.ErrForbidden
	}
	if strings.TrimSpace(venueID) == "" {
		return model.VenueSchedule{}, catalogException.ErrInvalidInput
	}
	scope, err := access.RequireVenue(actor, venueID, requireOwner)
	if err != nil {
		return model.VenueSchedule{}, err
	}
	current, err := s.repository.GetVenueSchedule(ctx, venueID, "")
	if err != nil {
		return model.VenueSchedule{}, err
	}
	if current.OrganizationID != scope.OrganizationID {
		return model.VenueSchedule{}, catalogException.ErrForbidden
	}
	if current.VenueStatus == constant.VenueStatusArchived {
		return model.VenueSchedule{}, catalogException.ErrNotFound
	}
	return current, nil
}
