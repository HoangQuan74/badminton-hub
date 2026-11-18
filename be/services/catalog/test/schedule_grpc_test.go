package test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/pricing"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	kafkaMessaging "github.com/kainguyen/badminton-hub/be/services/catalog/internal/messaging/kafka"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/helper"
	scheduleGRPC "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/schedule"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const testBookingContextSecret = "booking-context-signing-key-with-32-characters"

type scheduleServiceStub struct {
	actor model.Actor
	err   error
}

func (s *scheduleServiceStub) GetTenantSchedule(_ context.Context, actor model.Actor, venueID string) (model.VenueSchedule, error) {
	s.actor = actor
	return model.VenueSchedule{VenueID: venueID, Timezone: "Asia/Ho_Chi_Minh"}, s.err
}
func (s *scheduleServiceStub) GetPublicSchedule(_ context.Context, venueID string) (model.VenueSchedule, error) {
	return model.VenueSchedule{VenueID: venueID}, s.err
}
func (s *scheduleServiceStub) ReplaceOperatingHours(context.Context, model.Actor, string, int32, []model.OperatingDay) (model.VenueSchedule, error) {
	return model.VenueSchedule{}, s.err
}
func (s *scheduleServiceStub) CreateScheduleException(context.Context, model.Actor, string, schedule.CreateExceptionInput) (model.ScheduleException, error) {
	return model.ScheduleException{}, s.err
}
func (s *scheduleServiceStub) DeleteScheduleException(context.Context, model.Actor, string) error {
	return s.err
}

type pricingServiceStub struct {
	tenantQuotes, serviceQuotes int
}

func (*pricingServiceStub) GetTenantPricingRules(context.Context, model.Actor, string) (model.PricingRules, error) {
	return model.PricingRules{}, nil
}
func (*pricingServiceStub) ReplacePricingRules(context.Context, model.Actor, string, int32, []model.PricingRule) (model.PricingRules, error) {
	return model.PricingRules{}, catalogException.ErrPricingRuleConflict
}
func (p *pricingServiceStub) QuoteTenantPrice(context.Context, model.Actor, string, pricing.QuoteInput) (model.PriceQuote, error) {
	p.tenantQuotes++
	return model.PriceQuote{TotalVND: 1}, nil
}
func (p *pricingServiceStub) QuoteForCourt(context.Context, pricing.QuoteInput) (model.PriceQuote, error) {
	p.serviceQuotes++
	return model.PriceQuote{TotalVND: 2}, nil
}
func (*pricingServiceStub) ListPricedSlots(context.Context, pricing.SlotQuery) ([]model.VenueSlots, error) {
	return []model.VenueSlots{{VenueID: "venue"}}, nil
}
func (*pricingServiceStub) GetCourtPlacement(_ context.Context, courtID string) (model.CourtPlacement, error) {
	return model.CourtPlacement{CourtID: courtID, VenueID: "venue"}, nil
}

func newScheduleClient(t *testing.T, schedules *scheduleServiceStub, prices *pricingServiceStub) (catalogV2.CatalogScheduleServiceClient, *authcontext.Codec, *authcontext.Codec) {
	t.Helper()
	gateway, err := authcontext.NewCodec(testContextSecret, "user-gateway", "catalog")
	if err != nil {
		t.Fatal(err)
	}
	booking, err := authcontext.NewCodec(testBookingContextSecret, "booking", "catalog")
	if err != nil {
		t.Fatal(err)
	}
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpc.ChainUnaryInterceptor(authcontext.UnaryServerInterceptor(gateway, booking)))
	catalogV2.RegisterCatalogScheduleServiceServer(server, scheduleGRPC.NewScheduleServer(schedules, prices, grpcHelper.NewAuthorizer()))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient("passthrough:///catalog-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(); _ = listener.Close() })
	return catalogV2.NewCatalogScheduleServiceClient(connection), gateway, booking
}

func serviceContext(t *testing.T, codec *authcontext.Codec) context.Context {
	t.Helper()
	ctx, err := codec.OutgoingContext(context.Background(), "booking", nil, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func reasonOf(err error) string {
	for _, detail := range status.Convert(err).Details() {
		if info, ok := detail.(*errdetails.ErrorInfo); ok && info.Domain == catalogException.ScheduleErrorDomain {
			return info.Reason
		}
	}
	return ""
}

func TestScheduleGRPCSeparatesUserAndServiceCallers(t *testing.T) {
	schedules, prices := &scheduleServiceStub{}, &pricingServiceStub{}
	client, gateway, booking := newScheduleClient(t, schedules, prices)
	snapshot := authV1.Snapshot{Version: authV1.SnapshotVersion, VenueScopes: []authV1.VenueScope{{VenueID: "venue", OrganizationID: "organization", Role: "tenant_owner"}}}
	userCtx := signedCatalogContext(t, gateway, snapshot)
	bookingCtx := serviceContext(t, booking)

	if _, err := client.GetVenueSchedule(userCtx, &catalogV2.GetVenueScheduleRequest{VenueId: "venue"}); err != nil || schedules.actor.ID != "verified-user" {
		t.Fatalf("user schedule err=%v actor=%+v", err, schedules.actor)
	}
	if _, err := client.GetVenueSchedule(bookingCtx, &catalogV2.GetVenueScheduleRequest{VenueId: "venue"}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("service context acted as tenant: %v", err)
	}
	if _, err := client.GetCourtPlacement(userCtx, &catalogV2.GetCourtPlacementRequest{CourtId: "court"}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("user reached placement: %v", err)
	}
	placement, err := client.GetCourtPlacement(bookingCtx, &catalogV2.GetCourtPlacementRequest{CourtId: "court"})
	if err != nil || placement.GetVenueId() != "venue" {
		t.Fatalf("placement=%v err=%v", placement, err)
	}

	userQuote, err := client.QuotePrice(userCtx, &catalogV2.QuotePriceRequest{CourtId: "court", VenueId: "venue"})
	if err != nil || userQuote.GetTotalVnd() != 1 {
		t.Fatalf("user quote=%v err=%v", userQuote, err)
	}
	serviceQuote, err := client.QuotePrice(bookingCtx, &catalogV2.QuotePriceRequest{CourtId: "court"})
	if err != nil || serviceQuote.GetTotalVnd() != 2 || prices.tenantQuotes != 1 || prices.serviceQuotes != 1 {
		t.Fatalf("service quote=%v err=%v prices=%+v", serviceQuote, err, prices)
	}

	if _, err := client.GetPublicVenueSchedule(context.Background(), &catalogV2.GetVenueScheduleRequest{VenueId: "venue"}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unsigned public call: %v", err)
	}
}

func TestScheduleGRPCAttachesStableReasons(t *testing.T) {
	tests := []struct {
		err    error
		code   codes.Code
		reason string
	}{
		{catalogException.ErrVenueNotSynced, codes.FailedPrecondition, "VENUE_NOT_SYNCED"},
		{catalogException.ErrVersionConflict, codes.Aborted, "VERSION_CONFLICT"},
		{catalogException.ErrInvalidOperatingHours, codes.InvalidArgument, "INVALID_OPERATING_HOURS"},
		{catalogException.ErrExceptionDateExists, codes.AlreadyExists, "EXCEPTION_DATE_EXISTS"},
		{catalogException.ErrOutsideOperatingHours, codes.FailedPrecondition, "OUTSIDE_OPERATING_HOURS"},
		{catalogException.ErrForbidden, codes.PermissionDenied, ""},
		{errors.New("database exploded"), codes.Internal, ""},
	}
	for _, test := range tests {
		t.Run(test.err.Error(), func(t *testing.T) {
			client, gateway, _ := newScheduleClient(t, &scheduleServiceStub{err: test.err}, &pricingServiceStub{})
			ctx := signedCatalogContext(t, gateway, authV1.Snapshot{Version: authV1.SnapshotVersion})
			_, err := client.GetVenueSchedule(ctx, &catalogV2.GetVenueScheduleRequest{VenueId: "venue"})
			if status.Code(err) != test.code || reasonOf(err) != test.reason {
				t.Fatalf("code=%v reason=%q err=%v", status.Code(err), reasonOf(err), err)
			}
			if test.code == codes.Internal && status.Convert(err).Message() != "catalog operation failed" {
				t.Fatalf("internal detail leaked: %v", err)
			}
		})
	}

	client, gateway, _ := newScheduleClient(t, &scheduleServiceStub{}, &pricingServiceStub{})
	ctx := signedCatalogContext(t, gateway, authV1.Snapshot{Version: authV1.SnapshotVersion})
	if _, err := client.ReplacePricingRules(ctx, &catalogV2.ReplacePricingRulesRequest{VenueId: "venue"}); reasonOf(err) != "PRICING_RULE_CONFLICT" {
		t.Fatalf("pricing reason=%q", reasonOf(err))
	}
}

type projectorStub struct {
	calls int
	last  model.VenueProjection
	err   error
}

func (p *projectorStub) ApplyVenueProjection(_ context.Context, venue model.VenueProjection) (bool, error) {
	p.calls++
	p.last = venue
	return true, p.err
}

func TestVenueEventHandling(t *testing.T) {
	storage := errors.New("database down")
	tests := []struct {
		name      string
		message   string
		projector *projectorStub
		wantErr   error
		wantCalls int
	}{
		{name: "applies venue event", message: `{"event_type":"identity.venue.upserted.v1","payload":{"venue_id":"v","organization_id":"o","timezone":"Asia/Ho_Chi_Minh","status":"DRAFT","version":3}}`, projector: &projectorStub{}, wantCalls: 1},
		{name: "ignores other events", message: `{"event_type":"identity.user.created.v1","payload":{}}`, projector: &projectorStub{}},
		{name: "malformed envelope is poison", message: `not json`, projector: &projectorStub{}, wantErr: kafkaMessaging.ErrPoisonMessage},
		{name: "malformed payload is poison", message: `{"event_type":"identity.venue.upserted.v1","payload":"x"}`, projector: &projectorStub{}, wantErr: kafkaMessaging.ErrPoisonMessage},
		{name: "invalid values are poison", message: `{"event_type":"identity.venue.upserted.v1","payload":{}}`, projector: &projectorStub{err: catalogException.ErrInvalidInput}, wantErr: kafkaMessaging.ErrPoisonMessage, wantCalls: 1},
		{name: "storage failure is retried", message: `{"event_type":"identity.venue.upserted.v1","payload":{}}`, projector: &projectorStub{err: storage}, wantErr: storage, wantCalls: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := kafkaMessaging.HandleMessage(context.Background(), test.projector, []byte(test.message))
			if !errors.Is(err, test.wantErr) || test.projector.calls != test.wantCalls {
				t.Fatalf("err=%v calls=%d", err, test.projector.calls)
			}
		})
	}
	projector := tests[0].projector
	if projector.last.Version != 3 || projector.last.Timezone != "Asia/Ho_Chi_Minh" || projector.last.VenueID != "v" {
		t.Fatalf("projection=%+v", projector.last)
	}
}
