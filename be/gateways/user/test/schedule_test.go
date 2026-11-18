package test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/handler"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	grpcError "github.com/kainguyen/badminton-hub/be/platform/grpc/error"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/protoadapt"
)

const gatewayTestBookingSecret = "gateway-test-booking-signing-secret-with-32-characters"

type scheduleClient struct {
	catalogV2.CatalogScheduleServiceClient
	hours   *catalogV2.ReplaceOperatingHoursRequest
	rules   *catalogV2.ReplacePricingRulesRequest
	quote   *catalogV2.QuotePriceRequest
	subject string
	err     error
}

func (s *scheduleClient) GetVenueSchedule(ctx context.Context, request *catalogV2.GetVenueScheduleRequest, _ ...grpc.CallOption) (*catalogV2.VenueScheduleResponse, error) {
	claims, _ := gatewayContextClaims(ctx)
	s.subject = claims.Subject
	if s.err != nil {
		return nil, s.err
	}
	return &catalogV2.VenueScheduleResponse{Schedule: &catalogV2.VenueSchedule{
		VenueId: request.GetVenueId(), Timezone: "Asia/Ho_Chi_Minh", HoursVersion: 3, CancellationPolicyCode: "DEFAULT_V1",
		Days:       []*catalogV2.OperatingDay{{DayOfWeek: 1, OpensMinute: 360, ClosesMinute: 1440}},
		Exceptions: []*catalogV2.ScheduleException{{Id: "e1", LocalDate: "2026-12-24", IsClosed: true}, {Id: "e2", LocalDate: "2026-12-31", OpensMinute: 480, ClosesMinute: 720}},
	}}, nil
}
func (s *scheduleClient) GetPublicVenueSchedule(ctx context.Context, request *catalogV2.GetVenueScheduleRequest, opts ...grpc.CallOption) (*catalogV2.VenueScheduleResponse, error) {
	return s.GetVenueSchedule(ctx, request, opts...)
}
func (s *scheduleClient) ReplaceOperatingHours(_ context.Context, request *catalogV2.ReplaceOperatingHoursRequest, _ ...grpc.CallOption) (*catalogV2.VenueScheduleResponse, error) {
	s.hours = request
	return &catalogV2.VenueScheduleResponse{Schedule: &catalogV2.VenueSchedule{}}, s.err
}
func (s *scheduleClient) ReplacePricingRules(_ context.Context, request *catalogV2.ReplacePricingRulesRequest, _ ...grpc.CallOption) (*catalogV2.PricingRulesResponse, error) {
	s.rules = request
	if s.err != nil {
		return nil, s.err
	}
	return &catalogV2.PricingRulesResponse{PricingVersion: 2, Rules: []*catalogV2.PricingRule{{Id: "r", DayType: "WEEKDAY", StartMinute: 360, EndMinute: 1320, PricePerHourVnd: 100000}}}, nil
}
func (s *scheduleClient) QuotePrice(_ context.Context, request *catalogV2.QuotePriceRequest, _ ...grpc.CallOption) (*catalogV2.PriceQuoteResponse, error) {
	s.quote = request
	return &catalogV2.PriceQuoteResponse{TotalVnd: 150000, StartMinute: request.GetStartMinute(), EndMinute: request.GetEndMinute()}, s.err
}

type blockClient struct {
	bookingV1.BookingBlockServiceClient
	created *bookingV1.CreateCourtBlockRequest
	subject string
	err     error
}

func (b *blockClient) CreateCourtBlock(ctx context.Context, request *bookingV1.CreateCourtBlockRequest, _ ...grpc.CallOption) (*bookingV1.CourtBlockResponse, error) {
	b.created = request
	md, _ := metadata.FromOutgoingContext(ctx)
	if claims, err := signedToken.Parse(md.Get(authcontext.MetadataKey)[0], gatewayTestBookingSecret, "user-gateway", "booking"); err == nil {
		b.subject = claims.Subject
	}
	if b.err != nil {
		return nil, b.err
	}
	return &bookingV1.CourtBlockResponse{Block: &bookingV1.CourtBlock{Id: "block", StartMinute: request.GetStartMinute(), EndMinute: request.GetEndMinute(), Active: true}}, nil
}

func scheduleTestRouter(t *testing.T, schedules *scheduleClient, blocks *blockClient, venues *venueClient) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	catalogCodec, err := authcontext.NewCodec(gatewayTestContextSecret, "user-gateway", "catalog")
	if err != nil {
		t.Fatal(err)
	}
	dependencies := handler.ScheduleDependencies{Venues: venues, Schedules: schedules, CatalogCodec: catalogCodec, JWTSecret: gatewayTestJWTSecret, Timeout: 2 * time.Second}
	if blocks != nil {
		bookingCodec, err := authcontext.NewCodec(gatewayTestBookingSecret, "user-gateway", "booking")
		if err != nil {
			t.Fatal(err)
		}
		dependencies.Blocks, dependencies.BookingCodec = blocks, bookingCodec
	}
	router := gin.New()
	handler.RegisterSchedule(router, dependencies)
	return router
}

func serve(t *testing.T, router *gin.Engine, method, path, body string, headers map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	decoded := map[string]any{}
	_ = json.Unmarshal(response.Body.Bytes(), &decoded)
	return response, decoded
}

func scheduleError(domain, reason string, code codes.Code, extra ...protoadapt.MessageV1) error {
	details := append([]protoadapt.MessageV1{&errdetails.ErrorInfo{Domain: domain, Reason: reason}}, extra...)
	return grpcError.NewErrorMapper(code, "upstream secret detail").Map(grpcError.WithDetails(context.Canceled, details...))
}

func TestScheduleRoutesRequireAccessToken(t *testing.T) {
	router := scheduleTestRouter(t, &scheduleClient{}, &blockClient{}, &venueClient{})
	for _, path := range []string{"/api/v1/tenant/venues/v/operating-hours", "/api/v1/tenant/venues/v/pricing-rules", "/api/v1/tenant/venues/v/court-blocks?date=2026-12-02"} {
		if response, _ := serve(t, router, http.MethodGet, path, "", nil); response.Code != http.StatusUnauthorized {
			t.Fatalf("%s status=%d", path, response.Code)
		}
	}
}

func TestScheduleMapsLocalTimesBothWays(t *testing.T) {
	schedules := &scheduleClient{}
	router := scheduleTestRouter(t, schedules, nil, &venueClient{})
	auth := map[string]string{"Authorization": "Bearer " + gatewayAccessToken(t)}

	response, body := serve(t, router, http.MethodGet, "/api/v1/tenant/venues/venue-id/operating-hours", "", auth)
	if response.Code != http.StatusOK || schedules.subject != "verified-user" {
		t.Fatalf("status=%d subject=%s", response.Code, schedules.subject)
	}
	days := body["days"].([]any)
	exceptions := body["exceptions"].([]any)
	if days[0].(map[string]any)["closes"] != "24:00" || body["version"].(float64) != 3 || body["cancellation_policy"].(map[string]any)["code"] != "DEFAULT_V1" {
		t.Fatalf("body=%v", body)
	}
	if _, ok := exceptions[0].(map[string]any)["opens"]; ok || exceptions[1].(map[string]any)["opens"] != "08:00" {
		t.Fatalf("exceptions=%v", exceptions)
	}

	response, _ = serve(t, router, http.MethodPut, "/api/v1/tenant/venues/venue-id/operating-hours", `{"version":3,"days":[{"day_of_week":1,"opens":"06:30","closes":"24:00"}]}`, auth)
	if response.Code != http.StatusOK || schedules.hours.GetExpectedVersion() != 3 || schedules.hours.GetDays()[0].GetOpensMinute() != 390 || schedules.hours.GetDays()[0].GetClosesMinute() != 1440 {
		t.Fatalf("status=%d hours=%v", response.Code, schedules.hours)
	}
	for _, body := range []string{
		`{"days":[]}`,
		`{"version":0,"days":[{"day_of_week":1,"opens":"6:30","closes":"22:00"}]}`,
		`{"version":0,"days":[{"day_of_week":1,"opens":"06:00","closes":"24:30"}]}`,
	} {
		if response, _ := serve(t, router, http.MethodPut, "/api/v1/tenant/venues/venue-id/operating-hours", body, auth); response.Code != http.StatusBadRequest {
			t.Fatalf("body %s status=%d", body, response.Code)
		}
	}

	response, body = serve(t, router, http.MethodPut, "/api/v1/tenant/venues/venue-id/pricing-rules", `{"version":1,"rules":[{"court_id":null,"day_type":"WEEKDAY","start":"06:00","end":"22:00","price_per_hour_vnd":100000}]}`, auth)
	rule := body["rules"].([]any)[0].(map[string]any)
	if response.Code != http.StatusOK || schedules.rules.GetRules()[0].GetCourtId() != "" || rule["court_id"] != nil || rule["end"] != "22:00" {
		t.Fatalf("status=%d body=%v", response.Code, body)
	}

	response, body = serve(t, router, http.MethodPost, "/api/v1/tenant/venues/venue-id/price-quotes", `{"court_id":"c","date":"2026-12-02","start":"17:00","end":"18:00"}`, auth)
	if response.Code != http.StatusOK || schedules.quote.GetVenueId() != "venue-id" || schedules.quote.GetStartMinute() != 1020 || body["total_vnd"].(float64) != 150000 {
		t.Fatalf("status=%d quote=%v body=%v", response.Code, schedules.quote, body)
	}
}

func TestScheduleErrorsUseAllowlistedReasons(t *testing.T) {
	auth := map[string]string{"Authorization": "Bearer " + gatewayAccessToken(t)}
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{scheduleError("badminton.catalog.schedule", "VERSION_CONFLICT", codes.Aborted), http.StatusConflict, "VERSION_CONFLICT"},
		{scheduleError("badminton.catalog.schedule", "VENUE_NOT_SYNCED", codes.FailedPrecondition), http.StatusConflict, "VENUE_NOT_SYNCED"},
		{scheduleError("badminton.catalog.schedule", "PRICE_NOT_CONFIGURED", codes.FailedPrecondition), http.StatusUnprocessableEntity, "PRICE_NOT_CONFIGURED"},
		{scheduleError("badminton.catalog.schedule", "MADE_UP", codes.FailedPrecondition), http.StatusConflict, "INVALID_STATE"},
		{scheduleError("other.domain", "VERSION_CONFLICT", codes.Aborted), http.StatusConflict, "INVALID_STATE"},
		{scheduleError("x", "x", codes.PermissionDenied), http.StatusForbidden, "FORBIDDEN"},
		{scheduleError("x", "x", codes.NotFound), http.StatusNotFound, "VENUE_NOT_FOUND"},
		{scheduleError("x", "x", codes.Internal), http.StatusInternalServerError, "INTERNAL_ERROR"},
	}
	for _, test := range tests {
		t.Run(test.code, func(t *testing.T) {
			router := scheduleTestRouter(t, &scheduleClient{err: test.err}, nil, &venueClient{})
			response, body := serve(t, router, http.MethodGet, "/api/v1/tenant/venues/venue-id/operating-hours", "", auth)
			errorBody := body["error"].(map[string]any)
			if response.Code != test.status || errorBody["code"] != test.code || errorBody["message"] == "upstream secret detail" {
				t.Fatalf("status=%d body=%v", response.Code, body)
			}
		})
	}
}

func TestCourtBlockRoutes(t *testing.T) {
	auth := map[string]string{"Authorization": "Bearer " + gatewayAccessToken(t), "Idempotency-Key": "key-12345678"}
	blocks := &blockClient{}
	router := scheduleTestRouter(t, &scheduleClient{}, blocks, &venueClient{})

	response, body := serve(t, router, http.MethodPost, "/api/v1/tenant/courts/court-id/blocks", `{"date":"2026-12-03","start":"10:00","end":"12:00","reason":"MAINTENANCE"}`, auth)
	if response.Code != http.StatusCreated || blocks.subject != "verified-user" || blocks.created.GetIdempotencyKey() != "key-12345678" || blocks.created.GetStartMinute() != 600 || body["block"].(map[string]any)["end"] != "12:00" {
		t.Fatalf("status=%d created=%v body=%v", response.Code, blocks.created, body)
	}

	noKey := map[string]string{"Authorization": auth["Authorization"]}
	if response, _ := serve(t, router, http.MethodPost, "/api/v1/tenant/courts/court-id/blocks", `{"date":"2026-12-03","start":"10:00","end":"12:00","reason":"MAINTENANCE"}`, noKey); response.Code != http.StatusBadRequest {
		t.Fatalf("missing key status=%d", response.Code)
	}

	blocks.err = scheduleError("badminton.booking.block", "COURT_TIME_UNAVAILABLE", codes.AlreadyExists,
		protoadapt.MessageV1Of(&bookingV1.CourtTimeConflict{Ranges: []*bookingV1.TimeRange{{Kind: "BLOCK", StartsAt: "2026-12-03T03:00:00Z", EndsAt: "2026-12-03T05:00:00Z"}}}))
	response, body = serve(t, router, http.MethodPost, "/api/v1/tenant/courts/court-id/blocks", `{"date":"2026-12-03","start":"10:00","end":"12:00","reason":"MAINTENANCE"}`, auth)
	errorBody := body["error"].(map[string]any)
	conflicts := errorBody["details"].(map[string]any)["conflicts"].([]any)
	if response.Code != http.StatusConflict || errorBody["code"] != "COURT_TIME_UNAVAILABLE" || len(conflicts) != 1 || conflicts[0].(map[string]any)["starts_at"] != "2026-12-03T03:00:00Z" {
		t.Fatalf("status=%d body=%v", response.Code, body)
	}

	blocks.err = scheduleError("badminton.booking.block", "IDEMPOTENCY_KEY_REUSED", codes.FailedPrecondition)
	if response, _ := serve(t, router, http.MethodPost, "/api/v1/tenant/courts/court-id/blocks", `{"date":"2026-12-03","start":"10:00","end":"12:00","reason":"MAINTENANCE"}`, auth); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("reused key status=%d", response.Code)
	}

	unconfigured := scheduleTestRouter(t, &scheduleClient{}, nil, &venueClient{})
	response, body = serve(t, unconfigured, http.MethodPost, "/api/v1/tenant/courts/court-id/blocks", `{"date":"2026-12-03","start":"10:00","end":"12:00","reason":"MAINTENANCE"}`, auth)
	if response.Code != http.StatusServiceUnavailable || body["error"].(map[string]any)["code"] != "DEPENDENCY_UNAVAILABLE" {
		t.Fatalf("unconfigured status=%d body=%v", response.Code, body)
	}
}

func TestPublicOperatingHoursRequireIdentityVisibility(t *testing.T) {
	venues := &venueClient{publicErr: scheduleError("x", "x", codes.NotFound)}
	schedules := &scheduleClient{}
	router := scheduleTestRouter(t, schedules, nil, venues)
	if response, _ := serve(t, router, http.MethodGet, "/api/v1/venues/venue-id/operating-hours", "", nil); response.Code != http.StatusNotFound || schedules.subject != "" {
		t.Fatalf("hidden venue status=%d", response.Code)
	}
	venues.publicErr = nil
	if response, _ := serve(t, router, http.MethodGet, "/api/v1/venues/venue-id/operating-hours", "", nil); response.Code != http.StatusOK || schedules.subject != "user-gateway" {
		t.Fatalf("public status=%d subject=%s", response.Code, schedules.subject)
	}
}
