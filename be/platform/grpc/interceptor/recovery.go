package grpcInterceptor

import (
	"context"
	"log/slog"
	"runtime/debug"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func RecoveryUnary(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (response any, err error) {
		defer recoverPanic(ctx, logger, info.FullMethod, &err)
		return next(ctx, request)
	}
}

func RecoveryStream(logger *slog.Logger) grpc.StreamServerInterceptor {
	return func(server any, stream grpc.ServerStream, info *grpc.StreamServerInfo, next grpc.StreamHandler) (err error) {
		defer recoverPanic(stream.Context(), logger, info.FullMethod, &err)
		return next(server, stream)
	}
}

func recoverPanic(ctx context.Context, logger *slog.Logger, method string, err *error) {
	if value := recover(); value != nil {
		logger.ErrorContext(ctx, "grpc panic recovered", "method", method, "panic", value, "stack", string(debug.Stack()))
		*err = status.Error(codes.Internal, "internal error")
	}
}
