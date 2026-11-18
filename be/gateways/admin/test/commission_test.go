package test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	adminConfig "github.com/kainguyen/badminton-hub/be/gateways/admin/config"
	handler "github.com/kainguyen/badminton-hub/be/gateways/admin/transport/http/handler"
	adminMiddleware "github.com/kainguyen/badminton-hub/be/gateways/admin/transport/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/protoadapt"
)

const (
	testJWTSecret     = "admin-gateway-test-jwt-secret-with-32-characters"
	testContextSecret = "admin-gateway-booking-context-secret-32-chars"
)

type commissionClient struct {
	bookingV1.BookingCommissionServiceClient
	subject  string
	isAdmin  bool
	upserted *bookingV1.UpsertCommissionRuleRequest
	deleted  *bookingV1.DeleteCommissionRuleRequest
	err      error
}

func (c *commissionClient) verify(ctx context.Context) error {
	md, _ := metadata.FromOutgoingContext(ctx)
	values := md.Get(authcontext.MetadataKey)
	if len(values) != 1 {
		return status.Error(codes.Unauthenticated, "missing context")
	}
	claims, err := signedToken.Parse(values[0], testContextSecret, "admin-gateway", "booking")
	if err != nil {
		return err
	}
	var snapshot authV1.Snapshot
	_ = json.Unmarshal(claims.Authorization, &snapshot)
	c.subject, c.isAdmin = claims.Subject, snapshot.IsAdmin
	return nil
}

func (c *commissionClient) ListCommissionRules(ctx context.Context, _ *bookingV1.ListCommissionRulesRequest, _ ...grpc.CallOption) (*bookingV1.CommissionRulesResponse, error) {
	if err := c.verify(ctx); err != nil {
		return nil, err
	}
	return &bookingV1.CommissionRulesResponse{Items: []*bookingV1.CommissionRule{
		{Id: "platform", Scope: "PLATFORM", RateBps: 500, Version: 1},
		{Id: "venue", Scope: "VENUE", VenueId: "venue-id", RateBps: 300, HasMaxFee: true, MaxFeeVnd: 20_000, Version: 2},
	}}, c.err
}

func (c *commissionClient) UpsertCommissionRule(ctx context.Context, request *bookingV1.UpsertCommissionRuleRequest, _ ...grpc.CallOption) (*bookingV1.CommissionRuleResponse, error) {
	if err := c.verify(ctx); err != nil {
		return nil, err
	}
	c.upserted = request
	if c.err != nil {
		return nil, c.err
	}
	return &bookingV1.CommissionRuleResponse{Rule: &bookingV1.CommissionRule{Id: "rule", Scope: request.GetScope(), RateBps: request.GetRateBps(), Version: request.GetVersion() + 1}}, nil
}

func (c *commissionClient) DeleteCommissionRule(ctx context.Context, request *bookingV1.DeleteCommissionRuleRequest, _ ...grpc.CallOption) (*bookingV1.DeleteCommissionRuleResponse, error) {
	if err := c.verify(ctx); err != nil {
		return nil, err
	}
	c.deleted = request
	return &bookingV1.DeleteCommissionRuleResponse{}, c.err
}

func (c *commissionClient) PreviewCommission(ctx context.Context, request *bookingV1.PreviewCommissionRequest, _ ...grpc.CallOption) (*bookingV1.CommissionPreviewResponse, error) {
	if err := c.verify(ctx); err != nil {
		return nil, err
	}
	return &bookingV1.CommissionPreviewResponse{Rule: &bookingV1.CommissionRule{Scope: "PLATFORM", RateBps: 500}, AmountVnd: request.GetAmountVnd(), PlatformFeeVnd: 10_000, VenueReceivableVnd: 190_000}, nil
}

func newCommissionRouter(t *testing.T, client *commissionClient) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	codec, err := authcontext.NewCodec(testContextSecret, "admin-gateway", "booking")
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	handler.RegisterCommission(engine, client, codec, adminMiddleware.NewAdminTokenAuthenticator(testJWTSecret))
	return engine
}

func accessToken(t *testing.T, secret string, isAdmin bool) string {
	t.Helper()
	snapshot, _ := json.Marshal(authV1.Snapshot{Version: authV1.SnapshotVersion, IsAdmin: isAdmin})
	token, err := signedToken.Sign(signedToken.Claims{RegisteredClaims: jwt.RegisteredClaims{
		Subject: "admin-id", Issuer: authV1.AccessTokenIssuer, Audience: jwt.ClaimStrings{authV1.AccessTokenAudience},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}, Authorization: snapshot}, secret)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func send(engine *gin.Engine, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func TestCommissionRoutesRequireAdminToken(t *testing.T) {
	client := &commissionClient{}
	engine := newCommissionRouter(t, client)
	for _, test := range []struct {
		name, token string
		status      int
	}{
		{name: "missing", status: http.StatusUnauthorized},
		{name: "forged", token: accessToken(t, "another-secret-that-is-at-least-32-characters", true), status: http.StatusUnauthorized},
		{name: "tenant user", token: accessToken(t, testJWTSecret, false), status: http.StatusForbidden},
	} {
		if response := send(engine, http.MethodGet, "/api/v1/admin/commission-rules", test.token, ""); response.Code != test.status {
			t.Fatalf("%s status=%d body=%s", test.name, response.Code, response.Body)
		}
	}
	if client.subject != "" {
		t.Fatal("Booking was called without an admin")
	}
}

func TestCommissionRoutesSignAdminContext(t *testing.T) {
	client := &commissionClient{}
	engine := newCommissionRouter(t, client)
	token := accessToken(t, testJWTSecret, true)

	response := send(engine, http.MethodGet, "/api/v1/admin/commission-rules", token, "")
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &list) != nil || len(list.Items) != 2 ||
		list.Items[0]["max_fee_vnd"] != nil || list.Items[1]["max_fee_vnd"] != float64(20_000) || client.subject != "admin-id" || !client.isAdmin {
		t.Fatalf("status=%d body=%s subject=%q", response.Code, response.Body, client.subject)
	}

	response = send(engine, http.MethodPut, "/api/v1/admin/commission-rules", token, `{"scope":"VENUE","venue_id":"venue-id","rate_bps":250,"max_fee_vnd":9000,"version":2}`)
	if response.Code != http.StatusOK || client.upserted.GetVenueId() != "venue-id" || !client.upserted.GetHasMaxFee() || client.upserted.GetMaxFeeVnd() != 9_000 || client.upserted.GetVersion() != 2 {
		t.Fatalf("upsert status=%d body=%s req=%v", response.Code, response.Body, client.upserted)
	}
	client.upserted = nil
	response = send(engine, http.MethodPut, "/api/v1/admin/commission-rules", token, `{"scope":"PLATFORM","rate_bps":500,"version":1}`)
	if response.Code != http.StatusOK || client.upserted.GetHasMaxFee() {
		t.Fatalf("no cap status=%d req=%v", response.Code, client.upserted)
	}
	for _, body := range []string{`{"scope":"COURT","rate_bps":1}`, `{"scope":"PLATFORM","rate_bps":10001}`, `{"scope":"PLATFORM","fixed_fee_vnd":-1}`} {
		if response := send(engine, http.MethodPut, "/api/v1/admin/commission-rules", token, body); response.Code != http.StatusBadRequest {
			t.Fatalf("%s status=%d", body, response.Code)
		}
	}

	if response := send(engine, http.MethodDelete, "/api/v1/admin/commission-rules/rule-id?version=3", token, ""); response.Code != http.StatusNoContent || client.deleted.GetVersion() != 3 {
		t.Fatalf("delete status=%d req=%v", response.Code, client.deleted)
	}
	if response := send(engine, http.MethodDelete, "/api/v1/admin/commission-rules/rule-id", token, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("delete without version status=%d", response.Code)
	}

	response = send(engine, http.MethodPost, "/api/v1/admin/commission-rules/preview", token, `{"amount_vnd":200000}`)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"platform_fee_vnd":10000`) {
		t.Fatalf("preview status=%d body=%s", response.Code, response.Body)
	}
}

func TestCommissionVersionConflictIsPublicReason(t *testing.T) {
	conflict := status.New(codes.Aborted, "resource version conflict")
	conflict, _ = conflict.WithDetails(protoadapt.MessageV1Of(&errdetails.ErrorInfo{Domain: "badminton.booking.block", Reason: "VERSION_CONFLICT"}))
	client := &commissionClient{err: conflict.Err()}
	engine := newCommissionRouter(t, client)
	response := send(engine, http.MethodPut, "/api/v1/admin/commission-rules", accessToken(t, testJWTSecret, true), `{"scope":"PLATFORM","rate_bps":500,"version":1}`)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"VERSION_CONFLICT"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body)
	}
	client.err = status.Error(codes.Unavailable, "booking down")
	response = send(engine, http.MethodGet, "/api/v1/admin/commission-rules", accessToken(t, testJWTSecret, true), "")
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), `"DEPENDENCY_UNAVAILABLE"`) {
		t.Fatalf("unavailable status=%d body=%s", response.Code, response.Body)
	}
}

func TestBookingConfigNeedsJWTSecret(t *testing.T) {
	cfg := adminConfig.Config{BookingContextSecret: testContextSecret}
	if err := cfg.Validate(); err == nil {
		t.Fatal("missing JWT secret accepted")
	}
	cfg.JWTSecret = "short"
	if err := cfg.Validate(); err == nil {
		t.Fatal("short JWT secret accepted")
	}
	cfg.JWTSecret = testJWTSecret
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (adminConfig.Config{BookingContextSecret: "short"}).Validate(); err == nil {
		t.Fatal("short context secret accepted")
	}
	if err := (adminConfig.Config{}).Validate(); err != nil {
		t.Fatal(err)
	}
}
