package test

import (
	"context"
	"strings"
	"testing"
	"time"

	grpcClient "github.com/kainguyen/badminton-hub/be/platform/grpc/client"
	grpcServer "github.com/kainguyen/badminton-hub/be/platform/grpc/server"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func TestGRPCClientDialBlockWaitsUntilReady(t *testing.T) {
	addr := startGRPCServer(t, time.Second, grpcServer.Options{}, discardLogger())

	conn, err := grpcClient.Dial(context.Background(), addr, grpcClient.Options{Block: true, DialTimeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("blocking dial: %v", err)
	}
	defer conn.Close()
	if state := conn.GetState(); state != connectivity.Ready {
		t.Fatalf("state after blocking dial = %s, want READY", state)
	}
}

func TestGRPCClientDialBlockUsesDefaultTimeout(t *testing.T) {
	addr := startGRPCServer(t, time.Second, grpcServer.Options{}, discardLogger())

	conn, err := grpcClient.Dial(context.Background(), addr, grpcClient.Options{Block: true})
	if err != nil {
		t.Fatalf("blocking dial with default timeout: %v", err)
	}
	conn.Close()
}

func TestGRPCClientDialBlockFailsWhenUnreachable(t *testing.T) {
	addr := freeAddress(t) // nothing listens here

	start := time.Now()
	conn, err := grpcClient.Dial(context.Background(), addr, grpcClient.Options{Block: true, DialTimeout: 200 * time.Millisecond})
	if err == nil {
		conn.Close()
		t.Fatal("blocking dial to an unreachable target succeeded")
	}
	if !strings.Contains(err.Error(), addr) || !strings.Contains(err.Error(), "not ready") {
		t.Fatalf("error %q should name the target and say it is not ready", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("blocking dial took %s, should stop at its timeout", elapsed)
	}
}

func TestGRPCClientDialRejectsInvalidTarget(t *testing.T) {
	if _, err := grpcClient.Dial(context.Background(), "bad-scheme://%%", grpcClient.Options{}); err == nil {
		t.Fatal("dial with an invalid target succeeded")
	}
}

func TestGRPCMessageSizeLimits(t *testing.T) {
	// The server receives at most 64 bytes, so a long service name is rejected.
	addr := startGRPCServer(t, time.Second, grpcServer.Options{MaxRecvMsgSize: 64, MaxSendMsgSize: 1 << 20}, discardLogger())

	conn, err := grpcClient.Dial(context.Background(), addr, grpcClient.Options{MaxRecvMsgSize: 1 << 20, MaxSendMsgSize: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := grpc_health_v1.NewHealthClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := client.Check(ctx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true)); err != nil {
		t.Fatalf("small request: %v", err)
	}
	large := &grpc_health_v1.HealthCheckRequest{Service: strings.Repeat("x", 128)}
	if _, err := client.Check(ctx, large); err == nil {
		t.Fatal("request over the server's MaxRecvMsgSize succeeded")
	}

	// The client sends at most 64 bytes, so the same request fails before leaving.
	small, err := grpcClient.Dial(context.Background(), addr, grpcClient.Options{MaxSendMsgSize: 64})
	if err != nil {
		t.Fatal(err)
	}
	defer small.Close()
	if _, err := grpc_health_v1.NewHealthClient(small).Check(ctx, large); err == nil {
		t.Fatal("request over the client's MaxSendMsgSize succeeded")
	}
}
