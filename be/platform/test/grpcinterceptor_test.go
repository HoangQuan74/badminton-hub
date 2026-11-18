package test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	grpcInterceptor "github.com/kainguyen/badminton-hub/be/platform/grpc/interceptor"
	grpcMetadata "github.com/kainguyen/badminton-hub/be/platform/grpc/metadata"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newTestLogger() (*slog.Logger, *bytes.Buffer) {
	var logs bytes.Buffer
	return slog.New(slog.NewJSONHandler(&logs, nil)), &logs
}

func TestRecoveryUnaryTurnsPanicIntoInternal(t *testing.T) {
	logger, logs := newTestLogger()
	recovery := grpcInterceptor.RecoveryUnary(logger)
	info := &grpc.UnaryServerInfo{FullMethod: "/svc/Panic"}

	response, err := recovery(context.Background(), nil, info, func(context.Context, any) (any, error) { panic("boom") })
	if response != nil || status.Code(err) != codes.Internal {
		t.Fatalf("response = %v, error = %v", response, err)
	}
	if !strings.Contains(logs.String(), `"msg":"grpc panic recovered"`) || !strings.Contains(logs.String(), `"panic":"boom"`) {
		t.Fatalf("panic not logged: %s", logs.String())
	}

	response, err = recovery(context.Background(), nil, info, func(context.Context, any) (any, error) { return "ok", nil })
	if response != "ok" || err != nil {
		t.Fatalf("response = %v, error = %v", response, err)
	}
}

func TestRecoveryStreamTurnsPanicIntoInternal(t *testing.T) {
	logger, _ := newTestLogger()
	recovery := grpcInterceptor.RecoveryStream(logger)
	stream := &testServerStream{ctx: context.Background()}
	info := &grpc.StreamServerInfo{FullMethod: "/svc/Stream"}

	if err := recovery(nil, stream, info, func(any, grpc.ServerStream) error { panic("boom") }); status.Code(err) != codes.Internal {
		t.Fatalf("error = %v", err)
	}
	if err := recovery(nil, stream, info, func(any, grpc.ServerStream) error { return nil }); err != nil {
		t.Fatalf("error = %v", err)
	}
}

func TestLoggingInterceptorsLogEveryKindOfCall(t *testing.T) {
	logger, logs := newTestLogger()
	ctx := grpcMetadata.WithRequestMetadata(context.Background(), grpcMetadata.RequestMetadata{RequestID: "req-1"})
	failed := status.Error(codes.NotFound, "missing")

	if _, err := grpcInterceptor.LoggingUnaryServer(logger)(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/svc/Unary"},
		func(context.Context, any) (any, error) { return "ok", nil }); err != nil {
		t.Fatal(err)
	}
	if err := grpcInterceptor.LoggingStreamServer(logger)(nil, &testServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: "/svc/ServerStream"},
		func(any, grpc.ServerStream) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("error = %v", err)
	}
	if err := grpcInterceptor.LoggingUnaryClient(logger)(ctx, "/svc/ClientUnary", nil, nil, nil,
		func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := grpcInterceptor.LoggingStreamClient(logger)(ctx, &grpc.StreamDesc{}, nil, "/svc/ClientStream",
		func(context.Context, *grpc.StreamDesc, *grpc.ClientConn, string, ...grpc.CallOption) (grpc.ClientStream, error) {
			return nil, nil
		}); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"level":"INFO","msg":"grpc call received","method":"/svc/Unary","code":"OK"`,
		`"level":"WARN","msg":"grpc stream received","method":"/svc/ServerStream","code":"NotFound"`,
		`"msg":"grpc call sent","method":"/svc/ClientUnary"`,
		`"msg":"grpc stream opened","method":"/svc/ClientStream"`,
		`"request_id":"req-1"`,
	} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("logs do not contain %s:\n%s", want, logs.String())
		}
	}
}
