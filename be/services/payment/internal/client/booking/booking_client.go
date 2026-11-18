// Package bookingclient calls Booking's payment RPCs with Payment's signed
// service context.
package bookingclient

import (
	"context"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/constant"
	paymentDomain "github.com/kainguyen/badminton-hub/be/services/payment/internal/domain/payment"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/model"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Client struct {
	client  bookingV1.BookingServiceClient
	codec   *authcontext.Codec
	timeout time.Duration
}

func New(client bookingV1.BookingServiceClient, codec *authcontext.Codec, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = constant.DefaultDependencyTimeout
	}
	return &Client{client: client, codec: codec, timeout: timeout}
}

var _ paymentDomain.BookingGateway = (*Client)(nil)

func (c *Client) context(ctx context.Context) (context.Context, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	signed, err := c.codec.OutgoingContext(ctx, platformService.Payment, nil, time.Time{})
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return signed, cancel, nil
}

func (c *Client) GetPayableBooking(ctx context.Context, bookingID string) (model.PayableBooking, error) {
	ctx, cancel, err := c.context(ctx)
	if err != nil {
		return model.PayableBooking{}, err
	}
	defer cancel()
	response, err := c.client.GetPayableBooking(ctx, &bookingV1.GetBookingRequest{BookingId: bookingID})
	if err != nil {
		return model.PayableBooking{}, bookingError(err)
	}
	booking := response.GetBooking()
	startsAt, err := time.Parse(time.RFC3339, booking.GetStartsAt())
	if err != nil {
		return model.PayableBooking{}, paymentException.ErrDependencyUnavailable
	}
	result := model.PayableBooking{
		BookingID: response.GetBookingId(), CustomerID: response.GetCustomerId(), OrganizationID: response.GetOrganizationId(),
		VenueID: response.GetVenueId(), CourtID: booking.GetCourtId(), Status: response.GetStatus(), LocalDate: booking.GetLocalDate(),
		StartMinute: booking.GetStartMinute(), EndMinute: booking.GetEndMinute(), StartsAt: startsAt,
		TotalAmountVND: response.GetTotalAmountVnd(), Payable: response.GetPayable(),
	}
	if response.GetHoldExpiresAt() != "" {
		expires, err := time.Parse(time.RFC3339, response.GetHoldExpiresAt())
		if err != nil {
			return model.PayableBooking{}, paymentException.ErrDependencyUnavailable
		}
		result.HoldExpiresAt = &expires
	}
	return result, nil
}

func (c *Client) SubmitPayment(ctx context.Context, bookingID, customerID, paymentID string) error {
	ctx, cancel, err := c.context(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	_, err = c.client.SubmitPayment(ctx, &bookingV1.SubmitPaymentRequest{BookingId: bookingID, CustomerId: customerID, PaymentId: paymentID})
	return bookingError(err)
}

func (c *Client) ApplyPaymentDecision(ctx context.Context, bookingID, paymentID string, approved bool, actorID, note string) error {
	ctx, cancel, err := c.context(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	_, err = c.client.ApplyPaymentDecision(ctx, &bookingV1.ApplyPaymentDecisionRequest{
		BookingId: bookingID, PaymentId: paymentID, Approved: approved, ActorId: actorID, Note: note,
	})
	return bookingError(err)
}

// bookingError keeps Booking's refusals distinct from retryable outages.
func bookingError(err error) error {
	switch status.Code(err) {
	case codes.OK:
		return nil
	case codes.NotFound:
		return paymentException.ErrNotFound
	case codes.FailedPrecondition:
		return paymentException.ErrBookingNotPayable
	case codes.InvalidArgument:
		return paymentException.ErrInvalidInput
	default:
		return paymentException.ErrDependencyUnavailable
	}
}
