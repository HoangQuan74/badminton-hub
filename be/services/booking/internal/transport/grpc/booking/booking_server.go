package bookinggrpc

import (
	"context"
	"time"

	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/booking"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
)

type BookingService interface {
	CreateHold(ctx context.Context, actor model.Actor, input bookingDomain.CreateHoldInput) (model.Booking, bool, error)
	GetMyBooking(ctx context.Context, actor model.Actor, bookingID string) (model.Booking, error)
	ListMyBookings(ctx context.Context, actor model.Actor, limit int32, cursor string) ([]model.Booking, string, error)
	GetAvailability(ctx context.Context, venueID, localDate string, durationMinutes int32) (bookingDomain.Availability, error)
	SearchAvailability(ctx context.Context, venueIDs []string, localDate string, fromMinute, toMinute, durationMinutes int32) ([]model.VenueAvailability, error)
	ExpireHolds(ctx context.Context, limit int32) (int, bool, error)
	GetPayableBooking(ctx context.Context, bookingID string) (bookingDomain.Payable, error)
	SubmitPayment(ctx context.Context, bookingID, customerID, paymentID string) (model.Booking, error)
	ApplyPaymentDecision(ctx context.Context, input bookingDomain.PaymentDecision) (model.Booking, error)
}

type Authorizer interface {
	RequireCustomer(ctx context.Context) (model.Actor, error)
	RequireGateway(ctx context.Context) error
	RequireServiceCaller(ctx context.Context, service string) error
}

type BookingServer struct {
	bookingV1.UnimplementedBookingServiceServer
	service    BookingService
	authorizer Authorizer
}

func NewBookingServer(service BookingService, authorizer Authorizer) *BookingServer {
	return &BookingServer{service: service, authorizer: authorizer}
}

func (s *BookingServer) CreateHold(ctx context.Context, request *bookingV1.CreateHoldRequest) (*bookingV1.BookingResponse, error) {
	actor, err := s.authorizer.RequireCustomer(ctx)
	if err != nil {
		return nil, err
	}
	booking, _, err := s.service.CreateHold(ctx, actor, bookingDomain.CreateHoldInput{
		CourtID: request.GetCourtId(), LocalDate: request.GetLocalDate(), StartMinute: request.GetStartMinute(),
		EndMinute: request.GetEndMinute(), IdempotencyKey: request.GetIdempotencyKey(),
	})
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.BookingResponse{Booking: bookingMessage(booking)}, nil
}

func (s *BookingServer) GetMyBooking(ctx context.Context, request *bookingV1.GetBookingRequest) (*bookingV1.BookingResponse, error) {
	actor, err := s.authorizer.RequireCustomer(ctx)
	if err != nil {
		return nil, err
	}
	booking, err := s.service.GetMyBooking(ctx, actor, request.GetBookingId())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.BookingResponse{Booking: bookingMessage(booking)}, nil
}

func (s *BookingServer) ListMyBookings(ctx context.Context, request *bookingV1.ListMyBookingsRequest) (*bookingV1.ListBookingsResponse, error) {
	actor, err := s.authorizer.RequireCustomer(ctx)
	if err != nil {
		return nil, err
	}
	items, next, err := s.service.ListMyBookings(ctx, actor, request.GetLimit(), request.GetCursor())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	response := &bookingV1.ListBookingsResponse{Items: make([]*bookingV1.Booking, 0, len(items)), NextCursor: next}
	for _, item := range items {
		response.Items = append(response.Items, bookingMessage(item))
	}
	return response, nil
}

func (s *BookingServer) GetAvailability(ctx context.Context, request *bookingV1.GetAvailabilityRequest) (*bookingV1.AvailabilityResponse, error) {
	if err := s.authorizer.RequireGateway(ctx); err != nil {
		return nil, err
	}
	result, err := s.service.GetAvailability(ctx, request.GetVenueId(), request.GetLocalDate(), request.GetDurationMinutes())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	response := &bookingV1.AvailabilityResponse{VenueId: result.VenueID, Timezone: result.Timezone, LocalDate: result.LocalDate, Slots: make([]*bookingV1.AvailableSlot, 0, len(result.Slots))}
	for _, slot := range result.Slots {
		response.Slots = append(response.Slots, &bookingV1.AvailableSlot{
			CourtId: slot.CourtID, CourtName: slot.CourtName, StartMinute: slot.StartMinute, EndMinute: slot.EndMinute,
			StartsAt: formatTime(slot.StartsAt), EndsAt: formatTime(slot.EndsAt), TotalVnd: slot.TotalVND,
		})
	}
	return response, nil
}

func (s *BookingServer) SearchAvailability(ctx context.Context, request *bookingV1.SearchAvailabilityRequest) (*bookingV1.SearchAvailabilityResponse, error) {
	if err := s.authorizer.RequireGateway(ctx); err != nil {
		return nil, err
	}
	items, err := s.service.SearchAvailability(ctx, request.GetVenueIds(), request.GetLocalDate(), request.GetFromMinute(), request.GetToMinute(), request.GetDurationMinutes())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	response := &bookingV1.SearchAvailabilityResponse{Items: make([]*bookingV1.VenueAvailability, 0, len(items))}
	for _, item := range items {
		response.Items = append(response.Items, &bookingV1.VenueAvailability{VenueId: item.VenueID, AvailableSlots: item.AvailableSlots, MinPriceVnd: item.MinPriceVND})
	}
	return response, nil
}

func (s *BookingServer) ExpireHolds(ctx context.Context, request *bookingV1.ExpireHoldsRequest) (*bookingV1.ExpireHoldsResponse, error) {
	if err := s.authorizer.RequireServiceCaller(ctx, platformService.Cron); err != nil {
		return nil, err
	}
	expired, skipped, err := s.service.ExpireHolds(ctx, request.GetLimit())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.ExpireHoldsResponse{Expired: int32(expired), Skipped: skipped}, nil
}

func (s *BookingServer) GetPayableBooking(ctx context.Context, request *bookingV1.GetBookingRequest) (*bookingV1.PayableBookingResponse, error) {
	if err := s.authorizer.RequireServiceCaller(ctx, platformService.Payment); err != nil {
		return nil, err
	}
	result, err := s.service.GetPayableBooking(ctx, request.GetBookingId())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	response := &bookingV1.PayableBookingResponse{
		BookingId: result.Booking.ID, CustomerId: result.Booking.CustomerID, OrganizationId: result.Booking.OrganizationID,
		VenueId: result.Booking.VenueID, Status: result.Booking.Status, TotalAmountVnd: result.Booking.TotalAmountVND, Payable: result.Payable,
		Booking: bookingMessage(result.Booking),
	}
	if result.Booking.HoldExpiresAt != nil {
		response.HoldExpiresAt = formatTime(*result.Booking.HoldExpiresAt)
	}
	return response, nil
}

func (s *BookingServer) SubmitPayment(ctx context.Context, request *bookingV1.SubmitPaymentRequest) (*bookingV1.BookingResponse, error) {
	if err := s.authorizer.RequireServiceCaller(ctx, platformService.Payment); err != nil {
		return nil, err
	}
	booking, err := s.service.SubmitPayment(ctx, request.GetBookingId(), request.GetCustomerId(), request.GetPaymentId())
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.BookingResponse{Booking: bookingMessage(booking)}, nil
}

func (s *BookingServer) ApplyPaymentDecision(ctx context.Context, request *bookingV1.ApplyPaymentDecisionRequest) (*bookingV1.BookingResponse, error) {
	if err := s.authorizer.RequireServiceCaller(ctx, platformService.Payment); err != nil {
		return nil, err
	}
	booking, err := s.service.ApplyPaymentDecision(ctx, bookingDomain.PaymentDecision{
		BookingID: request.GetBookingId(), PaymentID: request.GetPaymentId(), Approved: request.GetApproved(),
		ActorID: request.GetActorId(), Note: request.GetNote(),
	})
	if err != nil {
		return nil, bookingException.MapBlockError(err)
	}
	return &bookingV1.BookingResponse{Booking: bookingMessage(booking)}, nil
}

func bookingMessage(value model.Booking) *bookingV1.Booking {
	message := &bookingV1.Booking{
		Id: value.ID, CourtId: value.CourtID, VenueId: value.VenueID, OrganizationId: value.OrganizationID,
		Status: value.Status, Source: value.Source, LocalDate: value.LocalDate, StartMinute: value.StartMinute,
		EndMinute: value.EndMinute, Timezone: value.Timezone, StartsAt: formatTime(value.StartsAt), EndsAt: formatTime(value.EndsAt),
		TotalAmountVnd: value.TotalAmountVND, CancellationPolicyCode: value.CancellationPolicyCode, CreatedAt: formatTime(value.CreatedAt),
		PlatformFeeVnd: value.PlatformFeeVND, VenueReceivableVnd: value.VenueReceivableVND,
	}
	if value.HoldExpiresAt != nil {
		message.HoldExpiresAt = formatTime(*value.HoldExpiresAt)
	}
	for _, line := range value.PriceLines {
		message.PriceLines = append(message.PriceLines, &bookingV1.PriceLine{StartMinute: line.StartMinute, EndMinute: line.EndMinute, PricePerHourVnd: line.PricePerHourVND, AmountVnd: line.AmountVND})
	}
	return message
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}
