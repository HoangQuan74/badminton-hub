package access

import (
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/constant"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

// RequireVenue enforces Catalog policy over the authenticated authorization snapshot.
func RequireVenue(actor model.Actor, venueID string, requireOwner bool) (model.VenueScope, error) {
	if actor.ID == "" || actor.IsAdmin {
		return model.VenueScope{}, catalogException.ErrForbidden
	}

	for _, scope := range actor.VenueScopes {
		if scope.VenueID != venueID || scope.OrganizationID == "" {
			continue
		}

		switch scope.Role {
		case constant.RoleTenantOwner:
			return scope, nil
		case constant.RoleTenantStaff, constant.RoleVenueStaff:
			if !requireOwner {
				return scope, nil
			}
		}
	}

	return model.VenueScope{}, catalogException.ErrForbidden
}
