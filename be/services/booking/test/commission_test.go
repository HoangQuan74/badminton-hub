package test

import (
	"context"
	"errors"
	"testing"
	"time"

	bookingDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/booking"
	commissionDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/commission"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

func amount(value int64) *int64 { return &value }

func TestCommissionFee(t *testing.T) {
	tests := []struct {
		name            string
		rule            model.CommissionRule
		amount          int64
		fee, receivable int64
	}{
		{name: "five percent", rule: model.CommissionRule{RateBPS: 500}, amount: 200_000, fee: 10_000, receivable: 190_000},
		{name: "rounds half up", rule: model.CommissionRule{RateBPS: 333}, amount: 150, fee: 5, receivable: 145},
		{name: "rounds down below half", rule: model.CommissionRule{RateBPS: 1}, amount: 4_999, fee: 0, receivable: 4_999},
		{name: "rate plus flat", rule: model.CommissionRule{RateBPS: 1000, FixedFeeVND: 2_000}, amount: 100_000, fee: 12_000, receivable: 88_000},
		{name: "flat only", rule: model.CommissionRule{FixedFeeVND: 5_000}, amount: 120_000, fee: 5_000, receivable: 115_000},
		{name: "capped", rule: model.CommissionRule{RateBPS: 1000, MaxFeeVND: amount(15_000)}, amount: 400_000, fee: 15_000, receivable: 385_000},
		{name: "minimum", rule: model.CommissionRule{RateBPS: 100, MinFeeVND: 3_000}, amount: 100_000, fee: 3_000, receivable: 97_000},
		{name: "never above amount", rule: model.CommissionRule{FixedFeeVND: 50_000}, amount: 30_000, fee: 30_000, receivable: 0},
		{name: "minimum above amount", rule: model.CommissionRule{MinFeeVND: 50_000}, amount: 30_000, fee: 30_000, receivable: 0},
		{name: "zero rate", rule: model.CommissionRule{}, amount: 90_000, fee: 0, receivable: 90_000},
		{name: "full rate", rule: model.CommissionRule{RateBPS: 10000}, amount: 90_000, fee: 90_000, receivable: 0},
		{name: "free booking", rule: model.CommissionRule{RateBPS: 500, FixedFeeVND: 1_000}, amount: 0, fee: 0, receivable: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fee, receivable := test.rule.Fee(test.amount)
			if fee != test.fee || receivable != test.receivable {
				t.Fatalf("fee=%d receivable=%d want %d/%d", fee, receivable, test.fee, test.receivable)
			}
		})
	}
}

// commissionRepositoryStub keeps rules by target in memory.
type commissionRepositoryStub struct {
	rules    []model.CommissionRule
	upserted []commissionDomain.UpsertParams
	deleted  []string
}

func (r *commissionRepositoryStub) Resolve(_ context.Context, organizationID, venueID string) (model.CommissionRule, error) {
	var found *model.CommissionRule
	rank := func(scope string) int { return map[string]int{"VENUE": 0, "ORGANIZATION": 1, "PLATFORM": 2}[scope] }
	for index, rule := range r.rules {
		match := rule.Scope == "PLATFORM" || (rule.Scope == "VENUE" && rule.VenueID == venueID) || (rule.Scope == "ORGANIZATION" && rule.OrganizationID == organizationID)
		if match && (found == nil || rank(rule.Scope) < rank(found.Scope)) {
			found = &r.rules[index]
		}
	}
	if found == nil {
		return model.CommissionRule{}, bookingException.ErrNotFound
	}
	return *found, nil
}

func (r *commissionRepositoryStub) List(context.Context) ([]model.CommissionRule, error) {
	return r.rules, nil
}

func (r *commissionRepositoryStub) Upsert(_ context.Context, params commissionDomain.UpsertParams) (model.CommissionRule, error) {
	r.upserted = append(r.upserted, params)
	saved := params.Rule
	saved.ID, saved.Version = params.NewID, params.ExpectedVersion+1
	return saved, nil
}

func (r *commissionRepositoryStub) Delete(_ context.Context, ruleID string, _ int32, _, _ string) error {
	r.deleted = append(r.deleted, ruleID)
	return nil
}

const (
	commissionOrganization = "00000000-0000-4000-8000-0000000000a1"
	commissionVenue        = "00000000-0000-4000-8000-0000000000b1"
	commissionOtherVenue   = "00000000-0000-4000-8000-0000000000b2"
)

func newCommissionService() (*commissionDomain.Service, *commissionRepositoryStub) {
	repository := &commissionRepositoryStub{rules: []model.CommissionRule{
		{ID: "platform", Scope: "PLATFORM", RateBPS: 500, Version: 1},
		{ID: "organization", Scope: "ORGANIZATION", OrganizationID: commissionOrganization, RateBPS: 300, Version: 2},
		{ID: "venue", Scope: "VENUE", VenueID: commissionVenue, RateBPS: 0, FixedFeeVND: 5_000, Version: 1},
	}}
	return commissionDomain.NewService(repository, func() string { return "00000000-0000-4000-8000-0000000000c1" }), repository
}

var admin = model.Actor{ID: "00000000-0000-4000-8000-0000000000ad", IsAdmin: true}

func TestCommissionRulesAreAdminOnly(t *testing.T) {
	service, repository := newCommissionService()
	ctx := context.Background()
	owner := model.Actor{ID: "owner", VenueScopes: []model.VenueScope{{OrganizationID: commissionOrganization, VenueID: commissionVenue, Role: "tenant_owner"}}}
	for _, actor := range []model.Actor{owner, {}, {ID: "x"}} {
		if _, err := service.ListRules(ctx, actor); !errors.Is(err, bookingException.ErrForbidden) {
			t.Fatalf("list as %+v err=%v", actor, err)
		}
		if _, err := service.UpsertRule(ctx, actor, commissionDomain.RuleInput{Scope: "PLATFORM", RateBPS: 100, Version: 1}); !errors.Is(err, bookingException.ErrForbidden) {
			t.Fatalf("upsert as %+v err=%v", actor, err)
		}
		if err := service.DeleteRule(ctx, actor, "00000000-0000-4000-8000-000000000001", 1); !errors.Is(err, bookingException.ErrForbidden) {
			t.Fatalf("delete as %+v err=%v", actor, err)
		}
		if _, err := service.PreviewFee(ctx, actor, "", "", 100); !errors.Is(err, bookingException.ErrForbidden) {
			t.Fatalf("preview as %+v err=%v", actor, err)
		}
	}
	if len(repository.upserted) != 0 || len(repository.deleted) != 0 {
		t.Fatal("non-admins changed rules")
	}
}

func TestCommissionRuleValidation(t *testing.T) {
	tests := []struct {
		name  string
		input commissionDomain.RuleInput
		valid bool
	}{
		{name: "platform", input: commissionDomain.RuleInput{Scope: "platform", RateBPS: 700, Version: 1}, valid: true},
		{name: "organization", input: commissionDomain.RuleInput{Scope: "ORGANIZATION", OrganizationID: commissionOrganization, RateBPS: 300, MaxFeeVND: amount(20_000)}, valid: true},
		{name: "venue flat", input: commissionDomain.RuleInput{Scope: "VENUE", VenueID: commissionVenue, FixedFeeVND: 5_000, MinFeeVND: 1_000}, valid: true},
		{name: "unknown scope", input: commissionDomain.RuleInput{Scope: "COURT", VenueID: commissionVenue}},
		{name: "platform with target", input: commissionDomain.RuleInput{Scope: "PLATFORM", VenueID: commissionVenue}},
		{name: "organization without id", input: commissionDomain.RuleInput{Scope: "ORGANIZATION"}},
		{name: "venue with organization", input: commissionDomain.RuleInput{Scope: "VENUE", VenueID: commissionVenue, OrganizationID: commissionOrganization}},
		{name: "venue bad id", input: commissionDomain.RuleInput{Scope: "VENUE", VenueID: "venue"}},
		{name: "negative rate", input: commissionDomain.RuleInput{Scope: "PLATFORM", RateBPS: -1}},
		{name: "rate above 100%", input: commissionDomain.RuleInput{Scope: "PLATFORM", RateBPS: 10001}},
		{name: "negative flat", input: commissionDomain.RuleInput{Scope: "PLATFORM", FixedFeeVND: -1}},
		{name: "huge flat", input: commissionDomain.RuleInput{Scope: "PLATFORM", FixedFeeVND: 100_000_001}},
		{name: "cap below minimum", input: commissionDomain.RuleInput{Scope: "PLATFORM", MinFeeVND: 5_000, MaxFeeVND: amount(4_000)}},
		{name: "negative version", input: commissionDomain.RuleInput{Scope: "PLATFORM", Version: -1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, repository := newCommissionService()
			_, err := service.UpsertRule(context.Background(), admin, test.input)
			if test.valid != (err == nil) || (!test.valid && !errors.Is(err, bookingException.ErrInvalidInput)) {
				t.Fatalf("err=%v valid=%v", err, test.valid)
			}
			if test.valid && (len(repository.upserted) != 1 || repository.upserted[0].ActorID != admin.ID || repository.upserted[0].Rule.Scope != "PLATFORM" && test.name == "platform") {
				t.Fatalf("upserted=%+v", repository.upserted)
			}
		})
	}
}

func TestCommissionResolutionAndPreview(t *testing.T) {
	service, _ := newCommissionService()
	ctx := context.Background()
	tests := []struct {
		organization, venue string
		rule                string
		fee                 int64
	}{
		{organization: commissionOrganization, venue: commissionVenue, rule: "venue", fee: 5_000},
		{organization: commissionOrganization, venue: commissionOtherVenue, rule: "organization", fee: 6_000},
		{organization: "", venue: "", rule: "platform", fee: 10_000},
	}
	for _, test := range tests {
		preview, err := service.PreviewFee(ctx, admin, test.organization, test.venue, 200_000)
		if err != nil || preview.Rule.ID != test.rule || preview.PlatformFeeVND != test.fee || preview.VenueReceivableVND != 200_000-test.fee {
			t.Fatalf("%s/%s preview=%+v err=%v", test.organization, test.venue, preview, err)
		}
	}
	if _, err := service.PreviewFee(ctx, admin, "bad", "", 1); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("bad id err=%v", err)
	}
	if _, err := service.PreviewFee(ctx, admin, "", "", -1); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("negative amount err=%v", err)
	}
}

func TestVenueCommissionVisibleToItsStaffOnly(t *testing.T) {
	service, _ := newCommissionService()
	ctx := context.Background()
	staff := model.Actor{ID: "staff", VenueScopes: []model.VenueScope{{OrganizationID: commissionOrganization, VenueID: commissionOtherVenue, Role: "venue_staff"}}}
	rule, err := service.VenueRule(ctx, staff, commissionOtherVenue)
	if err != nil || rule.ID != "organization" {
		t.Fatalf("rule=%+v err=%v", rule, err)
	}
	if _, err := service.VenueRule(ctx, staff, commissionVenue); !errors.Is(err, bookingException.ErrForbidden) {
		t.Fatalf("other venue err=%v", err)
	}
	if _, err := service.VenueRule(ctx, admin, commissionVenue); !errors.Is(err, bookingException.ErrForbidden) {
		t.Fatalf("admin err=%v", err)
	}
}

func TestDeleteCommissionRuleValidatesInput(t *testing.T) {
	service, repository := newCommissionService()
	if err := service.DeleteRule(context.Background(), admin, "venue", 1); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("bad id err=%v", err)
	}
	if err := service.DeleteRule(context.Background(), admin, commissionVenue, 0); !errors.Is(err, bookingException.ErrInvalidInput) {
		t.Fatalf("missing version err=%v", err)
	}
	if err := service.DeleteRule(context.Background(), admin, commissionVenue, 1); err != nil || len(repository.deleted) != 1 {
		t.Fatalf("delete err=%v deleted=%v", err, repository.deleted)
	}
}

func TestHoldFailsWithoutCommissionRule(t *testing.T) {
	repository := &bookingRepositoryStub{}
	service := bookingDomain.NewService(repository, &catalogStub{placement: publishedPlacement()}, &commissionStub{err: bookingException.ErrNotFound}, 0, func() string { return "id" }).
		WithClock(func() time.Time { return bookingNow })
	if _, _, err := service.CreateHold(context.Background(), model.Actor{ID: "customer"}, holdInput()); err == nil || len(repository.created) != 0 {
		t.Fatalf("err=%v created=%d", err, len(repository.created))
	}
}

func bookingExceptionMap(t *testing.T) error {
	t.Helper()
	return bookingException.MapBlockError(bookingException.ErrVersionConflict)
}
