package test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	grpcClient "github.com/kainguyen/badminton-hub/be/platform/grpc/client"
	grpcMetadata "github.com/kainguyen/badminton-hub/be/platform/grpc/metadata"
	grpcServer "github.com/kainguyen/badminton-hub/be/platform/grpc/server"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

// startGRPCServer runs grpcServer, which always registers the health service,
// and stops it when the test ends.
func startGRPCServer(t *testing.T, shutdownTimeout time.Duration, options grpcServer.Options, logger *slog.Logger) string {
	t.Helper()
	addr := freeAddress(t)
	ctx, stop := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- grpcServer.RunWithOptions(ctx, addr, nil, shutdownTimeout, options, logger) }()
	t.Cleanup(func() {
		stop()
		if err := <-served; err != nil {
			t.Errorf("RunWithOptions returned %v", err)
		}
	})
	return addr
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestGRPCServerDialAndGracefulStop(t *testing.T) {
	addr := freeAddress(t)
	requestIDs := make(chan string, 1)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	served := make(chan error, 1)
	go func() {
		served <- grpcServer.RunWithOptions(ctx, addr, nil, time.Second, grpcServer.Options{UnaryInterceptors: []grpc.UnaryServerInterceptor{
			func(ctx context.Context, request any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
				value, _ := grpcMetadata.FromContext(ctx)
				requestIDs <- value.RequestID
				return next(ctx, request)
			},
		}}, nil) // nil logger falls back to slog.Default()
	}()

	conn, err := grpcClient.Dial(context.Background(), addr, grpcClient.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := grpc_health_v1.NewHealthClient(conn)

	callCtx, cancelCall := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelCall()
	requestCtx := grpcMetadata.WithRequestMetadata(callCtx, grpcMetadata.RequestMetadata{RequestID: "req-from-client"})
	if _, err := client.Check(requestCtx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true)); err != nil {
		t.Fatalf("unary call: %v", err)
	}
	if got := <-requestIDs; got != "req-from-client" {
		t.Fatalf("server saw request ID %q", got)
	}

	watchCtx, cancelWatch := context.WithCancel(callCtx)
	stream, err := client.Watch(watchCtx, &grpc_health_v1.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("stream call: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("stream receive: %v", err)
	}
	cancelWatch() // GracefulStop waits for open streams.

	stop()
	if err := <-served; err != nil {
		t.Fatalf("RunWithOptions returned %v after graceful stop", err)
	}
}

func TestGRPCServerShutdownTimeoutCutsOpenStreamsAndLogsAddress(t *testing.T) {
	addr := freeAddress(t)
	var logs syncBuffer // handler goroutines may still log after RunWithOptions returns
	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	served := make(chan error, 1)
	go func() {
		served <- grpcServer.RunWithOptions(ctx, addr, nil, 50*time.Millisecond, grpcServer.Options{}, slog.New(slog.NewJSONHandler(&logs, nil)))
	}()

	conn, err := grpcClient.Dial(context.Background(), addr, grpcClient.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	stream, err := grpc_health_v1.NewHealthClient(conn).Watch(context.Background(), &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("stream call: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("stream receive: %v", err)
	}

	stop() // The stream stays open, so only the timeout can end the stop.
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("RunWithOptions returned %v after forced stop", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown timeout did not cut the open stream")
	}
	if want := `"msg":"grpc server started","address":"` + addr + `"`; !strings.Contains(logs.String(), want) {
		t.Fatalf("log %q does not contain %q", logs.String(), want)
	}
}

func TestGRPCServerSurvivesHandlerPanic(t *testing.T) {
	var calls atomic.Int32
	addr := startGRPCServer(t, time.Second, grpcServer.Options{UnaryInterceptors: []grpc.UnaryServerInterceptor{
		func(ctx context.Context, request any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
			if calls.Add(1) == 1 {
				panic("first call breaks")
			}
			return next(ctx, request)
		},
	}}, discardLogger())

	conn, err := grpcClient.Dial(context.Background(), addr, grpcClient.Options{Logger: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := grpc_health_v1.NewHealthClient(conn)
	callCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.Check(callCtx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true)); status.Code(err) != codes.Internal {
		t.Fatalf("panicking call returned %v, want Internal", err)
	}
	if _, err := client.Check(callCtx, &grpc_health_v1.HealthCheckRequest{}); err != nil {
		t.Fatalf("server did not survive the panic: %v", err)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

func grpcRunWithRegister(ctx context.Context, register grpcServer.Register) error {
	return grpcServer.RunWithOptions(ctx, "127.0.0.1:0", register, time.Second, grpcServer.Options{}, discardLogger())
}
