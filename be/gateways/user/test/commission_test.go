package test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/handler"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type commissionClientStub struct {
	bookingV1.BookingCommissionServiceClient
	venueID string
	subject string
	err     error
}

func (c *commissionClientStub) GetVenueCommission(ctx context.Context, request *bookingV1.GetVenueCommissionRequest, _ ...grpc.CallOption) (*bookingV1.CommissionRuleResponse, error) {
	c.venueID = request.GetVenueId()
	md, _ := metadata.FromOutgoingContext(ctx)
	if claims, err := signedToken.Parse(md.Get(authcontext.MetadataKey)[0], gatewayTestBookingSecret, "user-gateway", "booking"); err == nil {
		c.subject = claims.Subject
	}
	if c.err != nil {
		return nil, c.err
	}
	return &bookingV1.CommissionRuleResponse{Rule: &bookingV1.CommissionRule{Id: "rule", Scope: "ORGANIZATION", OrganizationId: "org", RateBps: 300, HasMaxFee: true, MaxFeeVnd: 20_000, Note: "internal"}}, nil
}

func TestTenantVenueCommissionRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	codec, err := authcontext.NewCodec(gatewayTestBookingSecret, "user-gateway", "booking")
	if err != nil {
		t.Fatal(err)
	}
	commissions := &commissionClientStub{}
	router := gin.New()
	handler.RegisterBooking(router, handler.BookingDependencies{
		Venues: &searchVenueClient{}, Bookings: &bookingClientStub{}, Commissions: commissions, BookingCodec: codec,
		JWTSecret: gatewayTestJWTSecret, Timeout: 2 * time.Second,
	})

	path := "/api/v1/tenant/venues/venue-id/commission"
	if response, _ := serve(t, router, http.MethodGet, path, "", nil); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", response.Code)
	}
	auth := map[string]string{"Authorization": "Bearer " + gatewayAccessToken(t)}
	response, body := serve(t, router, http.MethodGet, path, "", auth)
	commission, _ := body["commission"].(map[string]any)
	if response.Code != http.StatusOK || commissions.venueID != "venue-id" || commissions.subject != "verified-user" ||
		commission["rate_bps"].(float64) != 300 || commission["max_fee_vnd"].(float64) != 20_000 || commission["scope"] != "ORGANIZATION" {
		t.Fatalf("status=%d body=%v", response.Code, body)
	}
	// Admin notes and rule IDs stay internal.
	if _, leaked := commission["note"]; leaked {
		t.Fatalf("note leaked: %v", commission)
	}
	if _, leaked := commission["organization_id"]; leaked {
		t.Fatalf("organization leaked: %v", commission)
	}

	commissions.err = status.Error(codes.PermissionDenied, "forbidden")
	if response, _ := serve(t, router, http.MethodGet, path, "", auth); response.Code != http.StatusForbidden {
		t.Fatalf("forbidden status=%d", response.Code)
	}
}
