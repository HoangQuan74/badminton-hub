package grpcServer

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	grpcInterceptor "github.com/kainguyen/badminton-hub/be/platform/grpc/interceptor"
	"github.com/kainguyen/badminton-hub/be/platform/lifecycle"
	platformLogger "github.com/kainguyen/badminton-hub/be/platform/logger"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

type Options struct {
	MaxRecvMsgSize    int
	MaxSendMsgSize    int
	UnaryInterceptors []grpc.UnaryServerInterceptor
}

type Register func(*grpc.Server)

func Run(ctx context.Context, address string, register Register, shutdownTimeout time.Duration, logger *slog.Logger) error {
	return RunWithOptions(ctx, address, register, shutdownTimeout, Options{}, logger)
}

func RunWithOptions(ctx context.Context, address string, register Register, shutdownTimeout time.Duration, options Options, logger *slog.Logger) error {
	logger = platformLogger.OrDefault(logger)
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen gRPC: %w", err)
	}
	server, healthServer := newServer(register, options, logger)

	logger.InfoContext(ctx, "grpc server started", "address", listener.Addr().String())
	return lifecycle.Run(ctx, logger, lifecycle.Server{
		Name:      "grpc",
		Serve:     func() error { return server.Serve(listener) },
		Shutdown:  func() error { shutdown(server, healthServer, shutdownTimeout); return nil },
		ErrClosed: grpc.ErrServerStopped,
	})
}

func newServer(register Register, options Options, logger *slog.Logger) (*grpc.Server, *health.Server) {
	server := grpc.NewServer(serverOptions(options, logger)...)
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(server, healthServer)
	if register != nil {
		register(server)
	}
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)
	return server, healthServer
}

func serverOptions(options Options, logger *slog.Logger) []grpc.ServerOption {
	serverOptions := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(unaryInterceptors(logger, options.UnaryInterceptors)...),
		grpc.ChainStreamInterceptor(streamInterceptors(logger)...),
	}
	if options.MaxRecvMsgSize > 0 {
		serverOptions = append(serverOptions, grpc.MaxRecvMsgSize(options.MaxRecvMsgSize))
	}
	if options.MaxSendMsgSize > 0 {
		serverOptions = append(serverOptions, grpc.MaxSendMsgSize(options.MaxSendMsgSize))
	}
	return serverOptions
}

const defaultShutdownTimeout = 10 * time.Second

func shutdown(server *grpc.Server, healthServer *health.Server, timeout time.Duration) {
	if timeout <= 0 {
		timeout = defaultShutdownTimeout
	}
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
	forceStop := time.AfterFunc(timeout, server.Stop)
	defer forceStop.Stop()
	server.GracefulStop()
}

func unaryInterceptors(logger *slog.Logger, extra []grpc.UnaryServerInterceptor) []grpc.UnaryServerInterceptor {
	defaults := []grpc.UnaryServerInterceptor{
		grpcInterceptor.RecoveryUnary(logger),
		grpcInterceptor.MetadataUnaryServer(),
		grpcInterceptor.LoggingUnaryServer(logger),
	}
	return append(defaults, extra...)
}

func streamInterceptors(logger *slog.Logger) []grpc.StreamServerInterceptor {
	return []grpc.StreamServerInterceptor{
		grpcInterceptor.RecoveryStream(logger),
		grpcInterceptor.MetadataStreamServer(),
		grpcInterceptor.LoggingStreamServer(logger),
	}
}
