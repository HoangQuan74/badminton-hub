package handler

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	accessMiddleware "github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/middleware"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
)

func (h *CatalogHandler) rpcContext(c *gin.Context) (context.Context, error) {
	ctx := request.RPCContext(c, platformService.UserGateway)
	if claims, ok := accessMiddleware.VerifiedAccess(c.Request.Context()); ok {
		return h.contextCodec.OutgoingContext(ctx, claims.Subject, claims.Authorization, claims.ExpiresAt.Time)
	}

	// Public data calls authenticate Gateway without inventing an end-user principal.
	return h.contextCodec.OutgoingContext(ctx, platformService.UserGateway, nil, time.Time{})
}

func catalogRequestBudget(timeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
