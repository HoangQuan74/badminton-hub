package exception

import (
	"net/http"

	"github.com/gin-gonic/gin"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	catalogScheduleDomain = "badminton.catalog.schedule"
	bookingBlockDomain    = "badminton.booking.block"
	paymentDomain         = "badminton.payment"
)

type reasonRule struct {
	status  int
	message string
}

// Only these upstream reasons reach clients; upstream messages never do.
var scheduleReasons = map[string]map[string]reasonRule{
	catalogScheduleDomain: {
		"VENUE_NOT_SYNCED":        {http.StatusConflict, "Venue data is still synchronizing. Please retry shortly."},
		"VERSION_CONFLICT":        {http.StatusConflict, "The data changed since it was loaded. Reload and try again."},
		"INVALID_OPERATING_HOURS": {http.StatusBadRequest, "Operating hours are invalid."},
		"EXCEPTION_DATE_EXISTS":   {http.StatusConflict, "An exception already exists for this date."},
		"PRICING_RULE_CONFLICT":   {http.StatusBadRequest, "Pricing rules with the same scope and priority overlap."},
		"PRICE_NOT_CONFIGURED":    {http.StatusUnprocessableEntity, "No price is configured for the requested time."},
		"OUTSIDE_OPERATING_HOURS": {http.StatusUnprocessableEntity, "The requested time is outside operating hours."},
		"INVALID_SLOT_ALIGNMENT":  {http.StatusUnprocessableEntity, "The requested time does not match the court slot interval."},
	},
	bookingBlockDomain: {
		"COURT_TIME_UNAVAILABLE":   {http.StatusConflict, "The court is already occupied at that time."},
		"IDEMPOTENCY_KEY_REUSED":   {http.StatusUnprocessableEntity, "This Idempotency-Key was used for a different request."},
		"BLOCK_ALREADY_RELEASED":   {http.StatusConflict, "The block has already been released."},
		"DEPENDENCY_UNAVAILABLE":   {http.StatusServiceUnavailable, "A dependency is unavailable. Please retry."},
		"BOOKING_SLOT_UNAVAILABLE": {http.StatusConflict, "This slot was just taken. Please choose another time."},
		"PRICE_NOT_CONFIGURED":     {http.StatusUnprocessableEntity, "No price is configured for the requested time."},
		"OUTSIDE_OPERATING_HOURS":  {http.StatusUnprocessableEntity, "The requested time is outside operating hours."},
		"INVALID_SLOT_ALIGNMENT":   {http.StatusUnprocessableEntity, "The requested time does not match the court slot interval."},
		"BOOKING_NOT_PAYABLE":      {http.StatusConflict, "This booking can no longer be paid; its hold has expired or it was already decided."},
	},
	paymentDomain: {
		"VERSION_CONFLICT":               {http.StatusConflict, "The data changed since it was loaded. Reload and try again."},
		"PAYMENT_ACCOUNT_NOT_CONFIGURED": {http.StatusConflict, "This venue has not set up a receiving bank account yet."},
		"BOOKING_NOT_PAYABLE":            {http.StatusConflict, "This booking can no longer be paid; its hold has expired or it was already decided."},
		"EVIDENCE_ALREADY_SUBMITTED":     {http.StatusConflict, "Transfer evidence was already submitted for this booking."},
		"PAYMENT_NOT_REVIEWABLE":         {http.StatusConflict, "This payment was already decided or is not waiting for review."},
		"IMAGE_INVALID":                  {http.StatusBadRequest, "Upload one JPEG, PNG or WebP image of at most 5 MiB."},
		"DEPENDENCY_UNAVAILABLE":         {http.StatusServiceUnavailable, "A dependency is unavailable. Please retry."},
	},
}

type timeConflict struct {
	Kind     string `json:"kind"`
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
}

// WriteScheduleError maps Catalog schedule/pricing and Booking block errors.
func WriteScheduleError(c *gin.Context, err error, notFoundCode string) {
	value := status.Convert(err)
	httpStatus, code, message := http.StatusInternalServerError, "INTERNAL_ERROR", "The request could not be completed."
	switch value.Code() {
	case codes.InvalidArgument:
		httpStatus, code, message = http.StatusBadRequest, "INVALID_REQUEST", "Invalid request."
	case codes.Unauthenticated:
		httpStatus, code, message = http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required."
	case codes.PermissionDenied:
		httpStatus, code, message = http.StatusForbidden, "FORBIDDEN", "You do not have access to this resource."
	case codes.NotFound:
		httpStatus, code, message = http.StatusNotFound, notFoundCode, "Resource not found."
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		httpStatus, code, message = http.StatusConflict, "INVALID_STATE", "The request conflicts with the current state."
	case codes.Unavailable:
		httpStatus, code, message = http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "A dependency is unavailable. Please retry."
	case codes.DeadlineExceeded:
		httpStatus, code, message = http.StatusGatewayTimeout, "DEPENDENCY_TIMEOUT", "A dependency timed out. Please retry."
	}

	var conflicts []timeConflict
	for _, detail := range value.Details() {
		switch detail := detail.(type) {
		case *errdetails.ErrorInfo:
			if rule, ok := scheduleReasons[detail.Domain][detail.Reason]; ok {
				httpStatus, code, message = rule.status, detail.Reason, rule.message
			}
		case *bookingV1.CourtTimeConflict:
			for _, item := range detail.GetRanges() {
				conflicts = append(conflicts, timeConflict{Kind: item.GetKind(), StartsAt: item.GetStartsAt(), EndsAt: item.GetEndsAt()})
			}
		}
	}

	body := gin.H{"code": code, "message": message}
	if code == "COURT_TIME_UNAVAILABLE" {
		if conflicts == nil {
			conflicts = []timeConflict{}
		}
		body["details"] = gin.H{"conflicts": conflicts}
	}
	c.JSON(httpStatus, gin.H{"error": body})
}

// WriteInvalidRequest reports malformed HTTP input before any upstream call.
func WriteInvalidRequest(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "INVALID_REQUEST", "message": message}})
}

// WriteDependencyUnavailable reports a dependency that is not configured.
func WriteDependencyUnavailable(c *gin.Context) {
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "DEPENDENCY_UNAVAILABLE", "message": "A dependency is unavailable. Please retry."}})
}
