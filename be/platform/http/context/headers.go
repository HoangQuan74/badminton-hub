package httpContext

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/platform/requestid"
)

type metadataKey struct{}

type RequestMetadata = requestid.Metadata

func WithRequestMetadata(ctx context.Context, metadata RequestMetadata) context.Context {
	return context.WithValue(ctx, metadataKey{}, metadata)
}

func RequestMetadataFromContext(ctx context.Context) (RequestMetadata, bool) {
	metadata, ok := ctx.Value(metadataKey{}).(RequestMetadata)
	return metadata, ok
}

// RequestContextHeaders creates request metadata at a public boundary. Client
// supplied identifiers are deliberately ignored so callers cannot spoof the
// identifiers used for tracing and operational logs.
func RequestContextHeaders() gin.HandlerFunc {
	return requestContextHeaders(false)
}

// TrustedRequestContextHeaders propagates identifiers created by a trusted
// upstream, such as the public Gateway forwarding to a private service.
func TrustedRequestContextHeaders() gin.HandlerFunc {
	return requestContextHeaders(true)
}

func requestContextHeaders(acceptIncoming bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var incoming RequestMetadata
		if acceptIncoming {
			incoming = RequestMetadata{
				RequestID:     requestid.Sanitize(c.GetHeader("X-Request-ID")),
				CorrelationID: requestid.Sanitize(c.GetHeader("X-Correlation-ID")),
			}
		}
		value := requestid.Complete(incoming)

		c.Header("X-Request-ID", value.RequestID)
		c.Header("X-Correlation-ID", value.CorrelationID)
		c.Request.Header.Set("X-Request-ID", value.RequestID)
		c.Request.Header.Set("X-Correlation-ID", value.CorrelationID)
		c.Request = c.Request.WithContext(WithRequestMetadata(c.Request.Context(), value))
		c.Next()
	}
}
