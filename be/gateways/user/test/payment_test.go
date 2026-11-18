package test

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/handler"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const gatewayTestPaymentSecret = "gateway-test-payment-signing-secret-with-32-characters"

type paymentClientStub struct {
	paymentV1.PaymentServiceClient
	evidence []byte
	review   *paymentV1.ReviewPaymentRequest
	upsert   *paymentV1.UpsertVenuePaymentAccountRequest
	err      error
}

func paymentMessage(status string) *paymentV1.Payment {
	return &paymentV1.Payment{
		Id: "p1", BookingId: "b1", Status: status, Method: "MANUAL_TRANSFER", AmountVnd: 150_000, TransferReference: "BHABCDEFGH",
		Payee:     &paymentV1.PaymentAccount{BankName: "ACB", AccountNumber: "12345678", AccountName: "OWNER", HasQr: true},
		ExpiresAt: "2026-12-02T03:15:00Z", StartMinute: 1020, EndMinute: 1080, BookingSynced: true,
	}
}

func (p *paymentClientStub) StartBookingPayment(context.Context, *paymentV1.BookingPaymentRequest, ...grpc.CallOption) (*paymentV1.PaymentResponse, error) {
	if p.err != nil {
		return nil, p.err
	}
	return &paymentV1.PaymentResponse{Payment: paymentMessage("AWAITING_TRANSFER")}, nil
}

func (p *paymentClientStub) SubmitTransferEvidence(_ context.Context, request *paymentV1.SubmitTransferEvidenceRequest, _ ...grpc.CallOption) (*paymentV1.PaymentResponse, error) {
	p.evidence = request.GetContent()
	return &paymentV1.PaymentResponse{Payment: paymentMessage("PENDING_REVIEW")}, nil
}

func (p *paymentClientStub) GetBookingPaymentFile(context.Context, *paymentV1.GetBookingPaymentFileRequest, ...grpc.CallOption) (*paymentV1.FileContentResponse, error) {
	return &paymentV1.FileContentResponse{ContentType: "image/png", Content: []byte("png-bytes")}, nil
}

func (p *paymentClientStub) UpsertVenuePaymentAccount(_ context.Context, request *paymentV1.UpsertVenuePaymentAccountRequest, _ ...grpc.CallOption) (*paymentV1.PaymentAccountResponse, error) {
	p.upsert = request
	return &paymentV1.PaymentAccountResponse{Configured: true, Account: &paymentV1.PaymentAccount{VenueId: request.GetVenueId(), BankName: request.GetBankName(), Version: 1}}, nil
}

func (p *paymentClientStub) ReviewPayment(_ context.Context, request *paymentV1.ReviewPaymentRequest, _ ...grpc.CallOption) (*paymentV1.PaymentResponse, error) {
	p.review = request
	if p.err != nil {
		return nil, p.err
	}
	return &paymentV1.PaymentResponse{Payment: paymentMessage("FAILED")}, nil
}

func paymentTestRouter(t *testing.T, payments *paymentClientStub) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dependencies := handler.PaymentDependencies{JWTSecret: gatewayTestJWTSecret, Timeout: 2 * time.Second}
	if payments != nil {
		codec, err := authcontext.NewCodec(gatewayTestPaymentSecret, "user-gateway", "payment")
		if err != nil {
			t.Fatal(err)
		}
		dependencies.Payments, dependencies.PaymentCodec = payments, codec
	}
	router := gin.New()
	handler.RegisterPayment(router, dependencies)
	return router
}

func paymentReason(code codes.Code, reason string) error {
	value, _ := status.New(code, "upstream detail").WithDetails(&errdetails.ErrorInfo{Domain: "badminton.payment", Reason: reason})
	return value.Err()
}

func TestCustomerPaymentRoutes(t *testing.T) {
	payments := &paymentClientStub{}
	router := paymentTestRouter(t, payments)
	if response, _ := serve(t, router, http.MethodPost, "/api/v1/bookings/b1/payment", "", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", response.Code)
	}
	auth := map[string]string{"Authorization": "Bearer " + gatewayAccessToken(t)}
	response, body := serve(t, router, http.MethodPost, "/api/v1/bookings/b1/payment", "", auth)
	payment := body["payment"].(map[string]any)
	if response.Code != http.StatusOK || payment["transfer_reference"] != "BHABCDEFGH" || payment["start"] != "17:00" || payment["payee"].(map[string]any)["account_number"] != "12345678" {
		t.Fatalf("start status=%d body=%v", response.Code, body)
	}

	payments.err = paymentReason(codes.FailedPrecondition, "PAYMENT_ACCOUNT_NOT_CONFIGURED")
	response, body = serve(t, router, http.MethodPost, "/api/v1/bookings/b1/payment", "", auth)
	if response.Code != http.StatusConflict || body["error"].(map[string]any)["code"] != "PAYMENT_ACCOUNT_NOT_CONFIGURED" {
		t.Fatalf("not configured status=%d body=%v", response.Code, body)
	}

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, _ := writer.CreateFormFile("file", "transfer.png")
	_, _ = part.Write([]byte("png-bytes"))
	_ = writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/bookings/b1/payment/evidence", &form)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Authorization", auth["Authorization"])
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || string(payments.evidence) != "png-bytes" {
		t.Fatalf("evidence status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response, body := serve(t, router, http.MethodPost, "/api/v1/bookings/b1/payment/evidence", "{}", auth); response.Code != http.StatusBadRequest || body["error"].(map[string]any)["code"] != "IMAGE_INVALID" {
		t.Fatalf("missing file status=%d body=%v", response.Code, body)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/bookings/b1/payment/qr", nil)
	request.Header.Set("Authorization", auth["Authorization"])
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "image/png" || recorder.Header().Get("X-Content-Type-Options") != "nosniff" || recorder.Body.String() != "png-bytes" {
		t.Fatalf("qr status=%d headers=%v", recorder.Code, recorder.Header())
	}
}

func TestTenantPaymentRoutes(t *testing.T) {
	payments := &paymentClientStub{}
	router := paymentTestRouter(t, payments)
	auth := map[string]string{"Authorization": "Bearer " + gatewayAccessToken(t)}

	response, body := serve(t, router, http.MethodPut, "/api/v1/tenant/venues/venue-id/payment-account", `{"bank_name":"ACB","account_number":"12345678","account_name":"OWNER","version":0}`, auth)
	if response.Code != http.StatusOK || body["configured"] != true || payments.upsert.GetVenueId() != "venue-id" {
		t.Fatalf("upsert status=%d body=%v", response.Code, body)
	}
	if response, _ := serve(t, router, http.MethodPut, "/api/v1/tenant/venues/venue-id/payment-account", `{"bank_name":"ACB"}`, auth); response.Code != http.StatusBadRequest {
		t.Fatalf("incomplete account status=%d", response.Code)
	}

	response, body = serve(t, router, http.MethodPost, "/api/v1/tenant/payments/p1/reject", `{"note":"not received"}`, auth)
	if response.Code != http.StatusOK || payments.review.GetApprove() || payments.review.GetNote() != "not received" || body["payment"].(map[string]any)["status"] != "FAILED" {
		t.Fatalf("reject status=%d body=%v", response.Code, body)
	}
	payments.err = paymentReason(codes.FailedPrecondition, "PAYMENT_NOT_REVIEWABLE")
	response, body = serve(t, router, http.MethodPost, "/api/v1/tenant/payments/p1/approve", "", auth)
	if response.Code != http.StatusConflict || !payments.review.GetApprove() || body["error"].(map[string]any)["code"] != "PAYMENT_NOT_REVIEWABLE" {
		t.Fatalf("approve conflict status=%d body=%v", response.Code, body)
	}
}

func TestPaymentRoutesWithoutPaymentService(t *testing.T) {
	router := paymentTestRouter(t, nil)
	auth := map[string]string{"Authorization": "Bearer " + gatewayAccessToken(t)}
	if response, _ := serve(t, router, http.MethodGet, "/api/v1/bookings/b1/payment", "", auth); response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d", response.Code)
	}
}
