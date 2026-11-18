package test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	blockDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/block"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/model"
	blockGRPC "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/block"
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

const testGatewaySecret = "gateway-booking-signing-key-with-32-characters"

type blockServiceStub struct {
	actor model.Actor
	err   error
}

func (s *blockServiceStub) CreateBlock(_ context.Context, actor model.Actor, input blockDomain.CreateBlockInput) (model.CourtBlock, bool, error) {
	s.actor = actor
	return model.CourtBlock{ID: "block", CourtID: input.CourtID, StartsAt: time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC)}, false, s.err
}
func (s *blockServiceStub) ListBlocks(context.Context, model.Actor, string, string) ([]model.CourtBlock, error) {
	return []model.CourtBlock{{ID: "a"}}, s.err
}
func (s *blockServiceStub) ReleaseBlock(context.Context, model.Actor, string) (model.CourtBlock, error) {
	return model.CourtBlock{}, s.err
}

func newBlockClient(t *testing.T, service *blockServiceStub) (bookingV1.BookingBlockServiceClient, *authcontext.Codec) {
	t.Helper()
	codec, err := authcontext.NewCodec(testGatewaySecret, "user-gateway", "booking")
	if err != nil {
		t.Fatal(err)
	}
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpc.ChainUnaryInterceptor(codec.UnaryServerInterceptor()))
	bookingV1.RegisterBookingBlockServiceServer(server, blockGRPC.NewBlockServer(service, grpcHelper.NewAuthorizer()))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient("passthrough:///booking-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(); _ = listener.Close() })
	return bookingV1.NewBookingBlockServiceClient(connection), codec
}

func signedContext(t *testing.T, codec *authcontext.Codec, snapshot authV1.Snapshot) context.Context {
	t.Helper()
	payload, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := codec.OutgoingContext(context.Background(), "verified-user", payload, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestBlockGRPCAuthenticatesGatewayContext(t *testing.T) {
	service := &blockServiceStub{}
	client, codec := newBlockClient(t, service)
	ctx := signedContext(t, codec, authV1.Snapshot{Version: authV1.SnapshotVersion, VenueScopes: []authV1.VenueScope{{VenueID: "venue", OrganizationID: "org", Role: "venue_staff"}}})

	response, err := client.CreateCourtBlock(ctx, &bookingV1.CreateCourtBlockRequest{CourtId: "court"})
	if err != nil || response.GetBlock().GetStartsAt() != "2026-12-03T03:00:00Z" || service.actor.ID != "verified-user" || len(service.actor.VenueScopes) != 1 {
		t.Fatalf("response=%v err=%v actor=%+v", response, err, service.actor)
	}

	if _, err := client.ListCourtBlocks(context.Background(), &bookingV1.ListCourtBlocksRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unsigned err=%v", err)
	}
	stale := signedContext(t, codec, authV1.Snapshot{Version: 99})
	if _, err := client.ListCourtBlocks(stale, &bookingV1.ListCourtBlocksRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("stale snapshot err=%v", err)
	}
	other, err := authcontext.NewCodec(testGatewaySecret, "booking", "booking")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ListCourtBlocks(signedContext(t, other, authV1.Snapshot{Version: authV1.SnapshotVersion}), &bookingV1.ListCourtBlocksRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong issuer err=%v", err)
	}
}

func TestBlockGRPCErrorReasonsAndConflictDetails(t *testing.T) {
	conflict := &bookingException.CourtTimeConflictError{Conflicts: []model.TimeRange{{Kind: "BLOCK", StartsAt: time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 12, 3, 5, 0, 0, 0, time.UTC)}}}
	tests := []struct {
		err       error
		code      codes.Code
		reason    string
		conflicts int
	}{
		{conflict, codes.AlreadyExists, "COURT_TIME_UNAVAILABLE", 1},
		{bookingException.ErrIdempotencyKeyReused, codes.FailedPrecondition, "IDEMPOTENCY_KEY_REUSED", 0},
		{bookingException.ErrBlockAlreadyReleased, codes.FailedPrecondition, "BLOCK_ALREADY_RELEASED", 0},
		{bookingException.ErrDependencyUnavailable, codes.Unavailable, "DEPENDENCY_UNAVAILABLE", 0},
		{bookingException.ErrNotFound, codes.NotFound, "", 0},
		{errors.New("pg down"), codes.Internal, "", 0},
	}
	for _, test := range tests {
		t.Run(test.err.Error(), func(t *testing.T) {
			client, codec := newBlockClient(t, &blockServiceStub{err: test.err})
			ctx := signedContext(t, codec, authV1.Snapshot{Version: authV1.SnapshotVersion})
			_, err := client.CreateCourtBlock(ctx, &bookingV1.CreateCourtBlockRequest{})
			reason, conflicts := "", 0
			for _, detail := range status.Convert(err).Details() {
				switch value := detail.(type) {
				case *errdetails.ErrorInfo:
					if value.Domain == bookingException.BlockErrorDomain {
						reason = value.Reason
					}
				case *bookingV1.CourtTimeConflict:
					conflicts = len(value.GetRanges())
					if value.GetRanges()[0].GetStartsAt() != "2026-12-03T03:00:00Z" {
						t.Fatalf("range=%v", value.GetRanges()[0])
					}
				}
			}
			if status.Code(err) != test.code || reason != test.reason || conflicts != test.conflicts {
				t.Fatalf("code=%v reason=%q conflicts=%d", status.Code(err), reason, conflicts)
			}
		})
	}
}
