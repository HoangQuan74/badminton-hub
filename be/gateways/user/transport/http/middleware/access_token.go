package middleware

import (
	"context"
	"encoding/json"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/exception"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

type verifiedAccessKey struct{}

type AccessTokenAuthenticator struct {
	secret string
}

func NewAccessTokenAuthenticator(secret string) *AccessTokenAuthenticator {
	return &AccessTokenAuthenticator{secret: secret}
}

func (a *AccessTokenAuthenticator) RequireAccessToken(c *gin.Context) {
	claims, err := signedToken.Parse(request.BearerToken(c), a.secret, authV1.AccessTokenIssuer, authV1.AccessTokenAudience)
	if err != nil {
		exception.AbortUnauthorized(c)
		return
	}

	var snapshot authV1.Snapshot
	if err := json.Unmarshal(claims.Authorization, &snapshot); err != nil || snapshot.Version != authV1.SnapshotVersion {
		exception.AbortUnauthorized(c)
		return
	}

	ctx := context.WithValue(c.Request.Context(), verifiedAccessKey{}, claims)
	c.Request = c.Request.WithContext(ctx)
	c.Next()
}

func VerifiedAccess(ctx context.Context) (signedToken.Claims, bool) {
	claims, ok := ctx.Value(verifiedAccessKey{}).(signedToken.Claims)
	return claims, ok
}
