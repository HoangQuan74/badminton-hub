// Package commission owns the platform commission rules and resolves the rule
// that applies to a venue.
package commission

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/access"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

type Service struct {
	repository CommissionRepository
	newID      func() string
}

func NewService(repository CommissionRepository, newID func() string) *Service {
	return &Service{repository: repository, newID: newID}
}

// RuleInput is the admin's full replacement of one target's rule.
type RuleInput struct {
	Scope          string
	OrganizationID string
	VenueID        string
	RateBPS        int32
	FixedFeeVND    int64
	MinFeeVND      int64
	MaxFeeVND      *int64
	Note           string
	Version        int32
}

// Preview is the split a booking of AmountVND would get today.
type Preview struct {
	Rule               model.CommissionRule
	AmountVND          int64
	PlatformFeeVND     int64
	VenueReceivableVND int64
}

// Resolve is used by holds; it carries no actor because Booking itself asks.
func (s *Service) Resolve(ctx context.Context, organizationID, venueID string) (model.CommissionRule, error) {
	return s.repository.Resolve(ctx, organizationID, venueID)
}

func (s *Service) ListRules(ctx context.Context, actor model.Actor) ([]model.CommissionRule, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	return s.repository.List(ctx)
}

func (s *Service) UpsertRule(ctx context.Context, actor model.Actor, input RuleInput) (model.CommissionRule, error) {
	if err := requireAdmin(actor); err != nil {
		return model.CommissionRule{}, err
	}
	rule, err := validRule(input)
	if err != nil {
		return model.CommissionRule{}, err
	}
	return s.repository.Upsert(ctx, UpsertParams{Rule: rule, ExpectedVersion: input.Version, ActorID: actor.ID, NewID: s.newID(), ChangeID: s.newID()})
}

func (s *Service) DeleteRule(ctx context.Context, actor model.Actor, ruleID string, version int32) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	if _, err := uuid.Parse(strings.TrimSpace(ruleID)); err != nil || version <= 0 {
		return bookingException.ErrInvalidInput
	}
	return s.repository.Delete(ctx, strings.TrimSpace(ruleID), version, actor.ID, s.newID())
}

// PreviewFee shows which rule a venue or organization gets and the split.
func (s *Service) PreviewFee(ctx context.Context, actor model.Actor, organizationID, venueID string, amount int64) (Preview, error) {
	if err := requireAdmin(actor); err != nil {
		return Preview{}, err
	}
	organizationID, venueID = strings.TrimSpace(organizationID), strings.TrimSpace(venueID)
	if amount < 0 || amount > 1_000_000_000 || !optionalUUID(organizationID) || !optionalUUID(venueID) {
		return Preview{}, bookingException.ErrInvalidInput
	}
	rule, err := s.repository.Resolve(ctx, organizationID, venueID)
	if err != nil {
		return Preview{}, err
	}
	fee, receivable := rule.Fee(amount)
	return Preview{Rule: rule, AmountVND: amount, PlatformFeeVND: fee, VenueReceivableVND: receivable}, nil
}

// VenueRule lets the venue's owner and staff see the terms they are charged.
func (s *Service) VenueRule(ctx context.Context, actor model.Actor, venueID string) (model.CommissionRule, error) {
	scope, err := access.RequireVenue(actor, strings.TrimSpace(venueID), false)
	if err != nil {
		return model.CommissionRule{}, err
	}
	return s.repository.Resolve(ctx, scope.OrganizationID, scope.VenueID)
}

func requireAdmin(actor model.Actor) error {
	if actor.ID == "" || !actor.IsAdmin {
		return bookingException.ErrForbidden
	}
	return nil
}

func validRule(input RuleInput) (model.CommissionRule, error) {
	rule := model.CommissionRule{
		Scope:          strings.ToUpper(strings.TrimSpace(input.Scope)),
		OrganizationID: strings.TrimSpace(input.OrganizationID),
		VenueID:        strings.TrimSpace(input.VenueID),
		RateBPS:        input.RateBPS,
		FixedFeeVND:    input.FixedFeeVND,
		MinFeeVND:      input.MinFeeVND,
		MaxFeeVND:      input.MaxFeeVND,
		Note:           strings.TrimSpace(input.Note),
	}
	switch rule.Scope {
	case constant.CommissionScopePlatform:
		if rule.OrganizationID != "" || rule.VenueID != "" {
			return model.CommissionRule{}, bookingException.ErrInvalidInput
		}
	case constant.CommissionScopeOrganization:
		if _, err := uuid.Parse(rule.OrganizationID); err != nil || rule.VenueID != "" {
			return model.CommissionRule{}, bookingException.ErrInvalidInput
		}
	case constant.CommissionScopeVenue:
		if _, err := uuid.Parse(rule.VenueID); err != nil || rule.OrganizationID != "" {
			return model.CommissionRule{}, bookingException.ErrInvalidInput
		}
	default:
		return model.CommissionRule{}, bookingException.ErrInvalidInput
	}
	if rule.RateBPS < 0 || rule.RateBPS > constant.CommissionRateMaxBPS || input.Version < 0 ||
		!validAmount(rule.FixedFeeVND) || !validAmount(rule.MinFeeVND) ||
		(rule.MaxFeeVND != nil && (!validAmount(*rule.MaxFeeVND) || *rule.MaxFeeVND < rule.MinFeeVND)) ||
		len([]rune(rule.Note)) > constant.CommissionNoteMaxLength {
		return model.CommissionRule{}, bookingException.ErrInvalidInput
	}
	return rule, nil
}

func validAmount(value int64) bool { return value >= 0 && value <= constant.CommissionAmountMaxVND }

func optionalUUID(value string) bool {
	if value == "" {
		return true
	}
	_, err := uuid.Parse(value)
	return err == nil
}
