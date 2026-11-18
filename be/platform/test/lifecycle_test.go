package test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/database"
	"github.com/kainguyen/badminton-hub/be/platform/lifecycle"
	"github.com/kainguyen/badminton-hub/be/platform/requestid"
	"google.golang.org/grpc"
)

var errTestClosed = errors.New("closed")

// blockingServer serves until Shutdown, then Serve returns serveResult.
func blockingServer(serveResult, shutdownResult error) lifecycle.Server {
	stopped := make(chan struct{})
	return lifecycle.Server{
		Name:      "test",
		Serve:     func() error { <-stopped; return serveResult },
		Shutdown:  func() error { close(stopped); return shutdownResult },
		ErrClosed: errTestClosed,
	}
}

func cancelledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestLifecycleStopsCleanlyOnCancel(t *testing.T) {
	if err := lifecycle.Run(cancelledContext(), discardLogger(), blockingServer(errTestClosed, nil)); err != nil {
		t.Fatalf("clean stop returned %v", err)
	}
}

func TestLifecycleReportsServeFailure(t *testing.T) {
	failed := errors.New("port in use")
	server := lifecycle.Server{Name: "test", Serve: func() error { return failed }, ErrClosed: errTestClosed}
	if err := lifecycle.Run(context.Background(), discardLogger(), server); !errors.Is(err, failed) || !strings.HasPrefix(err.Error(), "serve test") {
		t.Fatalf("error = %v", err)
	}

	server.Serve = func() error { return errTestClosed } // stopped by someone else
	if err := lifecycle.Run(context.Background(), discardLogger(), server); err != nil {
		t.Fatalf("closed server returned %v", err)
	}
}

func TestLifecycleReportsShutdownAndStopFailures(t *testing.T) {
	failed := errors.New("timed out")
	if err := lifecycle.Run(cancelledContext(), discardLogger(), blockingServer(errTestClosed, failed)); !errors.Is(err, failed) || !strings.HasPrefix(err.Error(), "shut down test") {
		t.Fatalf("shutdown error = %v", err)
	}
	if err := lifecycle.Run(cancelledContext(), discardLogger(), blockingServer(failed, nil)); !errors.Is(err, failed) || !strings.HasPrefix(err.Error(), "stop test") {
		t.Fatalf("stop error = %v", err)
	}
}

func TestRequestIDCompleteAndSanitize(t *testing.T) {
	generated := requestid.Complete(requestid.Metadata{})
	if generated.RequestID == "" || generated.CorrelationID != generated.RequestID {
		t.Fatalf("generated = %#v", generated)
	}
	kept := requestid.Complete(requestid.Metadata{RequestID: "req", CorrelationID: "corr"})
	if kept.RequestID != "req" || kept.CorrelationID != "corr" {
		t.Fatalf("kept = %#v", kept)
	}
	for raw, want := range map[string]string{
		" req-1.a_b:c ":          "req-1.a_b:c",
		"":                       "",
		"bad id":                 "",
		"tên":                    "",
		strings.Repeat("x", 129): "",
	} {
		if got := requestid.Sanitize(raw); got != want {
			t.Fatalf("Sanitize(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestGRPCServerRegistersCallerServices(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	registered := make(chan struct{})
	go func() { time.Sleep(10 * time.Millisecond); cancel() }()
	if err := grpcRunWithRegister(ctx, func(*grpc.Server) { close(registered) }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-registered:
	default:
		t.Fatal("register was not called")
	}
}

func TestDatabaseOpenClosesWhenPingFails(t *testing.T) {
	ctx := context.Background()
	timeout := 300 * time.Millisecond
	if _, err := database.Open(ctx, "postgres://user:pass@127.0.0.1:1/db?connect_timeout=1", timeout); err == nil || !strings.Contains(err.Error(), "ping postgres") {
		t.Fatalf("postgres error = %v", err)
	}
	if _, err := database.OpenRedis(ctx, "redis://127.0.0.1:1", timeout); err == nil || !strings.Contains(err.Error(), "ping Redis") {
		t.Fatalf("redis error = %v", err)
	}
	if _, err := database.OpenMongo(ctx, "mongodb://127.0.0.1:1", timeout); err == nil || !strings.Contains(err.Error(), "ping MongoDB") {
		t.Fatalf("mongo error = %v", err)
	}
}
