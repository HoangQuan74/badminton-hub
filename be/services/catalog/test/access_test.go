package test

import (
	"context"
	"errors"
	"testing"

	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

const testContextSecret = "catalog-test-context-signing-key-with-32-characters"

func ownerActor(venueID, organizationID string) model.Actor {
	return model.Actor{ID: "owner", VenueScopes: []model.VenueScope{{
		VenueID: venueID, OrganizationID: organizationID, Role: constant.RoleTenantOwner,
	}}}
}

func TestCourtServiceRejectsCrossTenantAndUnassignedVenue(t *testing.T) {
	repository := &courtRepositoryStub{current: model.Court{ID: "court", VenueID: "venue", OrganizationID: "other-organization"}}
	service := courtDomain.NewService(repository)
	actor := ownerActor("venue", "organization")

	_, err := service.UpdateCourt(context.Background(), actor, "court", courtDomain.UpdateCourtInput{Name: "Court", SlotIntervalMinutes: 30, Status: constant.CourtStatusActive})
	if !errors.Is(err, catalogException.ErrForbidden) || repository.updateCalls != 0 {
		t.Fatalf("cross-tenant update: %v calls=%d", err, repository.updateCalls)
	}

	if _, err := service.GetTenantCourt(context.Background(), actor, "court"); !errors.Is(err, catalogException.ErrNotFound) {
		t.Fatalf("cross-tenant read: %v", err)
	}
	if _, err := service.ListTenantCourts(context.Background(), actor, "unassigned-venue"); !errors.Is(err, catalogException.ErrForbidden) || repository.listCalls != 0 {
		t.Fatalf("unassigned venue: %v", err)
	}
}

func TestCourtServiceUsesAuthenticatedScopeAndRequiresOwnerForWrites(t *testing.T) {
	repository := &courtRepositoryStub{}
	service := courtDomain.NewService(repository)
	actor := ownerActor("venue", "organization")
	actor.VenueScopes[0].Role = constant.RoleTenantStaff

	if _, err := service.ListTenantCourts(context.Background(), actor, "venue"); err != nil || repository.listOrganization != "organization" || repository.activeOnly {
		t.Fatalf("tenant staff read: %v repository=%+v", err, repository)
	}
	if _, err := service.CreateCourt(context.Background(), actor, "venue", courtDomain.CreateCourtInput{Name: "Court"}); !errors.Is(err, catalogException.ErrForbidden) || repository.createCalls != 0 {
		t.Fatalf("staff write: %v calls=%d", err, repository.createCalls)
	}
}
