package grpcMetadata

import (
	"context"

	"github.com/kainguyen/badminton-hub/be/platform/requestid"
)

type RequestMetadata = requestid.Metadata

type contextKey struct{}

func WithRequestMetadata(ctx context.Context, value RequestMetadata) context.Context {
	return context.WithValue(ctx, contextKey{}, value)
}

func FromContext(ctx context.Context) (RequestMetadata, bool) {
	value, ok := ctx.Value(contextKey{}).(RequestMetadata)
	return value, ok
}
