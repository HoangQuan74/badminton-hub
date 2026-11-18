package handler

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/exception"
	accessMiddleware "github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

const idempotencyKeyHeader = "Idempotency-Key"

type ScheduleDependencies struct {
	Venues       identityV1.IdentityVenueServiceClient
	Schedules    catalogV2.CatalogScheduleServiceClient
	CatalogCodec *authcontext.Codec
	// Blocks and BookingCodec are nil when Booking is not configured.
	Blocks       bookingV1.BookingBlockServiceClient
	BookingCodec *authcontext.Codec
	JWTSecret    string
	Timeout      time.Duration
}

type ScheduleHandler struct {
	venues       identityV1.IdentityVenueServiceClient
	schedules    catalogV2.CatalogScheduleServiceClient
	catalogCodec *authcontext.Codec
	blocks       bookingV1.BookingBlockServiceClient
	bookingCodec *authcontext.Codec
}

func RegisterSchedule(engine *gin.Engine, dependencies ScheduleDependencies) {
	handler := &ScheduleHandler{
		venues:       dependencies.Venues,
		schedules:    dependencies.Schedules,
		catalogCodec: dependencies.CatalogCodec,
		blocks:       dependencies.Blocks,
		bookingCodec: dependencies.BookingCodec,
	}
	authentication := accessMiddleware.NewAccessTokenAuthenticator(dependencies.JWTSecret)
	routes := engine.Group("")
	routes.Use(catalogRequestBudget(dependencies.Timeout))
	routes.GET("/api/v1/venues/:venue_id/operating-hours", handler.GetPublicOperatingHours)

	tenant := routes.Group("/api/v1/tenant")
	tenant.Use(authentication.RequireAccessToken)
	tenant.GET("/venues/:venue_id/operating-hours", handler.GetOperatingHours)
	tenant.PUT("/venues/:venue_id/operating-hours", handler.ReplaceOperatingHours)
	tenant.POST("/venues/:venue_id/operating-hour-exceptions", handler.CreateScheduleException)
	tenant.DELETE("/operating-hour-exceptions/:exception_id", handler.DeleteScheduleException)
	tenant.GET("/venues/:venue_id/pricing-rules", handler.GetPricingRules)
	tenant.PUT("/venues/:venue_id/pricing-rules", handler.ReplacePricingRules)
	tenant.POST("/venues/:venue_id/price-quotes", handler.QuotePrice)
	tenant.GET("/venues/:venue_id/court-blocks", handler.ListCourtBlocks)
	tenant.POST("/courts/:court_id/blocks", handler.CreateCourtBlock)
	tenant.DELETE("/court-blocks/:block_id", handler.ReleaseCourtBlock)
}

// signedContext forwards the verified user (or the Gateway itself for public
// reads) to one audience; the codec pins that audience.
func signedContext(c *gin.Context, codec *authcontext.Codec) (context.Context, error) {
	ctx := request.RPCContext(c, platformService.UserGateway)
	if claims, ok := accessMiddleware.VerifiedAccess(c.Request.Context()); ok {
		return codec.OutgoingContext(ctx, claims.Subject, claims.Authorization, claims.ExpiresAt.Time)
	}
	return codec.OutgoingContext(ctx, platformService.UserGateway, nil, time.Time{})
}

func (h *ScheduleHandler) catalogContext(c *gin.Context) (context.Context, bool) {
	ctx, err := signedContext(c, h.catalogCodec)
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return nil, false
	}
	return ctx, true
}

func (h *ScheduleHandler) bookingContext(c *gin.Context) (context.Context, bool) {
	if h.blocks == nil || h.bookingCodec == nil {
		exception.WriteDependencyUnavailable(c)
		return nil, false
	}
	ctx, err := signedContext(c, h.bookingCodec)
	if err != nil {
		exception.WriteScheduleError(c, err, "COURT_BLOCK_NOT_FOUND")
		return nil, false
	}
	return ctx, true
}

func (h *ScheduleHandler) GetPublicOperatingHours(c *gin.Context) {
	// Identity decides public visibility (venue and organization status).
	if _, err := h.venues.GetPublicVenueByID(request.RPCContext(c, platformService.UserGateway), &identityV1.TenantGetPublicVenueByIDRequest{VenueId: c.Param("venue_id")}); err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	ctx, ok := h.catalogContext(c)
	if !ok {
		return
	}
	result, err := h.schedules.GetPublicVenueSchedule(ctx, &catalogV2.GetVenueScheduleRequest{VenueId: c.Param("venue_id")})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, mapSchedule(result.GetSchedule()))
}

func (h *ScheduleHandler) GetOperatingHours(c *gin.Context) {
	ctx, ok := h.catalogContext(c)
	if !ok {
		return
	}
	result, err := h.schedules.GetVenueSchedule(ctx, &catalogV2.GetVenueScheduleRequest{VenueId: c.Param("venue_id")})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, mapSchedule(result.GetSchedule()))
}

type replaceOperatingHoursRequest struct {
	Version *int32             `json:"version" binding:"required"`
	Days    []operatingDayJSON `json:"days" binding:"max=7"`
}

func (h *ScheduleHandler) ReplaceOperatingHours(c *gin.Context) {
	var input replaceOperatingHoursRequest
	if request.BindJSON(c, &input) {
		return
	}
	days := make([]*catalogV2.OperatingDay, 0, len(input.Days))
	for _, day := range input.Days {
		opens, err := parseLocalTime(day.Opens)
		if err != nil {
			exception.WriteInvalidRequest(c, "opens must be HH:MM.")
			return
		}
		closes, err := parseLocalTime(day.Closes)
		if err != nil {
			exception.WriteInvalidRequest(c, "closes must be HH:MM.")
			return
		}
		days = append(days, &catalogV2.OperatingDay{DayOfWeek: day.DayOfWeek, OpensMinute: opens, ClosesMinute: closes})
	}
	ctx, ok := h.catalogContext(c)
	if !ok {
		return
	}
	result, err := h.schedules.ReplaceOperatingHours(ctx, &catalogV2.ReplaceOperatingHoursRequest{VenueId: c.Param("venue_id"), ExpectedVersion: *input.Version, Days: days})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, mapSchedule(result.GetSchedule()))
}

type scheduleExceptionRequest struct {
	Date     string  `json:"date" binding:"required"`
	IsClosed *bool   `json:"is_closed" binding:"required"`
	Opens    *string `json:"opens"`
	Closes   *string `json:"closes"`
	Reason   string  `json:"reason" binding:"max=200"`
}

func (h *ScheduleHandler) CreateScheduleException(c *gin.Context) {
	var input scheduleExceptionRequest
	if request.BindJSON(c, &input) {
		return
	}
	message := &catalogV2.CreateScheduleExceptionRequest{VenueId: c.Param("venue_id"), LocalDate: input.Date, IsClosed: *input.IsClosed, Reason: input.Reason}
	if !*input.IsClosed {
		if input.Opens == nil || input.Closes == nil {
			exception.WriteInvalidRequest(c, "opens and closes are required when the venue is open.")
			return
		}
		opens, openErr := parseLocalTime(*input.Opens)
		closes, closeErr := parseLocalTime(*input.Closes)
		if openErr != nil || closeErr != nil {
			exception.WriteInvalidRequest(c, "opens and closes must be HH:MM.")
			return
		}
		message.OpensMinute, message.ClosesMinute = opens, closes
	}
	ctx, ok := h.catalogContext(c)
	if !ok {
		return
	}
	result, err := h.schedules.CreateScheduleException(ctx, message)
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"exception": mapException(result.GetException())})
}

func (h *ScheduleHandler) DeleteScheduleException(c *gin.Context) {
	ctx, ok := h.catalogContext(c)
	if !ok {
		return
	}
	if _, err := h.schedules.DeleteScheduleException(ctx, &catalogV2.DeleteScheduleExceptionRequest{ExceptionId: c.Param("exception_id")}); err != nil {
		exception.WriteScheduleError(c, err, "SCHEDULE_EXCEPTION_NOT_FOUND")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *ScheduleHandler) GetPricingRules(c *gin.Context) {
	ctx, ok := h.catalogContext(c)
	if !ok {
		return
	}
	result, err := h.schedules.GetPricingRules(ctx, &catalogV2.GetPricingRulesRequest{VenueId: c.Param("venue_id")})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, mapPricingRules(result))
}

type replacePricingRulesRequest struct {
	Version *int32            `json:"version" binding:"required"`
	Rules   []pricingRuleJSON `json:"rules" binding:"max=200"`
}

func (h *ScheduleHandler) ReplacePricingRules(c *gin.Context) {
	var input replacePricingRulesRequest
	if request.BindJSON(c, &input) {
		return
	}
	rules := make([]*catalogV2.PricingRule, 0, len(input.Rules))
	for _, rule := range input.Rules {
		start, startErr := parseLocalTime(rule.Start)
		end, endErr := parseLocalTime(rule.End)
		if startErr != nil || endErr != nil {
			exception.WriteInvalidRequest(c, "start and end must be HH:MM.")
			return
		}
		courtID := ""
		if rule.CourtID != nil {
			courtID = strings.TrimSpace(*rule.CourtID)
		}
		rules = append(rules, &catalogV2.PricingRule{
			CourtId:         courtID,
			DayType:         rule.DayType,
			StartMinute:     start,
			EndMinute:       end,
			PricePerHourVnd: rule.PricePerHourVND,
			Priority:        rule.Priority,
		})
	}
	ctx, ok := h.catalogContext(c)
	if !ok {
		return
	}
	result, err := h.schedules.ReplacePricingRules(ctx, &catalogV2.ReplacePricingRulesRequest{VenueId: c.Param("venue_id"), ExpectedVersion: *input.Version, Rules: rules})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, mapPricingRules(result))
}

type priceQuoteRequest struct {
	CourtID string `json:"court_id" binding:"required"`
	Date    string `json:"date" binding:"required"`
	Start   string `json:"start" binding:"required"`
	End     string `json:"end" binding:"required"`
}

func (h *ScheduleHandler) QuotePrice(c *gin.Context) {
	var input priceQuoteRequest
	if request.BindJSON(c, &input) {
		return
	}
	start, startErr := parseLocalTime(input.Start)
	end, endErr := parseLocalTime(input.End)
	if startErr != nil || endErr != nil {
		exception.WriteInvalidRequest(c, "start and end must be HH:MM.")
		return
	}
	ctx, ok := h.catalogContext(c)
	if !ok {
		return
	}
	result, err := h.schedules.QuotePrice(ctx, &catalogV2.QuotePriceRequest{VenueId: c.Param("venue_id"), CourtId: input.CourtID, LocalDate: input.Date, StartMinute: start, EndMinute: end})
	if err != nil {
		exception.WriteScheduleError(c, err, "COURT_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, mapPriceQuote(result))
}

func (h *ScheduleHandler) ListCourtBlocks(c *gin.Context) {
	date := c.Query("date")
	if date == "" {
		exception.WriteInvalidRequest(c, "date is required.")
		return
	}
	ctx, ok := h.bookingContext(c)
	if !ok {
		return
	}
	result, err := h.blocks.ListCourtBlocks(ctx, &bookingV1.ListCourtBlocksRequest{VenueId: c.Param("venue_id"), LocalDate: date})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	items := make([]courtBlockJSON, 0, len(result.GetItems()))
	for _, item := range result.GetItems() {
		items = append(items, mapCourtBlock(item))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type courtBlockRequest struct {
	Date   string `json:"date" binding:"required"`
	Start  string `json:"start" binding:"required"`
	End    string `json:"end" binding:"required"`
	Reason string `json:"reason" binding:"required"`
	Note   string `json:"note" binding:"max=500"`
}

func (h *ScheduleHandler) CreateCourtBlock(c *gin.Context) {
	key := strings.TrimSpace(c.GetHeader(idempotencyKeyHeader))
	if len(key) < 8 || len(key) > 128 {
		exception.WriteInvalidRequest(c, "Idempotency-Key header (8-128 characters) is required.")
		return
	}
	var input courtBlockRequest
	if request.BindJSON(c, &input) {
		return
	}
	start, startErr := parseLocalTime(input.Start)
	end, endErr := parseLocalTime(input.End)
	if startErr != nil || endErr != nil {
		exception.WriteInvalidRequest(c, "start and end must be HH:MM.")
		return
	}
	ctx, ok := h.bookingContext(c)
	if !ok {
		return
	}
	result, err := h.blocks.CreateCourtBlock(ctx, &bookingV1.CreateCourtBlockRequest{
		CourtId:        c.Param("court_id"),
		LocalDate:      input.Date,
		StartMinute:    start,
		EndMinute:      end,
		Reason:         input.Reason,
		Note:           input.Note,
		IdempotencyKey: key,
	})
	if err != nil {
		exception.WriteScheduleError(c, err, "COURT_NOT_FOUND")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"block": mapCourtBlock(result.GetBlock())})
}

func (h *ScheduleHandler) ReleaseCourtBlock(c *gin.Context) {
	ctx, ok := h.bookingContext(c)
	if !ok {
		return
	}
	result, err := h.blocks.ReleaseCourtBlock(ctx, &bookingV1.ReleaseCourtBlockRequest{BlockId: c.Param("block_id")})
	if err != nil {
		exception.WriteScheduleError(c, err, "COURT_BLOCK_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, gin.H{"block": mapCourtBlock(result.GetBlock())})
}
