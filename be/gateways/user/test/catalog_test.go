package test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/handler"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
	authV1 "github.com/kainguyen/badminton-hub/contracts/auth/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const gatewayTestJWTSecret = "gateway-test-user-signing-secret-with-32-characters"
const gatewayTestContextSecret = "gateway-test-context-signing-secret-with-32-characters"

type catalogClient struct {
	catalogV2.CatalogCourtServiceClient
	calls        int
	subject      string
	contextError error
}

func (c *catalogClient) ListTenantCourts(ctx context.Context, _ *catalogV2.ListTenantCourtsRequest, _ ...grpc.CallOption) (*catalogV2.ListCourtsResponse, error) {
	c.calls++
	claims, err := gatewayContextClaims(ctx)
	c.subject, c.contextError = claims.Subject, err
	return &catalogV2.ListCourtsResponse{}, nil
}
func (c *catalogClient) ListActiveVenueCourts(context.Context, *catalogV2.ListActiveVenueCourtsRequest, ...grpc.CallOption) (*catalogV2.ListCourtsResponse, error) {
	c.calls++
	return &catalogV2.ListCourtsResponse{}, nil
}

func gatewayContextClaims(ctx context.Context) (signedToken.Claims, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	return signedToken.Parse(md.Get(authcontext.MetadataKey)[0], gatewayTestContextSecret, "user-gateway", "catalog")
}

type venueClient struct {
	identityV1.IdentityVenueServiceClient
	publicErr error
	calls     int
}

func (v *venueClient) GetPublicVenueByID(context.Context, *identityV1.TenantGetPublicVenueByIDRequest, ...grpc.CallOption) (*identityV1.TenantVenueResponse, error) {
	v.calls++
	return &identityV1.TenantVenueResponse{Venue: &identityV1.TenantVenue{Id: "venue-id", OrganizationId: "organization-id", Name: "Venue", Status: "PUBLISHED"}}, v.publicErr
}
func (v *venueClient) ListPublicVenues(context.Context, *identityV1.TenantListPublicVenuesRequest, ...grpc.CallOption) (*identityV1.TenantVenuesResponse, error) {
	v.calls++
	return &identityV1.TenantVenuesResponse{Items: []*identityV1.TenantVenue{{Id: "venue-id", OrganizationId: "organization-id", Name: "Venue", Status: "PUBLISHED"}}}, v.publicErr
}

type imageCatalogClient struct {
	catalogV2.CatalogImageServiceClient
	venue        string
	content      []byte
	subject      string
	contentCalls int
	calls        int
}

func (c *imageCatalogClient) UploadVenueImage(ctx context.Context, request *catalogV2.UploadVenueImageRequest, _ ...grpc.CallOption) (*catalogV2.VenueImageResponse, error) {
	c.calls++
	c.venue, c.content = request.GetVenueId(), request.GetContent()
	claims, err := gatewayContextClaims(ctx)
	if err != nil {
		return nil, err
	}
	c.subject = claims.Subject
	return &catalogV2.VenueImageResponse{Image: &catalogV2.VenueImage{Id: "image-id", VenueId: c.venue, ContentType: "image/png", SizeBytes: int32(len(c.content))}}, nil
}
func (c *imageCatalogClient) GetVenueImageMetadata(context.Context, *catalogV2.GetVenueImageRequest, ...grpc.CallOption) (*catalogV2.VenueImageResponse, error) {
	c.calls++
	return &catalogV2.VenueImageResponse{Image: &catalogV2.VenueImage{Id: "image", VenueId: "private-venue"}}, nil
}

func (c *imageCatalogClient) GetVenueImageContent(context.Context, *catalogV2.GetVenueImageRequest, ...grpc.CallOption) (*catalogV2.VenueImageContentResponse, error) {
	c.contentCalls++
	return &catalogV2.VenueImageContentResponse{VenueId: "private-venue", ContentType: "image/png", Content: []byte("private-image-content")}, nil
}
func (c *imageCatalogClient) ListVenueImages(context.Context, *catalogV2.ListVenueImagesRequest, ...grpc.CallOption) (*catalogV2.VenueImageListResponse, error) {
	c.calls++
	return &catalogV2.VenueImageListResponse{}, nil
}

func catalogTestRouter(t *testing.T, courts *catalogClient, images *imageCatalogClient, venues *venueClient) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	codec, err := authcontext.NewCodec(gatewayTestContextSecret, "user-gateway", "catalog")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	handler.RegisterCatalog(router, handler.CatalogDependencies{Courts: courts, Images: images, Venues: venues, JWTSecret: gatewayTestJWTSecret, ContextCodec: codec, Timeout: 2 * time.Second})
	return router
}

func gatewayAccessToken(t *testing.T) string {
	t.Helper()
	snapshot, err := json.Marshal(authV1.Snapshot{Version: authV1.SnapshotVersion, VenueScopes: []authV1.VenueScope{{VenueID: "venue-id", OrganizationID: "organization-id", Role: "tenant_owner"}}})
	if err != nil {
		t.Fatal(err)
	}
	token, err := signedToken.Sign(signedToken.Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: "verified-user", Issuer: authV1.AccessTokenIssuer, Audience: jwt.ClaimStrings{authV1.AccessTokenAudience}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))}, Authorization: snapshot}, gatewayTestJWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestTenantGatewayForwardsVerifiedContextWithoutIdentityLookup(t *testing.T) {
	courts, images, venues := &catalogClient{}, &imageCatalogClient{}, &venueClient{}
	router := catalogTestRouter(t, courts, images, venues)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/tenant/venues/venue-id/courts", nil)
	request.Header.Set("Authorization", "Bearer "+gatewayAccessToken(t))
	request.Header.Set("X-User-ID", "forged-user")
	request.Header.Set("X-Auth-Context", "forged-context")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || courts.subject != "verified-user" || courts.contextError != nil || venues.calls != 0 {
		t.Fatalf("status=%d subject=%s context error=%v identity calls=%d", response.Code, courts.subject, courts.contextError, venues.calls)
	}
}

func TestTenantGatewayRejectsMissingAndForgedTokens(t *testing.T) {
	for _, token := range []string{"", "Bearer fake", "Basic value"} {
		courts, images, venues := &catalogClient{}, &imageCatalogClient{}, &venueClient{}
		router := catalogTestRouter(t, courts, images, venues)
		request := httptest.NewRequest(http.MethodGet, "/api/v1/tenant/venues/venue-id/courts", nil)
		request.Header.Set("Authorization", token)
		request.Header.Set("X-Auth-Context", "forged-context")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized || courts.calls != 0 || venues.calls != 0 {
			t.Fatalf("status=%d calls=%d", response.Code, courts.calls)
		}
	}
}

func TestTenantImageUploadForwardsFileAndAuthenticatedContext(t *testing.T) {
	images := &imageCatalogClient{}
	router := catalogTestRouter(t, &catalogClient{}, images, &venueClient{})
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "venue.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("image-content")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/tenant/venues/venue-id/images", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Authorization", "Bearer "+gatewayAccessToken(t))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || images.venue != "venue-id" || string(images.content) != "image-content" || images.subject != "verified-user" {
		t.Fatalf("status=%d venue=%s subject=%s", response.Code, images.venue, images.subject)
	}
	if !strings.Contains(response.Body.String(), "/api/v1/tenant/venue-images/image-id") {
		t.Fatal("missing tenant preview URL")
	}
}

func TestGatewayNeverExposesImagesWithoutPublicVisibility(t *testing.T) {
	for code, expectedStatus := range map[codes.Code]int{codes.NotFound: http.StatusNotFound, codes.Unavailable: http.StatusBadGateway} {
		images, venues := &imageCatalogClient{}, &venueClient{publicErr: status.Error(code, "not public")}
		router := catalogTestRouter(t, &catalogClient{}, images, venues)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/venue-images/private-image", nil))
		if response.Code != expectedStatus || strings.Contains(response.Body.String(), "private-image-content") || venues.calls != 1 || images.contentCalls != 0 {
			t.Fatalf("status=%d owner calls=%d", response.Code, venues.calls)
		}
		images.calls = 0
		response = httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/venues/private-venue/images", nil))
		if response.Code != expectedStatus || images.calls != 0 {
			t.Fatalf("private list status=%d image calls=%d", response.Code, images.calls)
		}
	}
}

func TestGatewayComposesPublicVenuesWithExplicitEmptyCourts(t *testing.T) {
	router := catalogTestRouter(t, &catalogClient{}, &imageCatalogClient{}, &venueClient{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/venues", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"courts":[]`) || !strings.Contains(response.Body.String(), `"name":"Venue"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
