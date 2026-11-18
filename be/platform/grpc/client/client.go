package grpcClient

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	grpcInterceptor "github.com/kainguyen/badminton-hub/be/platform/grpc/interceptor"
	platformLogger "github.com/kainguyen/badminton-hub/be/platform/logger"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

const DefaultDialTimeout = 5 * time.Second

type Options struct {
	DialTimeout     time.Duration
	ServiceIdentity string
	Credentials     credentials.TransportCredentials
	Block           bool
	Logger          *slog.Logger
	MaxRecvMsgSize  int
	MaxSendMsgSize  int
}

func Dial(ctx context.Context, target string, options Options) (*grpc.ClientConn, error) {
	if target == "" {
		return nil, fmt.Errorf("gRPC target is required")
	}
	logger := platformLogger.OrDefault(options.Logger)
	transportCredentials := options.Credentials
	if transportCredentials == nil {
		transportCredentials = insecure.NewCredentials()
	}
	dialOptions := []grpc.DialOption{
		grpc.WithTransportCredentials(transportCredentials),
		grpc.WithChainUnaryInterceptor(
			grpcInterceptor.MetadataUnaryClient(),
			grpcInterceptor.LoggingUnaryClient(logger),
		),
		grpc.WithChainStreamInterceptor(
			grpcInterceptor.MetadataStreamClient(),
			grpcInterceptor.LoggingStreamClient(logger),
		),
	}
	var callOptions []grpc.CallOption
	if options.MaxRecvMsgSize > 0 {
		callOptions = append(callOptions, grpc.MaxCallRecvMsgSize(options.MaxRecvMsgSize))
	}
	if options.MaxSendMsgSize > 0 {
		callOptions = append(callOptions, grpc.MaxCallSendMsgSize(options.MaxSendMsgSize))
	}
	if len(callOptions) > 0 {
		dialOptions = append(dialOptions, grpc.WithDefaultCallOptions(callOptions...))
	}

	conn, err := grpc.NewClient(target, dialOptions...)
	if err != nil {
		return nil, fmt.Errorf("dial gRPC %q: %w", target, err)
	}
	if !options.Block {
		return conn, nil
	}
	timeout := options.DialTimeout
	if timeout <= 0 {
		timeout = DefaultDialTimeout
	}
	if err := waitForReady(ctx, conn, timeout); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("dial gRPC %q: %w", target, err)
	}
	return conn, nil
}

func waitForReady(ctx context.Context, conn *grpc.ClientConn, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	conn.Connect()
	for {
		state := conn.GetState()
		if state == connectivity.Ready {
			return nil
		}
		if !conn.WaitForStateChange(ctx, state) {
			return fmt.Errorf("not ready after %s (last state %s): %w", timeout, state, ctx.Err())
		}
	}
}
