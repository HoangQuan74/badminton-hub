// Package authcontext authenticates opaque Gateway request context across gRPC boundaries.
package authcontext

import (
	"context"
	"encoding/json"
	"time"

	"github.com/golang-jwt/jwt/v5"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	MetadataKey = "x-auth-context"
	MaxLifetime = time.Minute
)

type Codec struct {
	secret   string
	issuer   string
	audience string
}

type verifiedKey struct{}

func NewCodec(secret, issuer, audience string) (*Codec, error) {
	if len(secret) < 32 {
		return nil, signedToken.ErrSecretTooShort
	}

	return &Codec{secret: secret, issuer: issuer, audience: audience}, nil
}

// OutgoingContext replaces any existing envelope with a short-lived signed context.
func (c *Codec) OutgoingContext(ctx context.Context, subject string, payload json.RawMessage, expiresAt time.Time) (context.Context, error) {
	now := time.Now().UTC()
	deadline := now.Add(MaxLifetime)
	if !expiresAt.IsZero() && expiresAt.Before(deadline) {
		deadline = expiresAt
	}

	claims := signedToken.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			Issuer:    c.issuer,
			Audience:  jwt.ClaimStrings{c.audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(deadline),
		},
		Authorization: payload,
	}
	envelope, err := signedToken.Sign(claims, c.secret)
	if err != nil {
		return nil, err
	}

	outgoing, _ := metadata.FromOutgoingContext(ctx)
	outgoing = outgoing.Copy()
	outgoing.Set(MetadataKey, envelope)
	return metadata.NewOutgoingContext(ctx, outgoing), nil
}

func (c *Codec) UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return UnaryServerInterceptor(c)
}

// UnaryServerInterceptor accepts an envelope signed by any of the trusted
// codecs. Each codec pins its own secret, issuer and audience, so handlers
// must still check the verified issuer before granting caller-specific access.
func UnaryServerInterceptor(codecs ...*Codec) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		// Health probes expose no business data and need no user request context.
		if info.FullMethod == "/grpc.health.v1.Health/Check" {
			return handler(ctx, request)
		}

		values := metadata.ValueFromIncomingContext(ctx, MetadataKey)
		if len(values) != 1 {
			return nil, status.Error(codes.Unauthenticated, "authenticated gateway context required")
		}

		for _, codec := range codecs {
			claims, err := signedToken.Parse(values[0], codec.secret, codec.issuer, codec.audience)
			if err == nil {
				return handler(context.WithValue(ctx, verifiedKey{}, claims), request)
			}
		}

		return nil, status.Error(codes.Unauthenticated, "invalid gateway context")
	}
}

// FromContext returns only envelopes verified by the server interceptor.
func FromContext(ctx context.Context) (signedToken.Claims, bool) {
	claims, ok := ctx.Value(verifiedKey{}).(signedToken.Claims)
	return claims, ok
}
