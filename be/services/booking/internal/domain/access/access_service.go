// Package access is Booking's policy over the authenticated authorization snapshot.
package access

import (
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/constant"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
)

// RequireVenue returns the actor's scope for the venue. Owners always pass;
// tenant and venue staff pass unless requireOwner is set. Admins have no
// tenant scope here.
func RequireVenue(actor model.Actor, venueID string, requireOwner bool) (model.VenueScope, error) {
	if actor.ID == "" || actor.IsAdmin {
		return model.VenueScope{}, bookingException.ErrForbidden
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
	return model.VenueScope{}, bookingException.ErrForbidden
}
