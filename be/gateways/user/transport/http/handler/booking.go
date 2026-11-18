package handler

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/exception"
	accessMiddleware "github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

type BookingDependencies struct {
	Venues identityV1.IdentityVenueServiceClient
	// Bookings and BookingCodec are nil when Booking is not configured.
	Bookings     bookingV1.BookingServiceClient
	Commissions  bookingV1.BookingCommissionServiceClient
	BookingCodec *authcontext.Codec
	JWTSecret    string
	Timeout      time.Duration
}

type BookingHandler struct {
	venues      identityV1.IdentityVenueServiceClient
	bookings    bookingV1.BookingServiceClient
	commissions bookingV1.BookingCommissionServiceClient
	codec       *authcontext.Codec
}

func RegisterBooking(engine *gin.Engine, dependencies BookingDependencies) {
	handler := &BookingHandler{venues: dependencies.Venues, bookings: dependencies.Bookings, commissions: dependencies.Commissions, codec: dependencies.BookingCodec}
	authentication := accessMiddleware.NewAccessTokenAuthenticator(dependencies.JWTSecret)
	routes := engine.Group("")
	routes.Use(catalogRequestBudget(dependencies.Timeout))
	routes.GET("/api/v1/venue-search", handler.SearchVenues)
	routes.GET("/api/v1/venues/:venue_id/availability", handler.GetAvailability)

	customer := routes.Group("/api/v1/bookings")
	customer.Use(authentication.RequireAccessToken)
	customer.POST("", handler.CreateHold)
	customer.GET("", handler.ListMyBookings)
	customer.GET("/:booking_id", handler.GetMyBooking)

	tenant := routes.Group("/api/v1/tenant")
	tenant.Use(authentication.RequireAccessToken)
	tenant.GET("/venues/:venue_id/commission", handler.GetVenueCommission)
}

// GetVenueCommission shows the venue's owner and staff the platform fee
// charged on their online bookings. Customers never see commission data.
func (h *BookingHandler) GetVenueCommission(c *gin.Context) {
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	if h.commissions == nil {
		exception.WriteDependencyUnavailable(c)
		return
	}
	result, err := h.commissions.GetVenueCommission(ctx, &bookingV1.GetVenueCommissionRequest{VenueId: c.Param("venue_id")})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	rule := result.GetRule()
	var maxFee *int64
	if rule.GetHasMaxFee() {
		value := rule.GetMaxFeeVnd()
		maxFee = &value
	}
	c.JSON(http.StatusOK, gin.H{"commission": gin.H{
		"scope": rule.GetScope(), "rate_bps": rule.GetRateBps(), "fixed_fee_vnd": rule.GetFixedFeeVnd(),
		"min_fee_vnd": rule.GetMinFeeVnd(), "max_fee_vnd": maxFee, "updated_at": rule.GetUpdatedAt(),
	}})
}

func (h *BookingHandler) context(c *gin.Context) (context.Context, bool) {
	if h.bookings == nil || h.codec == nil {
		exception.WriteDependencyUnavailable(c)
		return nil, false
	}
	ctx, err := signedContext(c, h.codec)
	if err != nil {
		exception.WriteScheduleError(c, err, "BOOKING_NOT_FOUND")
		return nil, false
	}
	return ctx, true
}

type venueSearchItem struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id"`
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	Address        string `json:"address"`
	Timezone       string `json:"timezone"`
	AvailableSlots *int32 `json:"available_slots"`
	MinPriceVND    *int64 `json:"min_price_vnd"`
}

// SearchVenues filters published venues by text and, when a date is given, by
// free slots in the time window and an optional maximum slot price.
func (h *BookingHandler) SearchVenues(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	date := strings.TrimSpace(c.Query("date"))
	var from, to, duration int32
	var maxPrice int64
	var err error
	if from, err = optionalTime(c.Query("start")); err == nil {
		if to, err = optionalTime(c.Query("end")); err == nil {
			if duration, err = optionalInt32(c.Query("duration")); err == nil {
				maxPrice, err = strconv.ParseInt(defaultString(c.Query("max_price"), "0"), 10, 64)
			}
		}
	}
	if err != nil || len([]rune(query)) > 100 || maxPrice < 0 {
		exception.WriteInvalidRequest(c, "Invalid search filters.")
		return
	}

	venues, err := h.venues.SearchPublicVenues(request.RPCContext(c, platformService.UserGateway), &identityV1.TenantSearchPublicVenuesRequest{Query: query})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	items := make([]venueSearchItem, 0, len(venues.GetItems()))
	for _, venue := range venues.GetItems() {
		items = append(items, venueSearchItem{ID: venue.GetId(), OrganizationID: venue.GetOrganizationId(), Name: venue.GetName(), Slug: venue.GetSlug(), Address: venue.GetAddress(), Timezone: venue.GetTimezone()})
	}
	if date == "" || len(items) == 0 {
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}

	ctx, ok := h.context(c)
	if !ok {
		return
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	availability, err := h.bookings.SearchAvailability(ctx, &bookingV1.SearchAvailabilityRequest{VenueIds: ids, LocalDate: date, FromMinute: from, ToMinute: to, DurationMinutes: duration})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	byVenue := map[string]*bookingV1.VenueAvailability{}
	for _, item := range availability.GetItems() {
		byVenue[item.GetVenueId()] = item
	}
	filtered := make([]venueSearchItem, 0, len(items))
	for _, item := range items {
		summary, found := byVenue[item.ID]
		if !found || summary.GetAvailableSlots() == 0 || (maxPrice > 0 && summary.GetMinPriceVnd() > maxPrice) {
			continue
		}
		slots, price := summary.GetAvailableSlots(), summary.GetMinPriceVnd()
		item.AvailableSlots, item.MinPriceVND = &slots, &price
		filtered = append(filtered, item)
	}
	c.JSON(http.StatusOK, gin.H{"items": filtered})
}

type availableSlotJSON struct {
	CourtID   string `json:"court_id"`
	CourtName string `json:"court_name"`
	Start     string `json:"start"`
	End       string `json:"end"`
	StartsAt  string `json:"starts_at"`
	EndsAt    string `json:"ends_at"`
	TotalVND  int64  `json:"total_vnd"`
}

func (h *BookingHandler) GetAvailability(c *gin.Context) {
	duration, err := optionalInt32(c.Query("duration"))
	if err != nil || c.Query("date") == "" {
		exception.WriteInvalidRequest(c, "date is required; duration must be a number of minutes.")
		return
	}
	// Identity decides public visibility (venue and organization status).
	if _, err := h.venues.GetPublicVenueByID(request.RPCContext(c, platformService.UserGateway), &identityV1.TenantGetPublicVenueByIDRequest{VenueId: c.Param("venue_id")}); err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.bookings.GetAvailability(ctx, &bookingV1.GetAvailabilityRequest{VenueId: c.Param("venue_id"), LocalDate: c.Query("date"), DurationMinutes: duration})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	slots := make([]availableSlotJSON, 0, len(result.GetSlots()))
	for _, slot := range result.GetSlots() {
		slots = append(slots, availableSlotJSON{
			CourtID: slot.GetCourtId(), CourtName: slot.GetCourtName(), Start: formatLocalTime(slot.GetStartMinute()), End: formatLocalTime(slot.GetEndMinute()),
			StartsAt: slot.GetStartsAt(), EndsAt: slot.GetEndsAt(), TotalVND: slot.GetTotalVnd(),
		})
	}
	c.JSON(http.StatusOK, gin.H{"venue_id": result.GetVenueId(), "timezone": result.GetTimezone(), "date": result.GetLocalDate(), "slots": slots})
}

type holdRequest struct {
	CourtID string `json:"court_id" binding:"required"`
	Date    string `json:"date" binding:"required"`
	Start   string `json:"start" binding:"required"`
	End     string `json:"end" binding:"required"`
}

func (h *BookingHandler) CreateHold(c *gin.Context) {
	key := strings.TrimSpace(c.GetHeader(idempotencyKeyHeader))
	if len(key) < 8 || len(key) > 128 {
		exception.WriteInvalidRequest(c, "Idempotency-Key header (8-128 characters) is required.")
		return
	}
	var input holdRequest
	if request.BindJSON(c, &input) {
		return
	}
	start, startErr := parseLocalTime(input.Start)
	end, endErr := parseLocalTime(input.End)
	if startErr != nil || endErr != nil {
		exception.WriteInvalidRequest(c, "start and end must be HH:MM.")
		return
	}
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.bookings.CreateHold(ctx, &bookingV1.CreateHoldRequest{CourtId: input.CourtID, LocalDate: input.Date, StartMinute: start, EndMinute: end, IdempotencyKey: key})
	if err != nil {
		exception.WriteScheduleError(c, err, "COURT_NOT_FOUND")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"booking": mapBooking(result.GetBooking())})
}

func (h *BookingHandler) GetMyBooking(c *gin.Context) {
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.bookings.GetMyBooking(ctx, &bookingV1.GetBookingRequest{BookingId: c.Param("booking_id")})
	if err != nil {
		exception.WriteScheduleError(c, err, "BOOKING_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, gin.H{"booking": mapBooking(result.GetBooking())})
}

func (h *BookingHandler) ListMyBookings(c *gin.Context) {
	limit, err := optionalInt32(c.Query("limit"))
	if err != nil {
		exception.WriteInvalidRequest(c, "limit must be a number.")
		return
	}
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.bookings.ListMyBookings(ctx, &bookingV1.ListMyBookingsRequest{Limit: limit, Cursor: c.Query("cursor")})
	if err != nil {
		exception.WriteScheduleError(c, err, "BOOKING_NOT_FOUND")
		return
	}
	items := make([]bookingJSON, 0, len(result.GetItems()))
	for _, item := range result.GetItems() {
		items = append(items, mapBooking(item))
	}
	var next *string
	if result.GetNextCursor() != "" {
		value := result.GetNextCursor()
		next = &value
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": next})
}

type bookingPriceLineJSON struct {
	Start           string `json:"start"`
	End             string `json:"end"`
	PricePerHourVND int64  `json:"price_per_hour_vnd"`
	AmountVND       int64  `json:"amount_vnd"`
}

type bookingJSON struct {
	ID                 string                 `json:"id"`
	CourtID            string                 `json:"court_id"`
	VenueID            string                 `json:"venue_id"`
	Status             string                 `json:"status"`
	Date               string                 `json:"date"`
	Start              string                 `json:"start"`
	End                string                 `json:"end"`
	Timezone           string                 `json:"timezone"`
	StartsAt           string                 `json:"starts_at"`
	EndsAt             string                 `json:"ends_at"`
	HoldExpiresAt      *string                `json:"hold_expires_at"`
	TotalVND           int64                  `json:"total_vnd"`
	PriceLines         []bookingPriceLineJSON `json:"price_lines"`
	CancellationPolicy string                 `json:"cancellation_policy"`
	CreatedAt          string                 `json:"created_at"`
}

func mapBooking(value *bookingV1.Booking) bookingJSON {
	result := bookingJSON{
		ID: value.GetId(), CourtID: value.GetCourtId(), VenueID: value.GetVenueId(), Status: value.GetStatus(), Date: value.GetLocalDate(),
		Start: formatLocalTime(value.GetStartMinute()), End: formatLocalTime(value.GetEndMinute()), Timezone: value.GetTimezone(),
		StartsAt: value.GetStartsAt(), EndsAt: value.GetEndsAt(), HoldExpiresAt: optionalString(value.GetHoldExpiresAt()),
		TotalVND: value.GetTotalAmountVnd(), PriceLines: []bookingPriceLineJSON{}, CancellationPolicy: value.GetCancellationPolicyCode(), CreatedAt: value.GetCreatedAt(),
	}
	for _, line := range value.GetPriceLines() {
		result.PriceLines = append(result.PriceLines, bookingPriceLineJSON{Start: formatLocalTime(line.GetStartMinute()), End: formatLocalTime(line.GetEndMinute()), PricePerHourVND: line.GetPricePerHourVnd(), AmountVND: line.GetAmountVnd()})
	}
	return result
}

func optionalTime(value string) (int32, error) {
	if value == "" {
		return 0, nil
	}
	return parseLocalTime(value)
}

func optionalInt32(value string) (int32, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil || parsed < 0 {
		return 0, strconv.ErrSyntax
	}
	return int32(parsed), nil
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
