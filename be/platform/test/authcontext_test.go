package test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestRequestContextPreservesParentExpiryAndRejectsForgedMetadata(t *testing.T) {
	codec, err := authcontext.NewCodec(tokenTestSecret, "gateway", "service")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authcontext.NewCodec("short", "gateway", "service"); err == nil {
		t.Fatal("weak context key accepted")
	}
	if _, ok := authcontext.FromContext(context.Background()); ok {
		t.Fatal("unverified context accepted")
	}

	expiry := time.Now().Add(10 * time.Second)
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs(authcontext.MetadataKey, "forged", "x-request-id", "request"))
	ctx, err = codec.OutgoingContext(ctx, "user", json.RawMessage(`{"role":"opaque"}`), expiry)
	if err != nil {
		t.Fatal(err)
	}
	outgoing, _ := metadata.FromOutgoingContext(ctx)
	if len(outgoing.Get(authcontext.MetadataKey)) != 1 || outgoing.Get("x-request-id")[0] != "request" {
		t.Fatal("existing metadata was lost or forged context retained")
	}
	claims, err := signedToken.Parse(outgoing.Get(authcontext.MetadataKey)[0], tokenTestSecret, "gateway", "service")
	if err != nil || claims.ExpiresAt.Time.After(expiry) {
		t.Fatalf("request context extended user lifetime: %v", err)
	}

	interceptor := codec.UnaryServerInterceptor()
	incoming := metadata.NewIncomingContext(context.Background(), outgoing)
	_, err = interceptor(incoming, nil, &grpc.UnaryServerInfo{FullMethod: "/service/Read"}, func(ctx context.Context, _ any) (any, error) {
		verified, ok := authcontext.FromContext(ctx)
		if !ok || verified.Subject != "user" || string(verified.Authorization) != `{"role":"opaque"}` {
			t.Fatal("verified context lost")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, incoming := range []metadata.MD{nil, metadata.Pairs(authcontext.MetadataKey, "forged"), metadata.Pairs(authcontext.MetadataKey, "one", authcontext.MetadataKey, "two")} {
		_, err := interceptor(metadata.NewIncomingContext(context.Background(), incoming), nil, &grpc.UnaryServerInfo{FullMethod: "/service/Read"}, func(context.Context, any) (any, error) { t.Fatal("untrusted caller reached handler"); return nil, nil })
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	_, err = interceptor(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/grpc.health.v1.Health/Check"}, func(context.Context, any) (any, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
}

func TestRequestContextAcceptsAnyTrustedCallerAndKeepsIssuer(t *testing.T) {
	gateway, err := authcontext.NewCodec(tokenTestSecret, "gateway", "service")
	if err != nil {
		t.Fatal(err)
	}
	booking, err := authcontext.NewCodec(tokenTestSecret+"-booking", "booking", "service")
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := authcontext.NewCodec(tokenTestSecret+"-stranger", "booking", "service")
	if err != nil {
		t.Fatal(err)
	}
	interceptor := authcontext.UnaryServerInterceptor(gateway, booking)

	tests := []struct {
		name       string
		codec      *authcontext.Codec
		wantIssuer string
		wantCode   codes.Code
	}{
		{name: "gateway", codec: gateway, wantIssuer: "gateway", wantCode: codes.OK},
		{name: "booking", codec: booking, wantIssuer: "booking", wantCode: codes.OK},
		{name: "untrusted secret", codec: stranger, wantCode: codes.Unauthenticated},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, err := test.codec.OutgoingContext(context.Background(), "caller", nil, time.Time{})
			if err != nil {
				t.Fatal(err)
			}
			outgoing, _ := metadata.FromOutgoingContext(ctx)
			issuer := ""
			_, err = interceptor(metadata.NewIncomingContext(context.Background(), outgoing), nil, &grpc.UnaryServerInfo{FullMethod: "/service/Read"}, func(ctx context.Context, _ any) (any, error) {
				claims, _ := authcontext.FromContext(ctx)
				issuer = claims.Issuer
				return nil, nil
			})
			if status.Code(err) != test.wantCode || issuer != test.wantIssuer {
				t.Fatalf("code=%v issuer=%q", status.Code(err), issuer)
			}
		})
	}
}

func TestRequestContextUsesBoundedLifetimeAndRejectsMalformedPayload(t *testing.T) {
	codec, err := authcontext.NewCodec(tokenTestSecret, "gateway", "service")
	if err != nil {
		t.Fatal(err)
	}
	for _, expiry := range []time.Time{{}, time.Now().Add(time.Hour)} {
		ctx, err := codec.OutgoingContext(context.Background(), "gateway", nil, expiry)
		if err != nil {
			t.Fatal(err)
		}
		md, _ := metadata.FromOutgoingContext(ctx)
		claims, err := signedToken.Parse(md.Get(authcontext.MetadataKey)[0], tokenTestSecret, "gateway", "service")
		if err != nil || claims.ExpiresAt.Time.After(time.Now().Add(authcontext.MaxLifetime)) {
			t.Fatalf("unbounded context: %v", err)
		}
	}
	if _, err := codec.OutgoingContext(context.Background(), "user", json.RawMessage(`{`), time.Time{}); err == nil {
		t.Fatal("malformed opaque payload accepted")
	}
}
