package test

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	courtGRPC "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/court"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/catalog/internal/transport/grpc/helper"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func newCourtClient(t *testing.T, repository *courtRepositoryStub) (catalogV2.CatalogCourtServiceClient, *authcontext.Codec) {
	t.Helper()
	codec, err := authcontext.NewCodec(testContextSecret, "user-gateway", "catalog")
	if err != nil {
		t.Fatal(err)
	}
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpc.ChainUnaryInterceptor(codec.UnaryServerInterceptor()))
	catalogV2.RegisterCatalogCourtServiceServer(server, courtGRPC.NewCourtServer(courtDomain.NewService(repository), grpcHelper.NewAuthorizer()))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	connection, err := grpc.NewClient("passthrough:///catalog-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(); _ = listener.Close() })
	return catalogV2.NewCatalogCourtServiceClient(connection), codec
}

func signedCatalogContext(t *testing.T, codec *authcontext.Codec, snapshot authV1.Snapshot) context.Context {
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

func TestCatalogGRPCUsesAuthenticatedSnapshotAndIgnoresForgedActor(t *testing.T) {
	repository := &courtRepositoryStub{}
	client, codec := newCourtClient(t, repository)
	ctx := signedCatalogContext(t, codec, authV1.Snapshot{Version: authV1.SnapshotVersion, VenueScopes: []authV1.VenueScope{{VenueID: "venue", OrganizationID: "organization", Role: "tenant_owner"}}})
	ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", "forged-user", "x-organization-id", "forged-organization")
	_, err := client.ListTenantCourts(ctx, &catalogV2.ListTenantCourtsRequest{VenueId: "venue"})
	if err != nil || repository.listOrganization != "organization" || repository.listCalls != 1 {
		t.Fatalf("verified request: %v repository=%+v", err, repository)
	}
}

func TestCatalogGRPCRejectsUntrustedAndIncompleteContext(t *testing.T) {
	tests := []struct {
		name    string
		context func(*testing.T, *authcontext.Codec) context.Context
		want    codes.Code
	}{
		{name: "missing", context: func(*testing.T, *authcontext.Codec) context.Context { return context.Background() }, want: codes.Unauthenticated},
		{name: "raw actor headers", context: func(*testing.T, *authcontext.Codec) context.Context {
			return metadata.NewOutgoingContext(context.Background(), metadata.Pairs("x-user-id", "owner", "authorization", "Bearer fake"))
		}, want: codes.Unauthenticated},
		{name: "forged signature", context: func(t *testing.T, _ *authcontext.Codec) context.Context {
			codec, err := authcontext.NewCodec("wrong-context-signing-key-with-32-characters", "user-gateway", "catalog")
			if err != nil {
				t.Fatal(err)
			}
			return signedCatalogContext(t, codec, authV1.Snapshot{Version: authV1.SnapshotVersion})
		}, want: codes.Unauthenticated},
		{name: "wrong audience", context: func(t *testing.T, _ *authcontext.Codec) context.Context {
			codec, err := authcontext.NewCodec(testContextSecret, "user-gateway", "other-service")
			if err != nil {
				t.Fatal(err)
			}
			return signedCatalogContext(t, codec, authV1.Snapshot{Version: authV1.SnapshotVersion})
		}, want: codes.Unauthenticated},
		{name: "missing snapshot version", context: func(t *testing.T, codec *authcontext.Codec) context.Context {
			return signedCatalogContext(t, codec, authV1.Snapshot{})
		}, want: codes.Unauthenticated},
		{name: "missing venue grant", context: func(t *testing.T, codec *authcontext.Codec) context.Context {
			return signedCatalogContext(t, codec, authV1.Snapshot{Version: authV1.SnapshotVersion})
		}, want: codes.PermissionDenied},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &courtRepositoryStub{}
			client, codec := newCourtClient(t, repository)
			_, err := client.ListTenantCourts(test.context(t, codec), &catalogV2.ListTenantCourtsRequest{VenueId: "venue"})
			if status.Code(err) != test.want || repository.listCalls != 0 {
				t.Fatalf("error=%v calls=%d", err, repository.listCalls)
			}
		})
	}
}
