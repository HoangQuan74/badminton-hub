package identitytest

import (
	"context"
	"errors"
	"testing"

	"github.com/kainguyen/badminton-hub/be/services/identity/internal/constant"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/authorization"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

type snapshotProvider struct{}

func (snapshotProvider) FromSource(model.AuthorizationSource) (authV1.Snapshot, error) {
	return authV1.Snapshot{Version: authV1.SnapshotVersion}, nil
}

func (snapshotProvider) Snapshot(context.Context, string) (authV1.Snapshot, error) {
	return authV1.Snapshot{Version: authV1.SnapshotVersion}, nil
}

type authorizationRepository struct {
	source model.AuthorizationSource
	err    error
}

func (r *authorizationRepository) GetAuthorizationSource(context.Context, string) (model.AuthorizationSource, error) {
	return r.source, r.err
}

func TestAuthorizationSnapshotFiltersInactiveAndUnassignedMemberships(t *testing.T) {
	member := model.AuthorizationMembership{
		OrganizationID: "organization", OrganizationStatus: constant.OrganizationStatusActive,
		Role: constant.RoleVenueStaff, Status: constant.MembershipStatusActive,
		VenueID: "venue", VenueStatus: constant.VenueStatusPublished, AssignmentStatus: constant.MembershipStatusActive,
	}
	tests := []struct {
		name       string
		change     func(*model.AuthorizationMembership)
		wantScopes int
	}{
		{name: "assigned staff", change: func(*model.AuthorizationMembership) {}, wantScopes: 1},
		{name: "inactive membership", change: func(m *model.AuthorizationMembership) { m.Status = constant.MembershipStatusInactive }},
		{name: "revoked venue assignment", change: func(m *model.AuthorizationMembership) { m.AssignmentStatus = constant.MembershipStatusInactive }},
		{name: "archived venue", change: func(m *model.AuthorizationMembership) { m.VenueStatus = constant.VenueStatusArchived }},
		{name: "pending tenant", change: func(m *model.AuthorizationMembership) {
			m.OrganizationStatus = constant.OrganizationStatusPendingVerification
		}},
		{name: "owner without assignment", change: func(m *model.AuthorizationMembership) { m.Role = constant.RoleTenantOwner; m.AssignmentStatus = "" }, wantScopes: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := member
			test.change(&value)
			repository := &authorizationRepository{source: model.AuthorizationSource{Status: constant.AccountStatusActive, RoleName: value.Role, Memberships: []model.AuthorizationMembership{value}}}
			snapshot, err := authorization.NewService(repository).Snapshot(context.Background(), "user")
			if err != nil || len(snapshot.VenueScopes) != test.wantScopes {
				t.Fatalf("snapshot=%+v error=%v", snapshot, err)
			}
		})
	}
}

func TestAuthorizationSnapshotRejectsInactiveAccountAndRepositoryFailure(t *testing.T) {
	repository := &authorizationRepository{source: model.AuthorizationSource{Status: constant.AccountStatusSuspended}}
	if _, err := authorization.NewService(repository).Snapshot(context.Background(), "user"); !errors.Is(err, identityException.ErrAuthUserInactive) {
		t.Fatalf("inactive account: %v", err)
	}

	repository.err = errors.New("authorization unavailable")
	if _, err := authorization.NewService(repository).Snapshot(context.Background(), "user"); !errors.Is(err, repository.err) {
		t.Fatalf("repository failure: %v", err)
	}
}
