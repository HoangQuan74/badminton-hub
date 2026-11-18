package authorization

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/services/identity/internal/constant"
	identityException "github.com/kainguyen/badminton-hub/be/services/identity/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/model"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

type Service struct {
	repository AuthorizationRepository
}

func NewService(repository AuthorizationRepository) *Service {
	return &Service{repository: repository}
}

// Snapshot captures current admission and venue grants only when issuing an access token.
func (s *Service) Snapshot(ctx context.Context, principalID string) (authV1.Snapshot, error) {
	source, err := s.repository.GetAuthorizationSource(ctx, principalID)
	if err != nil {
		return authV1.Snapshot{}, err
	}

	return s.FromSource(source)
}

// FromSource applies the same policy to transaction-loaded state during refresh.
func (s *Service) FromSource(source model.AuthorizationSource) (authV1.Snapshot, error) {
	if source.Status != constant.AccountStatusActive {
		return authV1.Snapshot{}, identityException.ErrAuthUserInactive
	}

	result := authV1.Snapshot{Version: authV1.SnapshotVersion, IsAdmin: source.IsAdmin}
	if source.RoleName != "" {
		result.Roles = append(result.Roles, source.RoleName)
	}
	if source.IsAdmin {
		result.Roles = append(result.Roles, constant.RoleAdmin)
	}
	if len(result.Roles) == 0 {
		result.Roles = append(result.Roles, constant.RoleCustomer)
	}

	for _, permission := range source.Permissions {
		result.Permissions = append(result.Permissions, authV1.Permission{
			Module: permission.Module,
			Path:   permission.Path,
			Action: permission.Action,
		})
	}

	// Admin accounts do not inherit tenant portal access from incidental memberships.
	if source.IsAdmin {
		return result, nil
	}
	switch source.RoleName {
	case constant.RoleTenantOwner, constant.RoleTenantStaff, constant.RoleVenueStaff:
	default:
		return result, nil
	}

	for _, membership := range source.Memberships {
		if membership.Status != constant.MembershipStatusActive ||
			membership.Role != source.RoleName ||
			membership.OrganizationStatus != constant.OrganizationStatusActive ||
			membership.VenueID == "" || membership.VenueStatus == constant.VenueStatusArchived {
			continue
		}

		switch membership.Role {
		case constant.RoleTenantOwner, constant.RoleTenantStaff:
		case constant.RoleVenueStaff:
			if membership.AssignmentStatus != constant.MembershipStatusActive {
				continue
			}
		default:
			continue
		}

		result.VenueScopes = append(result.VenueScopes, authV1.VenueScope{
			OrganizationID: membership.OrganizationID,
			VenueID:        membership.VenueID,
			Role:           membership.Role,
		})
	}

	return result, nil
}
