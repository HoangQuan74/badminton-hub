package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/admin/transport/exception"
	httpMiddleware "github.com/kainguyen/badminton-hub/be/platform/http/middleware"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

type VenueReviewHandler struct {
	client identityV1.IdentityVenueServiceClient
}

// RegisterVenueReview exposes the venue publication queue to platform admins;
// Identity verifies the admin from the access token.
func RegisterVenueReview(engine *gin.Engine, client identityV1.IdentityVenueServiceClient) {
	handler := &VenueReviewHandler{client: client}
	group := engine.Group("/api/v1/admin/venues")
	group.Use(httpMiddleware.RequireBearer)
	group.GET("", handler.List)
	group.POST("/:venue_id/publish", handler.Publish)
	group.POST("/:venue_id/return", handler.Return)
}

var venueReviewErrors = exception.ErrorConfig{
	NotFoundCode:           "VENUE_NOT_FOUND",
	FailedPreconditionCode: "VENUE_STATE_CONFLICT",
}

func (h *VenueReviewHandler) List(c *gin.Context) {
	result, err := h.client.ListVenueReviews(request.RPCContext(c, platformService.AdminGateway), &identityV1.TenantListVenueReviewsRequest{
		AccessToken: request.BearerToken(c),
		Status:      c.Query("status"),
	})
	exception.WriteGRPC(c, result, err, http.StatusOK, venueReviewErrors)
}

func (h *VenueReviewHandler) Publish(c *gin.Context) { h.review(c, "PUBLISHED") }

// Return sends a pending venue back to DRAFT with a note for the owner.
func (h *VenueReviewHandler) Return(c *gin.Context) { h.review(c, "DRAFT") }

func (h *VenueReviewHandler) review(c *gin.Context, decision string) {
	var input struct {
		Note string `json:"note" binding:"max=1000"`
	}
	if request.BindJSON(c, &input) {
		return
	}
	result, err := h.client.ReviewVenue(request.RPCContext(c, platformService.AdminGateway), &identityV1.TenantReviewVenueRequest{
		AccessToken: request.BearerToken(c),
		VenueId:     c.Param("venue_id"),
		Decision:    decision,
		Note:        input.Note,
	})
	exception.WriteGRPC(c, result, err, http.StatusOK, venueReviewErrors)
}
