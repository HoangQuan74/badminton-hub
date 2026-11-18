package test

import (
	"context"
	"net"
	"testing"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/payment/internal/transport/grpc/helper"
	paymentGRPC "github.com/kainguyen/badminton-hub/be/services/payment/internal/transport/grpc/payment"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// Only Cron may run the Booking sync, and tenant RPCs need a signed snapshot.
func TestPaymentServerRejectsWrongCallers(t *testing.T) {
	gateway, err := authcontext.NewCodec(testSecret("gateway"), platformService.UserGateway, platformService.Payment)
	if err != nil {
		t.Fatal(err)
	}
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpc.UnaryInterceptor(authcontext.UnaryServerInterceptor(gateway)))
	paymentV1.RegisterPaymentServiceServer(server, paymentGRPC.NewPaymentServer(nil, grpcHelper.NewAuthorizer()))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient("passthrough:///payment-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	client := paymentV1.NewPaymentServiceClient(connection)

	if _, err := client.ListVenuePayments(context.Background(), &paymentV1.ListVenuePaymentsRequest{VenueId: "v"}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unsigned err=%v", err)
	}
	ctx, err := gateway.OutgoingContext(context.Background(), "user-1", nil, timeZero)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.SyncBookingDecisions(ctx, &paymentV1.SyncBookingDecisionsRequest{}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("gateway calling sync err=%v", err)
	}
}
