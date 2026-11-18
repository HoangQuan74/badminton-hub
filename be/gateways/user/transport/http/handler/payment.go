package handler

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/exception"
	accessMiddleware "github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
	"google.golang.org/grpc"
)

const (
	maxPaymentImageBytes     = 5 * 1024 * 1024
	maxPaymentMultipartBytes = maxPaymentImageBytes + 64*1024
	// Payment images exceed gRPC's 4 MiB default receive size.
	maxPaymentMessageBytes = maxPaymentImageBytes + 1024*1024
)

var paymentFileCall = grpc.MaxCallRecvMsgSize(maxPaymentMessageBytes)

type PaymentDependencies struct {
	// Payments and PaymentCodec are nil when Payment is not configured.
	Payments     paymentV1.PaymentServiceClient
	PaymentCodec *authcontext.Codec
	JWTSecret    string
	Timeout      time.Duration
}

type PaymentHandler struct {
	payments paymentV1.PaymentServiceClient
	codec    *authcontext.Codec
}

// RegisterPayment exposes manual bank-transfer payments: customers pay a
// booking and upload evidence; venue owners keep the receiving account and
// owners or staff review evidence.
func RegisterPayment(engine *gin.Engine, dependencies PaymentDependencies) {
	handler := &PaymentHandler{payments: dependencies.Payments, codec: dependencies.PaymentCodec}
	authentication := accessMiddleware.NewAccessTokenAuthenticator(dependencies.JWTSecret)
	routes := engine.Group("")
	routes.Use(catalogRequestBudget(dependencies.Timeout))
	routes.Use(authentication.RequireAccessToken)

	customer := routes.Group("/api/v1/bookings/:booking_id/payment")
	customer.POST("", handler.StartBookingPayment)
	customer.GET("", handler.GetBookingPayment)
	customer.GET("/qr", handler.GetBookingPaymentQR)
	customer.POST("/evidence", handler.SubmitTransferEvidence)
	customer.GET("/evidence", handler.GetBookingPaymentEvidence)

	tenant := routes.Group("/api/v1/tenant")
	tenant.GET("/venues/:venue_id/payment-account", handler.GetVenuePaymentAccount)
	tenant.PUT("/venues/:venue_id/payment-account", handler.UpsertVenuePaymentAccount)
	tenant.PUT("/venues/:venue_id/payment-account/qr", handler.UploadVenuePaymentQR)
	tenant.GET("/venues/:venue_id/payment-account/qr", handler.GetVenuePaymentQR)
	tenant.GET("/venues/:venue_id/payments", handler.ListVenuePayments)
	tenant.GET("/payments/:payment_id/evidence", handler.GetTenantPaymentEvidence)
	tenant.POST("/payments/:payment_id/approve", handler.reviewPayment(true))
	tenant.POST("/payments/:payment_id/reject", handler.reviewPayment(false))
}

func (h *PaymentHandler) context(c *gin.Context) (context.Context, bool) {
	if h.payments == nil || h.codec == nil {
		exception.WriteDependencyUnavailable(c)
		return nil, false
	}
	ctx, err := signedContext(c, h.codec)
	if err != nil {
		exception.WriteScheduleError(c, err, "PAYMENT_NOT_FOUND")
		return nil, false
	}
	return ctx, true
}

func (h *PaymentHandler) writePayment(c *gin.Context, status int, result *paymentV1.PaymentResponse, err error) {
	if err != nil {
		exception.WriteScheduleError(c, err, "PAYMENT_NOT_FOUND")
		return
	}
	c.JSON(status, gin.H{"payment": mapPayment(result.GetPayment())})
}

func (h *PaymentHandler) StartBookingPayment(c *gin.Context) {
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.StartBookingPayment(ctx, &paymentV1.BookingPaymentRequest{BookingId: c.Param("booking_id")})
	h.writePayment(c, http.StatusOK, result, err)
}

func (h *PaymentHandler) GetBookingPayment(c *gin.Context) {
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.GetBookingPayment(ctx, &paymentV1.BookingPaymentRequest{BookingId: c.Param("booking_id")})
	h.writePayment(c, http.StatusOK, result, err)
}

func (h *PaymentHandler) SubmitTransferEvidence(c *gin.Context) {
	content, ok := readPaymentImage(c)
	if !ok {
		return
	}
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.SubmitTransferEvidence(ctx, &paymentV1.SubmitTransferEvidenceRequest{BookingId: c.Param("booking_id"), Content: content})
	h.writePayment(c, http.StatusOK, result, err)
}

func (h *PaymentHandler) GetBookingPaymentQR(c *gin.Context) {
	h.bookingFile(c, paymentV1.PaymentFileKind_PAYMENT_FILE_KIND_QR)
}

func (h *PaymentHandler) GetBookingPaymentEvidence(c *gin.Context) {
	h.bookingFile(c, paymentV1.PaymentFileKind_PAYMENT_FILE_KIND_EVIDENCE)
}

func (h *PaymentHandler) bookingFile(c *gin.Context, kind paymentV1.PaymentFileKind) {
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.GetBookingPaymentFile(ctx, &paymentV1.GetBookingPaymentFileRequest{BookingId: c.Param("booking_id"), Kind: kind}, paymentFileCall)
	writePaymentFile(c, result, err)
}

func (h *PaymentHandler) GetVenuePaymentAccount(c *gin.Context) {
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.GetVenuePaymentAccount(ctx, &paymentV1.VenueRequest{VenueId: c.Param("venue_id")})
	writePaymentAccount(c, result, err)
}

type paymentAccountRequest struct {
	BankName      string `json:"bank_name" binding:"required"`
	AccountNumber string `json:"account_number" binding:"required"`
	AccountName   string `json:"account_name" binding:"required"`
	Version       int64  `json:"version"`
}

func (h *PaymentHandler) UpsertVenuePaymentAccount(c *gin.Context) {
	var input paymentAccountRequest
	if request.BindJSON(c, &input) {
		return
	}
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.UpsertVenuePaymentAccount(ctx, &paymentV1.UpsertVenuePaymentAccountRequest{
		VenueId: c.Param("venue_id"), BankName: input.BankName, AccountNumber: input.AccountNumber, AccountName: input.AccountName, Version: input.Version,
	})
	writePaymentAccount(c, result, err)
}

func (h *PaymentHandler) UploadVenuePaymentQR(c *gin.Context) {
	content, ok := readPaymentImage(c)
	if !ok {
		return
	}
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.UploadVenuePaymentQR(ctx, &paymentV1.UploadVenuePaymentQRRequest{VenueId: c.Param("venue_id"), Content: content})
	writePaymentAccount(c, result, err)
}

func (h *PaymentHandler) GetVenuePaymentQR(c *gin.Context) {
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.GetVenuePaymentQR(ctx, &paymentV1.VenueRequest{VenueId: c.Param("venue_id")}, paymentFileCall)
	writePaymentFile(c, result, err)
}

func (h *PaymentHandler) ListVenuePayments(c *gin.Context) {
	limit, err := optionalInt32(c.Query("limit"))
	if err != nil {
		exception.WriteInvalidRequest(c, "limit must be a number.")
		return
	}
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.ListVenuePayments(ctx, &paymentV1.ListVenuePaymentsRequest{VenueId: c.Param("venue_id"), Status: c.Query("status"), Limit: limit})
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	items := make([]paymentJSON, 0, len(result.GetItems()))
	for _, item := range result.GetItems() {
		items = append(items, mapPayment(item))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *PaymentHandler) GetTenantPaymentEvidence(c *gin.Context) {
	ctx, ok := h.context(c)
	if !ok {
		return
	}
	result, err := h.payments.GetTenantPaymentEvidence(ctx, &paymentV1.PaymentRequest{PaymentId: c.Param("payment_id")}, paymentFileCall)
	writePaymentFile(c, result, err)
}

type reviewRequest struct {
	Note string `json:"note"`
}

func (h *PaymentHandler) reviewPayment(approve bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input reviewRequest
		if c.Request.ContentLength != 0 && request.BindJSON(c, &input) {
			return
		}
		ctx, ok := h.context(c)
		if !ok {
			return
		}
		result, err := h.payments.ReviewPayment(ctx, &paymentV1.ReviewPaymentRequest{PaymentId: c.Param("payment_id"), Approve: approve, Note: input.Note})
		h.writePayment(c, http.StatusOK, result, err)
	}
}

// readPaymentImage reads the multipart "file" field; Payment checks the type
// from the bytes.
func readPaymentImage(c *gin.Context) ([]byte, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPaymentMultipartBytes)
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		exception.WritePaymentImageInvalid(c)
		return nil, false
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxPaymentImageBytes+1))
	if err != nil || len(content) == 0 || len(content) > maxPaymentImageBytes {
		exception.WritePaymentImageInvalid(c)
		return nil, false
	}
	return content, true
}

func writePaymentFile(c *gin.Context, result *paymentV1.FileContentResponse, err error) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	if err != nil {
		exception.WriteScheduleError(c, err, "FILE_NOT_FOUND")
		return
	}
	c.Header("Content-Length", strconv.Itoa(len(result.GetContent())))
	c.Data(http.StatusOK, result.GetContentType(), result.GetContent())
}

type paymentAccountJSON struct {
	VenueID       string  `json:"venue_id"`
	BankName      string  `json:"bank_name"`
	AccountNumber string  `json:"account_number"`
	AccountName   string  `json:"account_name"`
	HasQR         bool    `json:"has_qr"`
	Version       int64   `json:"version"`
	UpdatedAt     *string `json:"updated_at"`
}

func mapPaymentAccount(value *paymentV1.PaymentAccount) paymentAccountJSON {
	return paymentAccountJSON{
		VenueID: value.GetVenueId(), BankName: value.GetBankName(), AccountNumber: value.GetAccountNumber(), AccountName: value.GetAccountName(),
		HasQR: value.GetHasQr(), Version: value.GetVersion(), UpdatedAt: optionalString(value.GetUpdatedAt()),
	}
}

func writePaymentAccount(c *gin.Context, result *paymentV1.PaymentAccountResponse, err error) {
	if err != nil {
		exception.WriteScheduleError(c, err, "VENUE_NOT_FOUND")
		return
	}
	c.JSON(http.StatusOK, gin.H{"configured": result.GetConfigured(), "account": mapPaymentAccount(result.GetAccount())})
}

type paymentJSON struct {
	ID                string             `json:"id"`
	BookingID         string             `json:"booking_id"`
	VenueID           string             `json:"venue_id"`
	CourtID           string             `json:"court_id"`
	Status            string             `json:"status"`
	Method            string             `json:"method"`
	AmountVND         int64              `json:"amount_vnd"`
	TransferReference string             `json:"transfer_reference"`
	Payee             paymentAccountJSON `json:"payee"`
	HasEvidence       bool               `json:"has_evidence"`
	ExpiresAt         string             `json:"expires_at"`
	SubmittedAt       *string            `json:"submitted_at"`
	ReviewedAt        *string            `json:"reviewed_at"`
	ReviewNote        string             `json:"review_note"`
	BookingSynced     bool               `json:"booking_synced"`
	Date              string             `json:"date"`
	Start             string             `json:"start"`
	End               string             `json:"end"`
	StartsAt          string             `json:"starts_at"`
	CreatedAt         string             `json:"created_at"`
}

func mapPayment(value *paymentV1.Payment) paymentJSON {
	return paymentJSON{
		ID: value.GetId(), BookingID: value.GetBookingId(), VenueID: value.GetVenueId(), CourtID: value.GetCourtId(), Status: value.GetStatus(),
		Method: value.GetMethod(), AmountVND: value.GetAmountVnd(), TransferReference: value.GetTransferReference(),
		Payee: mapPaymentAccount(value.GetPayee()), HasEvidence: value.GetHasEvidence(), ExpiresAt: value.GetExpiresAt(),
		SubmittedAt: optionalString(value.GetSubmittedAt()), ReviewedAt: optionalString(value.GetReviewedAt()), ReviewNote: value.GetReviewNote(),
		BookingSynced: value.GetBookingSynced(), Date: value.GetLocalDate(), Start: formatLocalTime(value.GetStartMinute()),
		End: formatLocalTime(value.GetEndMinute()), StartsAt: value.GetStartsAt(), CreatedAt: value.GetCreatedAt(),
	}
}
