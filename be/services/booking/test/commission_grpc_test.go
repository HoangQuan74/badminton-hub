package test

import (
	"context"
	"net"
	"testing"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	commissionGRPC "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/commission"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/helper"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const testAdminSecret = "admin-gateway-booking-signing-key-32-characters"

// newCommissionClient serves the commission RPCs behind both gateway codecs,
// as Booking does in production.
func newCommissionClient(t *testing.T) (bookingV1.BookingCommissionServiceClient, *authcontext.Codec, *authcontext.Codec, *commissionRepositoryStub) {
	t.Helper()
	userCodec, err := authcontext.NewCodec(testGatewaySecret, "user-gateway", "booking")
	if err != nil {
		t.Fatal(err)
	}
	adminCodec, err := authcontext.NewCodec(testAdminSecret, "admin-gateway", "booking")
	if err != nil {
		t.Fatal(err)
	}
	service, repository := newCommissionService()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpc.ChainUnaryInterceptor(authcontext.UnaryServerInterceptor(userCodec, adminCodec)))
	bookingV1.RegisterBookingCommissionServiceServer(server, commissionGRPC.NewCommissionServer(service, grpcHelper.NewAuthorizer()))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient("passthrough:///booking-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(); _ = listener.Close() })
	return bookingV1.NewBookingCommissionServiceClient(connection), userCodec, adminCodec, repository
}

func TestCommissionGRPCRequiresAdminGatewayAndAdminSnapshot(t *testing.T) {
	client, userCodec, adminCodec, repository := newCommissionClient(t)
	adminSnapshot := authV1.Snapshot{Version: authV1.SnapshotVersion, IsAdmin: true}

	// An admin token relayed by the User Gateway is not accepted.
	if _, err := client.ListCommissionRules(signedContext(t, userCodec, adminSnapshot), &bookingV1.ListCommissionRulesRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("user gateway err=%v", err)
	}
	if _, err := client.ListCommissionRules(signedContext(t, adminCodec, authV1.Snapshot{Version: authV1.SnapshotVersion}), &bookingV1.ListCommissionRulesRequest{}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("non-admin err=%v", err)
	}
	if _, err := client.ListCommissionRules(context.Background(), &bookingV1.ListCommissionRulesRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unsigned err=%v", err)
	}

	ctx := signedContext(t, adminCodec, adminSnapshot)
	list, err := client.ListCommissionRules(ctx, &bookingV1.ListCommissionRulesRequest{})
	if err != nil || len(list.GetItems()) != 3 || list.GetItems()[0].GetScope() != "PLATFORM" {
		t.Fatalf("list=%v err=%v", list, err)
	}
	saved, err := client.UpsertCommissionRule(ctx, &bookingV1.UpsertCommissionRuleRequest{Scope: "VENUE", VenueId: commissionVenue, RateBps: 250, HasMaxFee: true, MaxFeeVnd: 9_000, Version: 1})
	if err != nil || saved.GetRule().GetVersion() != 2 || !saved.GetRule().GetHasMaxFee() || saved.GetRule().GetMaxFeeVnd() != 9_000 ||
		repository.upserted[0].Rule.MaxFeeVND == nil || repository.upserted[0].ActorID != "verified-user" {
		t.Fatalf("saved=%v err=%v upserted=%+v", saved, err, repository.upserted)
	}
	preview, err := client.PreviewCommission(ctx, &bookingV1.PreviewCommissionRequest{OrganizationId: commissionOrganization, AmountVnd: 100_000})
	if err != nil || preview.GetPlatformFeeVnd() != 3_000 || preview.GetVenueReceivableVnd() != 97_000 || preview.GetRule().GetScope() != "ORGANIZATION" {
		t.Fatalf("preview=%v err=%v", preview, err)
	}
	_, err = client.UpsertCommissionRule(ctx, &bookingV1.UpsertCommissionRuleRequest{Scope: "PLATFORM", RateBps: 20_000})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid err=%v", err)
	}
}

func TestVenueCommissionGRPCUsesUserGatewayScopes(t *testing.T) {
	client, userCodec, adminCodec, _ := newCommissionClient(t)
	owner := authV1.Snapshot{Version: authV1.SnapshotVersion, VenueScopes: []authV1.VenueScope{{OrganizationID: commissionOrganization, VenueID: commissionVenue, Role: "tenant_owner"}}}
	rule, err := client.GetVenueCommission(signedContext(t, userCodec, owner), &bookingV1.GetVenueCommissionRequest{VenueId: commissionVenue})
	if err != nil || rule.GetRule().GetScope() != "VENUE" || rule.GetRule().GetFixedFeeVnd() != 5_000 {
		t.Fatalf("rule=%v err=%v", rule, err)
	}
	_, err = client.GetVenueCommission(signedContext(t, userCodec, owner), &bookingV1.GetVenueCommissionRequest{VenueId: commissionOtherVenue})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("other venue err=%v", err)
	}
	if _, err := client.GetVenueCommission(signedContext(t, adminCodec, owner), &bookingV1.GetVenueCommissionRequest{VenueId: commissionVenue}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("admin gateway err=%v", err)
	}
}

func TestCommissionVersionConflictReason(t *testing.T) {
	err := bookingExceptionMap(t)
	info := &errdetails.ErrorInfo{}
	for _, detail := range status.Convert(err).Details() {
		if value, ok := detail.(*errdetails.ErrorInfo); ok {
			info = value
		}
	}
	if status.Code(err) != codes.Aborted || info.GetReason() != "VERSION_CONFLICT" {
		t.Fatalf("err=%v reason=%q", err, info.GetReason())
	}
}
