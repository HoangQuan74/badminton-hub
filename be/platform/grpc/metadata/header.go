package grpcMetadata

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/platform/requestid"
	"google.golang.org/grpc/metadata"
)

const (
	RequestIDHeader     = "x-request-id"
	CorrelationIDHeader = "x-correlation-id"
)

func ToOutgoing(ctx context.Context) context.Context {
	value, _ := FromContext(ctx)
	value = requestid.Complete(value)
	return metadata.AppendToOutgoingContext(ctx, RequestIDHeader, value.RequestID, CorrelationIDHeader, value.CorrelationID)
}

func FromIncoming(ctx context.Context) context.Context {
	md, _ := metadata.FromIncomingContext(ctx)
	return WithRequestMetadata(ctx, requestid.Complete(RequestMetadata{
		RequestID:     requestid.Sanitize(firstValue(md, RequestIDHeader)),
		CorrelationID: requestid.Sanitize(firstValue(md, CorrelationIDHeader)),
	}))
}

func firstValue(md metadata.MD, key string) string {
	values := md.Get(key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
