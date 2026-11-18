package grpcInterceptor

import (
	"context"
	"log/slog"
	"time"

	grpcMetadata "github.com/kainguyen/badminton-hub/be/platform/grpc/metadata"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

func LoggingUnaryServer(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		start := time.Now()
		response, err := next(ctx, request)
		logCall(ctx, logger, "grpc call received", info.FullMethod, start, err)
		return response, err
	}
}

func LoggingStreamServer(logger *slog.Logger) grpc.StreamServerInterceptor {
	return func(server any, stream grpc.ServerStream, info *grpc.StreamServerInfo, next grpc.StreamHandler) error {
		start := time.Now()
		err := next(server, stream)
		logCall(stream.Context(), logger, "grpc stream received", info.FullMethod, start, err)
		return err
	}
}

func LoggingUnaryClient(logger *slog.Logger) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, request, reply any, conn *grpc.ClientConn, next grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		start := time.Now()
		err := next(ctx, method, request, reply, conn, opts...)
		logCall(ctx, logger, "grpc call sent", method, start, err)
		return err
	}
}

func LoggingStreamClient(logger *slog.Logger) grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, conn *grpc.ClientConn, method string, next grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		start := time.Now()
		stream, err := next(ctx, desc, conn, method, opts...)
		logCall(ctx, logger, "grpc stream opened", method, start, err)
		return stream, err
	}
}

func logCall(ctx context.Context, logger *slog.Logger, message, method string, start time.Time, err error) {
	value, _ := grpcMetadata.FromContext(ctx)
	level := slog.LevelInfo
	if err != nil {
		level = slog.LevelWarn
	}
	logger.Log(ctx, level, message,
		"method", method,
		"code", status.Code(err).String(),
		"duration_ms", time.Since(start).Milliseconds(),
		"request_id", value.RequestID,
	)
}
