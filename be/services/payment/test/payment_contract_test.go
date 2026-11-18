package test

import (
	"context"
	"net"
	"testing"

	"github.com/kainguyen/badminton-hub/be/services/payment/internal/app"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// The contract is registered; business RPCs stay Unimplemented until section 5.
func TestPaymentContractIsReserved(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	app.Register(server)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient("passthrough:///payment-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	client := paymentV1.NewPaymentServiceClient(connection)
	if _, err := client.CreatePaymentIntent(context.Background(), &paymentV1.CreatePaymentIntentRequest{BookingId: "b"}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("err=%v", err)
	}
}
