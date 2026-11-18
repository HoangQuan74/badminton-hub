// Package access is Payment's policy over the authenticated authorization snapshot.
package access

import (
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/constant"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
)

// RequireVenue returns the actor's scope for the venue. Owners always pass;
// tenant and venue staff pass unless requireOwner is set. Platform admins have
// no tenant scope here.
func RequireVenue(actor model.Actor, venueID string, requireOwner bool) (model.VenueScope, error) {
	if actor.ID == "" || actor.IsAdmin {
		return model.VenueScope{}, paymentException.ErrForbidden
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
	return model.VenueScope{}, paymentException.ErrForbidden
}
