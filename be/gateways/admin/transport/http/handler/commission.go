package handler

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/admin/transport/exception"
	adminMiddleware "github.com/kainguyen/badminton-hub/be/gateways/admin/transport/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
)

// CommissionHandler relays platform commission rules to Booking with an
// admin context the Gateway signs after verifying the access token.
type CommissionHandler struct {
	client bookingV1.BookingCommissionServiceClient
	codec  *authcontext.Codec
}

func RegisterCommission(engine *gin.Engine, client bookingV1.BookingCommissionServiceClient, codec *authcontext.Codec, admins *adminMiddleware.AdminTokenAuthenticator) {
	handler := &CommissionHandler{client: client, codec: codec}
	group := engine.Group("/api/v1/admin/commission-rules")
	group.Use(admins.RequireAdmin)
	group.GET("", handler.List)
	group.PUT("", handler.Upsert)
	group.POST("/preview", handler.Preview)
	group.DELETE("/:rule_id", handler.Delete)
}

var commissionErrors = exception.ErrorConfig{
	NotFoundCode:    "COMMISSION_RULE_NOT_FOUND",
	UnavailableCode: "DEPENDENCY_UNAVAILABLE",
	ReasonDomain:    "badminton.booking.block",
	Reasons:         []string{"VERSION_CONFLICT", "DEPENDENCY_UNAVAILABLE"},
}

func (h *CommissionHandler) rpcContext(c *gin.Context) (context.Context, bool) {
	claims, ok := adminMiddleware.VerifiedAdmin(c.Request.Context())
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "UNAUTHORIZED", "message": "Unauthorized"}})
		return nil, false
	}
	ctx, err := h.codec.OutgoingContext(request.RPCContext(c, platformService.AdminGateway), claims.Subject, claims.Authorization, claims.ExpiresAt.Time)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "UNAUTHORIZED", "message": "Unauthorized"}})
		return nil, false
	}
	return ctx, true
}

func (h *CommissionHandler) List(c *gin.Context) {
	ctx, ok := h.rpcContext(c)
	if !ok {
		return
	}
	result, err := h.client.ListCommissionRules(ctx, &bookingV1.ListCommissionRulesRequest{})
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, commissionErrors)
		return
	}
	items := make([]gin.H, 0, len(result.GetItems()))
	for _, rule := range result.GetItems() {
		items = append(items, commissionRule(rule))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type commissionRuleInput struct {
	Scope          string `json:"scope" binding:"required,oneof=PLATFORM ORGANIZATION VENUE"`
	OrganizationID string `json:"organization_id"`
	VenueID        string `json:"venue_id"`
	RateBPS        int32  `json:"rate_bps" binding:"min=0,max=10000"`
	FixedFeeVND    int64  `json:"fixed_fee_vnd" binding:"min=0"`
	MinFeeVND      int64  `json:"min_fee_vnd" binding:"min=0"`
	MaxFeeVND      *int64 `json:"max_fee_vnd" binding:"omitempty,min=0"`
	Note           string `json:"note" binding:"max=500"`
	Version        int32  `json:"version" binding:"min=0"`
}

func (h *CommissionHandler) Upsert(c *gin.Context) {
	var input commissionRuleInput
	if request.BindJSON(c, &input) {
		return
	}
	ctx, ok := h.rpcContext(c)
	if !ok {
		return
	}
	message := &bookingV1.UpsertCommissionRuleRequest{
		Scope: input.Scope, OrganizationId: input.OrganizationID, VenueId: input.VenueID, RateBps: input.RateBPS,
		FixedFeeVnd: input.FixedFeeVND, MinFeeVnd: input.MinFeeVND, Note: input.Note, Version: input.Version,
	}
	if input.MaxFeeVND != nil {
		message.HasMaxFee, message.MaxFeeVnd = true, *input.MaxFeeVND
	}
	result, err := h.client.UpsertCommissionRule(ctx, message)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, commissionErrors)
		return
	}
	c.JSON(http.StatusOK, gin.H{"rule": commissionRule(result.GetRule())})
}

func (h *CommissionHandler) Delete(c *gin.Context) {
	version, err := strconv.ParseInt(c.Query("version"), 10, 32)
	if err != nil || version <= 0 {
		exception.WriteInvalidRequestCode(c)
		return
	}
	ctx, ok := h.rpcContext(c)
	if !ok {
		return
	}
	_, err = h.client.DeleteCommissionRule(ctx, &bookingV1.DeleteCommissionRuleRequest{RuleId: c.Param("rule_id"), Version: int32(version)})
	exception.WriteGRPC(c, nil, err, http.StatusNoContent, commissionErrors)
}

func (h *CommissionHandler) Preview(c *gin.Context) {
	var input struct {
		OrganizationID string `json:"organization_id"`
		VenueID        string `json:"venue_id"`
		AmountVND      int64  `json:"amount_vnd" binding:"min=0,max=1000000000"`
	}
	if request.BindJSON(c, &input) {
		return
	}
	ctx, ok := h.rpcContext(c)
	if !ok {
		return
	}
	result, err := h.client.PreviewCommission(ctx, &bookingV1.PreviewCommissionRequest{OrganizationId: input.OrganizationID, VenueId: input.VenueID, AmountVnd: input.AmountVND})
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, commissionErrors)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"rule": commissionRule(result.GetRule()), "amount_vnd": result.GetAmountVnd(),
		"platform_fee_vnd": result.GetPlatformFeeVnd(), "venue_receivable_vnd": result.GetVenueReceivableVnd(),
	})
}

func commissionRule(rule *bookingV1.CommissionRule) gin.H {
	value := gin.H{
		"id": rule.GetId(), "scope": rule.GetScope(), "organization_id": rule.GetOrganizationId(), "venue_id": rule.GetVenueId(),
		"rate_bps": rule.GetRateBps(), "fixed_fee_vnd": rule.GetFixedFeeVnd(), "min_fee_vnd": rule.GetMinFeeVnd(), "max_fee_vnd": nil,
		"note": rule.GetNote(), "version": rule.GetVersion(), "updated_by": rule.GetUpdatedBy(), "updated_at": rule.GetUpdatedAt(),
	}
	if rule.GetHasMaxFee() {
		value["max_fee_vnd"] = rule.GetMaxFeeVnd()
	}
	return value
}
