package exception

import (
	"errors"

	grpcError "github.com/kainguyen/badminton-hub/be/platform/grpc/error"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
)

// ScheduleErrorDomain scopes ErrorInfo reasons that the Gateway allowlists.
const ScheduleErrorDomain = "badminton.catalog.schedule"

var scheduleReasons = []struct {
	err    error
	reason string
}{
	{ErrVenueNotSynced, "VENUE_NOT_SYNCED"},
	{ErrVersionConflict, "VERSION_CONFLICT"},
	{ErrInvalidOperatingHours, "INVALID_OPERATING_HOURS"},
	{ErrExceptionDateExists, "EXCEPTION_DATE_EXISTS"},
	{ErrPricingRuleConflict, "PRICING_RULE_CONFLICT"},
	{ErrPriceNotConfigured, "PRICE_NOT_CONFIGURED"},
	{ErrOutsideOperatingHours, "OUTSIDE_OPERATING_HOURS"},
	{ErrInvalidSlotAlignment, "INVALID_SLOT_ALIGNMENT"},
}

var scheduleGRPCMapper = grpcError.NewErrorMapper(
	codes.Internal,
	"catalog operation failed",
	grpcError.MatchError(ErrVenueNotSynced, codes.FailedPrecondition, ErrVenueNotSynced.Error()),
	grpcError.MatchError(ErrVersionConflict, codes.Aborted, ErrVersionConflict.Error()),
	grpcError.MatchError(ErrInvalidOperatingHours, codes.InvalidArgument, ErrInvalidOperatingHours.Error()),
	grpcError.MatchError(ErrExceptionDateExists, codes.AlreadyExists, ErrExceptionDateExists.Error()),
	grpcError.MatchError(ErrPricingRuleConflict, codes.InvalidArgument, ErrPricingRuleConflict.Error()),
	grpcError.MatchError(ErrPriceNotConfigured, codes.FailedPrecondition, ErrPriceNotConfigured.Error()),
	grpcError.MatchError(ErrOutsideOperatingHours, codes.FailedPrecondition, ErrOutsideOperatingHours.Error()),
	grpcError.MatchError(ErrInvalidSlotAlignment, codes.FailedPrecondition, ErrInvalidSlotAlignment.Error()),
	grpcError.MatchError(ErrServiceCallerForbidden, codes.PermissionDenied, ErrServiceCallerForbidden.Error()),
)

// MapScheduleError attaches a stable reason for schedule/pricing errors and
// falls back to the shared Catalog mapping for everything else.
func MapScheduleError(err error) error {
	for _, item := range scheduleReasons {
		if errors.Is(err, item.err) {
			return scheduleGRPCMapper.Map(grpcError.WithDetails(err, &errdetails.ErrorInfo{Domain: ScheduleErrorDomain, Reason: item.reason}))
		}
	}
	if errors.Is(err, ErrServiceCallerForbidden) {
		return scheduleGRPCMapper.Map(err)
	}
	return GRPCMapper.Map(err)
}
