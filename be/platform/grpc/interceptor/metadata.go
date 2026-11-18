package grpcInterceptor

import (
	"context"

	grpcMetadata "github.com/kainguyen/badminton-hub/be/platform/grpc/metadata"
	"google.golang.org/grpc"
)

func MetadataUnaryServer() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		return next(grpcMetadata.FromIncoming(ctx), request)
	}
}

func MetadataStreamServer() grpc.StreamServerInterceptor {
	return func(server any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, next grpc.StreamHandler) error {
		return next(server, &contextStream{ServerStream: stream, ctx: grpcMetadata.FromIncoming(stream.Context())})
	}
}

func MetadataUnaryClient() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, request, reply any, conn *grpc.ClientConn, next grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		return next(grpcMetadata.ToOutgoing(ctx), method, request, reply, conn, opts...)
	}
}

func MetadataStreamClient() grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, conn *grpc.ClientConn, method string, next grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		return next(grpcMetadata.ToOutgoing(ctx), desc, conn, method, opts...)
	}
}

type contextStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *contextStream) Context() context.Context { return s.ctx }
