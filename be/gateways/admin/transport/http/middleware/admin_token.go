package middleware

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
)

type verifiedAdminKey struct{}

// AdminTokenAuthenticator verifies Identity access tokens locally for routes
// whose service has no Identity client; only platform admins pass.
type AdminTokenAuthenticator struct {
	secret string
}

func NewAdminTokenAuthenticator(secret string) *AdminTokenAuthenticator {
	return &AdminTokenAuthenticator{secret: secret}
}

func (a *AdminTokenAuthenticator) RequireAdmin(c *gin.Context) {
	claims, err := signedToken.Parse(request.BearerToken(c), a.secret, authV1.AccessTokenIssuer, authV1.AccessTokenAudience)
	if err != nil {
		abort(c, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}
	var snapshot authV1.Snapshot
	if err := json.Unmarshal(claims.Authorization, &snapshot); err != nil || snapshot.Version != authV1.SnapshotVersion {
		abort(c, http.StatusUnauthorized, "UNAUTHORIZED")
		return
	}
	if !snapshot.IsAdmin {
		abort(c, http.StatusForbidden, "FORBIDDEN")
		return
	}
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), verifiedAdminKey{}, claims))
	c.Next()
}

func VerifiedAdmin(ctx context.Context) (signedToken.Claims, bool) {
	claims, ok := ctx.Value(verifiedAdminKey{}).(signedToken.Claims)
	return claims, ok
}

func abort(c *gin.Context, status int, code string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": http.StatusText(status)}})
}
