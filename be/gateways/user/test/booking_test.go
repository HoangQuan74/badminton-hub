package test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/handler"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
)

type searchVenueClient struct {
	identityV1.IdentityVenueServiceClient
	query     string
	publicErr error
}

func (s *searchVenueClient) SearchPublicVenues(_ context.Context, request *identityV1.TenantSearchPublicVenuesRequest, _ ...grpc.CallOption) (*identityV1.TenantVenuesResponse, error) {
	s.query = request.GetQuery()
	return &identityV1.TenantVenuesResponse{Items: []*identityV1.TenantVenue{{Id: "cheap", Name: "Cheap"}, {Id: "pricey", Name: "Pricey"}, {Id: "full", Name: "Full"}}}, nil
}

func (s *searchVenueClient) GetPublicVenueByID(context.Context, *identityV1.TenantGetPublicVenueByIDRequest, ...grpc.CallOption) (*identityV1.TenantVenueResponse, error) {
	return &identityV1.TenantVenueResponse{Venue: &identityV1.TenantVenue{Id: "venue-id"}}, s.publicErr
}

type bookingClientStub struct {
	bookingV1.BookingServiceClient
	search  *bookingV1.SearchAvailabilityRequest
	hold    *bookingV1.CreateHoldRequest
	subject string
	err     error
}

func (b *bookingClientStub) SearchAvailability(_ context.Context, request *bookingV1.SearchAvailabilityRequest, _ ...grpc.CallOption) (*bookingV1.SearchAvailabilityResponse, error) {
	b.search = request
	return &bookingV1.SearchAvailabilityResponse{Items: []*bookingV1.VenueAvailability{
		{VenueId: "cheap", AvailableSlots: 3, MinPriceVnd: 80_000},
		{VenueId: "pricey", AvailableSlots: 2, MinPriceVnd: 300_000},
		{VenueId: "full", AvailableSlots: 0},
	}}, nil
}

func (b *bookingClientStub) GetAvailability(_ context.Context, request *bookingV1.GetAvailabilityRequest, _ ...grpc.CallOption) (*bookingV1.AvailabilityResponse, error) {
	return &bookingV1.AvailabilityResponse{VenueId: request.GetVenueId(), Timezone: "Asia/Ho_Chi_Minh", LocalDate: request.GetLocalDate(),
		Slots: []*bookingV1.AvailableSlot{{CourtId: "c", CourtName: "A", StartMinute: 1020, EndMinute: 1080, TotalVnd: 150_000}}}, b.err
}

func (b *bookingClientStub) CreateHold(ctx context.Context, request *bookingV1.CreateHoldRequest, _ ...grpc.CallOption) (*bookingV1.BookingResponse, error) {
	b.hold = request
	md, _ := metadata.FromOutgoingContext(ctx)
	if claims, err := signedToken.Parse(md.Get(authcontext.MetadataKey)[0], gatewayTestBookingSecret, "user-gateway", "booking"); err == nil {
		b.subject = claims.Subject
	}
	if b.err != nil {
		return nil, b.err
	}
	return &bookingV1.BookingResponse{Booking: &bookingV1.Booking{Id: "b1", Status: "PENDING_PAYMENT", StartMinute: request.GetStartMinute(), EndMinute: request.GetEndMinute(),
		HoldExpiresAt: "2026-12-02T03:05:00Z", TotalAmountVnd: 150_000, PriceLines: []*bookingV1.PriceLine{{StartMinute: 1020, EndMinute: 1080, PricePerHourVnd: 150_000, AmountVnd: 150_000}}}}, nil
}

func (b *bookingClientStub) ListMyBookings(context.Context, *bookingV1.ListMyBookingsRequest, ...grpc.CallOption) (*bookingV1.ListBookingsResponse, error) {
	return &bookingV1.ListBookingsResponse{Items: []*bookingV1.Booking{{Id: "b1", Status: "EXPIRED"}}, NextCursor: "next"}, nil
}

func bookingTestRouter(t *testing.T, venues *searchVenueClient, bookings *bookingClientStub) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dependencies := handler.BookingDependencies{Venues: venues, JWTSecret: gatewayTestJWTSecret, Timeout: 2 * time.Second}
	if bookings != nil {
		codec, err := authcontext.NewCodec(gatewayTestBookingSecret, "user-gateway", "booking")
		if err != nil {
			t.Fatal(err)
		}
		dependencies.Bookings, dependencies.BookingCodec = bookings, codec
	}
	router := gin.New()
	handler.RegisterBooking(router, dependencies)
	return router
}

func TestVenueSearchFiltersByAvailabilityAndPrice(t *testing.T) {
	venues, bookings := &searchVenueClient{}, &bookingClientStub{}
	router := bookingTestRouter(t, venues, bookings)

	response, body := serve(t, router, http.MethodGet, "/api/v1/venue-search?q=smash", "", nil)
	if response.Code != http.StatusOK || len(body["items"].([]any)) != 3 || venues.query != "smash" || bookings.search != nil {
		t.Fatalf("text-only status=%d body=%v", response.Code, body)
	}

	response, body = serve(t, router, http.MethodGet, "/api/v1/venue-search?date=2026-12-02&start=17:00&end=21:00&duration=60&max_price=200000", "", nil)
	items := body["items"].([]any)
	if response.Code != http.StatusOK || len(items) != 1 || items[0].(map[string]any)["id"] != "cheap" || items[0].(map[string]any)["min_price_vnd"].(float64) != 80_000 {
		t.Fatalf("filtered status=%d body=%v", response.Code, body)
	}
	if bookings.search.GetFromMinute() != 1020 || bookings.search.GetToMinute() != 1260 || bookings.search.GetDurationMinutes() != 60 || len(bookings.search.GetVenueIds()) != 3 {
		t.Fatalf("search request=%v", bookings.search)
	}
	for _, query := range []string{"start=25:00&date=2026-12-02", "max_price=-1", "duration=abc"} {
		if response, _ := serve(t, router, http.MethodGet, "/api/v1/venue-search?"+query, "", nil); response.Code != http.StatusBadRequest {
			t.Fatalf("%s status=%d", query, response.Code)
		}
	}
}

func TestAvailabilityAndHoldRoutes(t *testing.T) {
	venues, bookings := &searchVenueClient{}, &bookingClientStub{}
	router := bookingTestRouter(t, venues, bookings)

	response, body := serve(t, router, http.MethodGet, "/api/v1/venues/venue-id/availability?date=2026-12-02&duration=60", "", nil)
	slot := body["slots"].([]any)[0].(map[string]any)
	if response.Code != http.StatusOK || slot["start"] != "17:00" || slot["end"] != "18:00" || slot["total_vnd"].(float64) != 150_000 {
		t.Fatalf("availability status=%d body=%v", response.Code, body)
	}
	if response, _ := serve(t, router, http.MethodGet, "/api/v1/venues/venue-id/availability", "", nil); response.Code != http.StatusBadRequest {
		t.Fatalf("missing date status=%d", response.Code)
	}

	hold := `{"court_id":"c","date":"2026-12-02","start":"17:00","end":"18:00"}`
	if response, _ := serve(t, router, http.MethodPost, "/api/v1/bookings", hold, map[string]string{"Idempotency-Key": "hold-key-0001"}); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous hold status=%d", response.Code)
	}
	auth := map[string]string{"Authorization": "Bearer " + gatewayAccessToken(t)}
	if response, _ := serve(t, router, http.MethodPost, "/api/v1/bookings", hold, auth); response.Code != http.StatusBadRequest {
		t.Fatalf("missing key status=%d", response.Code)
	}
	auth["Idempotency-Key"] = "hold-key-0001"
	response, body = serve(t, router, http.MethodPost, "/api/v1/bookings", hold, auth)
	booking := body["booking"].(map[string]any)
	if response.Code != http.StatusCreated || bookings.subject != "verified-user" || bookings.hold.GetStartMinute() != 1020 ||
		booking["start"] != "17:00" || booking["hold_expires_at"] != "2026-12-02T03:05:00Z" || len(booking["price_lines"].([]any)) != 1 {
		t.Fatalf("hold status=%d body=%v", response.Code, body)
	}

	bookings.err = scheduleError("badminton.booking.block", "BOOKING_SLOT_UNAVAILABLE", codes.AlreadyExists)
	response, body = serve(t, router, http.MethodPost, "/api/v1/bookings", hold, auth)
	if response.Code != http.StatusConflict || body["error"].(map[string]any)["code"] != "BOOKING_SLOT_UNAVAILABLE" {
		t.Fatalf("taken status=%d body=%v", response.Code, body)
	}
	bookings.err = scheduleError("badminton.booking.block", "OUTSIDE_OPERATING_HOURS", codes.FailedPrecondition)
	if response, _ := serve(t, router, http.MethodPost, "/api/v1/bookings", hold, auth); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("closed status=%d", response.Code)
	}

	response, body = serve(t, router, http.MethodGet, "/api/v1/bookings", "", map[string]string{"Authorization": auth["Authorization"]})
	if response.Code != http.StatusOK || body["next_cursor"] != "next" || len(body["items"].([]any)) != 1 {
		t.Fatalf("history status=%d body=%v", response.Code, body)
	}

	unconfigured := bookingTestRouter(t, venues, nil)
	if response, _ := serve(t, unconfigured, http.MethodGet, "/api/v1/venues/venue-id/availability?date=2026-12-02", "", nil); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured status=%d", response.Code)
	}
}
