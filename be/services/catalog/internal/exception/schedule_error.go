package exception

import "errors"

var (
	ErrVenueNotSynced         = errors.New("venue is not synchronized yet")
	ErrVersionConflict        = errors.New("schedule changed since it was read")
	ErrInvalidOperatingHours  = errors.New("invalid operating hours")
	ErrExceptionDateExists    = errors.New("schedule exception already exists for date")
	ErrPricingRuleConflict    = errors.New("pricing rules overlap with the same scope and priority")
	ErrPriceNotConfigured     = errors.New("price is not configured for the requested time")
	ErrOutsideOperatingHours  = errors.New("requested time is outside operating hours")
	ErrInvalidSlotAlignment   = errors.New("requested time does not match the court slot interval")
	ErrServiceCallerForbidden = errors.New("service caller is not allowed")
)
