package exception

import (
	"errors"

	grpcError "github.com/kainguyen/badminton-hub/be/platform/grpc/error"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
)

// ErrorDomain scopes ErrorInfo reasons that the Gateway allowlists.
const ErrorDomain = "badminton.payment"

var paymentGRPCMapper = grpcError.NewErrorMapper(
	codes.Internal,
	"payment operation failed",
	grpcError.MatchError(ErrInvalidInput, codes.InvalidArgument, ErrInvalidInput.Error()),
	grpcError.MatchError(ErrForbidden, codes.PermissionDenied, ErrForbidden.Error()),
	grpcError.MatchError(ErrNotFound, codes.NotFound, ErrNotFound.Error()),
	grpcError.MatchError(ErrVersionConflict, codes.Aborted, ErrVersionConflict.Error()),
	grpcError.MatchError(ErrPaymentAccountNotConfigured, codes.FailedPrecondition, ErrPaymentAccountNotConfigured.Error()),
	grpcError.MatchError(ErrBookingNotPayable, codes.FailedPrecondition, ErrBookingNotPayable.Error()),
	grpcError.MatchError(ErrEvidenceAlreadySubmitted, codes.FailedPrecondition, ErrEvidenceAlreadySubmitted.Error()),
	grpcError.MatchError(ErrPaymentNotReviewable, codes.FailedPrecondition, ErrPaymentNotReviewable.Error()),
	grpcError.MatchError(ErrImageInvalid, codes.InvalidArgument, ErrImageInvalid.Error()),
	grpcError.MatchError(ErrDependencyUnavailable, codes.Unavailable, ErrDependencyUnavailable.Error()),
)

var reasons = []struct {
	err    error
	reason string
}{
	{ErrVersionConflict, "VERSION_CONFLICT"},
	{ErrPaymentAccountNotConfigured, "PAYMENT_ACCOUNT_NOT_CONFIGURED"},
	{ErrBookingNotPayable, "BOOKING_NOT_PAYABLE"},
	{ErrEvidenceAlreadySubmitted, "EVIDENCE_ALREADY_SUBMITTED"},
	{ErrPaymentNotReviewable, "PAYMENT_NOT_REVIEWABLE"},
	{ErrImageInvalid, "IMAGE_INVALID"},
	{ErrDependencyUnavailable, "DEPENDENCY_UNAVAILABLE"},
}

// MapError converts domain errors to gRPC status with stable reasons.
func MapError(err error) error {
	for _, item := range reasons {
		if errors.Is(err, item.err) {
			return paymentGRPCMapper.Map(grpcError.WithDetails(err, &errdetails.ErrorInfo{Domain: ErrorDomain, Reason: item.reason}))
		}
	}
	return paymentGRPCMapper.Map(err)
}
