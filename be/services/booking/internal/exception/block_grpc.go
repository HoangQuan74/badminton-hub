package exception

import (
	"errors"
	"time"

	grpcError "github.com/kainguyen/badminton-hub/be/platform/grpc/error"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/protoadapt"
)

// BlockErrorDomain scopes ErrorInfo reasons that the Gateway allowlists.
const BlockErrorDomain = "badminton.booking.block"

var blockGRPCMapper = grpcError.NewErrorMapper(
	codes.Internal,
	"booking operation failed",
	grpcError.MatchError(ErrInvalidInput, codes.InvalidArgument, ErrInvalidInput.Error()),
	grpcError.MatchError(ErrForbidden, codes.PermissionDenied, ErrForbidden.Error()),
	grpcError.MatchError(ErrNotFound, codes.NotFound, ErrNotFound.Error()),
	grpcError.MatchError(ErrBlockAlreadyReleased, codes.FailedPrecondition, ErrBlockAlreadyReleased.Error()),
	grpcError.MatchError(ErrIdempotencyKeyReused, codes.FailedPrecondition, ErrIdempotencyKeyReused.Error()),
	grpcError.MatchError(ErrDependencyUnavailable, codes.Unavailable, ErrDependencyUnavailable.Error()),
	grpcError.MatchError(ErrCourtTimeUnavailable, codes.AlreadyExists, ErrCourtTimeUnavailable.Error()),
	grpcError.MatchError(ErrBookingSlotUnavailable, codes.AlreadyExists, ErrBookingSlotUnavailable.Error()),
	grpcError.MatchError(ErrPriceNotConfigured, codes.FailedPrecondition, ErrPriceNotConfigured.Error()),
	grpcError.MatchError(ErrOutsideOperatingHours, codes.FailedPrecondition, ErrOutsideOperatingHours.Error()),
	grpcError.MatchError(ErrInvalidSlotAlignment, codes.FailedPrecondition, ErrInvalidSlotAlignment.Error()),
	grpcError.MatchError(ErrServiceCallerForbidden, codes.PermissionDenied, ErrServiceCallerForbidden.Error()),
	grpcError.MatchError(ErrBookingNotPayable, codes.FailedPrecondition, ErrBookingNotPayable.Error()),
	grpcError.MatchError(ErrVersionConflict, codes.Aborted, ErrVersionConflict.Error()),
)

var blockReasons = []struct {
	err    error
	reason string
}{
	{ErrCourtTimeUnavailable, "COURT_TIME_UNAVAILABLE"},
	{ErrIdempotencyKeyReused, "IDEMPOTENCY_KEY_REUSED"},
	{ErrBlockAlreadyReleased, "BLOCK_ALREADY_RELEASED"},
	{ErrDependencyUnavailable, "DEPENDENCY_UNAVAILABLE"},
	{ErrBookingSlotUnavailable, "BOOKING_SLOT_UNAVAILABLE"},
	{ErrPriceNotConfigured, "PRICE_NOT_CONFIGURED"},
	{ErrOutsideOperatingHours, "OUTSIDE_OPERATING_HOURS"},
	{ErrInvalidSlotAlignment, "INVALID_SLOT_ALIGNMENT"},
	{ErrBookingNotPayable, "BOOKING_NOT_PAYABLE"},
	{ErrVersionConflict, "VERSION_CONFLICT"},
}

// MapBlockError converts domain errors to gRPC status with stable reasons and,
// for overlaps, the conflicting ranges.
func MapBlockError(err error) error {
	for _, item := range blockReasons {
		if !errors.Is(err, item.err) {
			continue
		}
		details := []protoadapt.MessageV1{&errdetails.ErrorInfo{Domain: BlockErrorDomain, Reason: item.reason}}
		var conflict *CourtTimeConflictError
		if errors.As(err, &conflict) {
			ranges := make([]*bookingV1.TimeRange, 0, len(conflict.Conflicts))
			for _, item := range conflict.Conflicts {
				ranges = append(ranges, &bookingV1.TimeRange{
					Kind:     item.Kind,
					StartsAt: item.StartsAt.UTC().Format(time.RFC3339),
					EndsAt:   item.EndsAt.UTC().Format(time.RFC3339),
				})
			}
			details = append(details, protoadapt.MessageV1Of(&bookingV1.CourtTimeConflict{Ranges: ranges}))
		}
		return blockGRPCMapper.Map(grpcError.WithDetails(err, details...))
	}
	return blockGRPCMapper.Map(err)
}
