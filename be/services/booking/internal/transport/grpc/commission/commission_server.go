package commissiongrpc

import (
	"context"
	"time"

	commissionDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/commission"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
)

type CommissionService interface {
	ListRules(ctx context.Context, actor model.Actor) ([]model.CommissionRule, error)
	UpsertRule(ctx context.Context, actor model.Actor, input commissionDomain.RuleInput) (model.CommissionRule, error)
	DeleteRule(ctx context.Context, actor model.Actor, ruleID string, version int32) error
	PreviewFee(ctx context.Context, actor model.Actor, organizationID, venueID string, amount int64) (commissionDomain.Preview, error)
	VenueRule(ctx context.Context, actor model.Actor, venueID string) (model.CommissionRule, error)
}

type Authorizer interface {
	RequireAdmin(ctx context.Context) (model.Actor, error)
	RequireTenantActor(ctx context.Context) (model.Actor, error)
}

type CommissionServer struct {
	bookingV1.UnimplementedBookingCommissionServiceServer
	service    CommissionService
	authorizer Authorizer
}

func NewCommissionServer(service CommissionService, authorizer Authorizer) *CommissionServer {
	return &CommissionServer{service: service, authorizer: authorizer}
}

func (s *CommissionServer) ListCommissionRules(ctx context.Context, _ *bookingV1.ListCommissionRulesRequest) (*bookingV1.CommissionRulesResponse, error) {
	actor, err := s.authorizer.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := s.service.ListRules(ctx, actor)
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	response := &bookingV1.CommissionRulesResponse{Items: make([]*bookingV1.CommissionRule, 0, len(rules))}
	for _, rule := range rules {
		response.Items = append(response.Items, ruleMessage(rule))
	}
	return response, nil
}

func (s *CommissionServer) UpsertCommissionRule(ctx context.Context, request *bookingV1.UpsertCommissionRuleRequest) (*bookingV1.CommissionRuleResponse, error) {
	actor, err := s.authorizer.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	input := commissionDomain.RuleInput{
		Scope: request.GetScope(), OrganizationID: request.GetOrganizationId(), VenueID: request.GetVenueId(),
		RateBPS: request.GetRateBps(), FixedFeeVND: request.GetFixedFeeVnd(), MinFeeVND: request.GetMinFeeVnd(),
		Note: request.GetNote(), Version: request.GetVersion(),
	}
	if request.GetHasMaxFee() {
		maximum := request.GetMaxFeeVnd()
		input.MaxFeeVND = &maximum
	}
	rule, err := s.service.UpsertRule(ctx, actor, input)
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.CommissionRuleResponse{Rule: ruleMessage(rule)}, nil
}

func (s *CommissionServer) DeleteCommissionRule(ctx context.Context, request *bookingV1.DeleteCommissionRuleRequest) (*bookingV1.DeleteCommissionRuleResponse, error) {
	actor, err := s.authorizer.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.service.DeleteRule(ctx, actor, request.GetRuleId(), request.GetVersion()); err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.DeleteCommissionRuleResponse{}, nil
}

func (s *CommissionServer) PreviewCommission(ctx context.Context, request *bookingV1.PreviewCommissionRequest) (*bookingV1.CommissionPreviewResponse, error) {
	actor, err := s.authorizer.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	preview, err := s.service.PreviewFee(ctx, actor, request.GetOrganizationId(), request.GetVenueId(), request.GetAmountVnd())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.CommissionPreviewResponse{
		Rule: ruleMessage(preview.Rule), AmountVnd: preview.AmountVND,
		PlatformFeeVnd: preview.PlatformFeeVND, VenueReceivableVnd: preview.VenueReceivableVND,
	}, nil
}

func (s *CommissionServer) GetVenueCommission(ctx context.Context, request *bookingV1.GetVenueCommissionRequest) (*bookingV1.CommissionRuleResponse, error) {
	actor, err := s.authorizer.RequireTenantActor(ctx)
	if err != nil {
		return nil, err
	}
	rule, err := s.service.VenueRule(ctx, actor, request.GetVenueId())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.CommissionRuleResponse{Rule: ruleMessage(rule)}, nil
}

func ruleMessage(rule model.CommissionRule) *bookingV1.CommissionRule {
	message := &bookingV1.CommissionRule{
		Id: rule.ID, Scope: rule.Scope, OrganizationId: rule.OrganizationID, VenueId: rule.VenueID,
		RateBps: rule.RateBPS, FixedFeeVnd: rule.FixedFeeVND, MinFeeVnd: rule.MinFeeVND, Note: rule.Note,
		Version: rule.Version, UpdatedBy: rule.UpdatedBy, UpdatedAt: rule.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if rule.MaxFeeVND != nil {
		message.HasMaxFee, message.MaxFeeVnd = true, *rule.MaxFeeVND
	}
	return message
}
