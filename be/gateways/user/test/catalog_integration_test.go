package test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	userConfig "github.com/kainguyen/badminton-hub/be/gateways/user/config"
	userHTTP "github.com/kainguyen/badminton-hub/be/gateways/user/transport/http"
)

type integrationTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// This test requires the disposable seeded services started by catalog/authorization.sh.
func TestCatalogHTTPAuthorizationSnapshotsAndPublicImages(t *testing.T) {
	identityTarget, catalogTarget := os.Getenv("TEST_IDENTITY_GRPC_TARGET"), os.Getenv("TEST_CATALOG_GRPC_TARGET")
	if identityTarget == "" || catalogTarget == "" || os.Getenv("TEST_CATALOG_ALLOW_WRITES") != "1" {
		t.Skip("disposable Identity, Catalog, PostgreSQL and S3 services are required")
	}
	gin.SetMode(gin.TestMode)

	router, err := userHTTP.New(userHTTP.Dependencies{Config: userConfig.Config{
		IdentityGRPCTarget: identityTarget, CatalogGRPCTarget: catalogTarget,
		JWTSecret: os.Getenv("TEST_IDENTITY_JWT_SECRET"), CatalogContextSecret: os.Getenv("TEST_CATALOG_CONTEXT_SECRET"),
		DependencyTimeout: 5 * time.Second, ShutdownTimeout: 5 * time.Second,
	}})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	call := func(method, path, token, contentType string, payload []byte, want int) []byte {
		t.Helper()
		request, err := http.NewRequest(method, server.URL+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		if contentType != "" {
			request.Header.Set("Content-Type", contentType)
		}
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != want {
			t.Fatalf("%s %s: status=%d want=%d", method, path, response.StatusCode, want)
		}
		return body
	}
	callJSON := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		var payload []byte
		if body != nil {
			var err error
			payload, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		return call(method, path, token, "application/json", payload, want)
	}
	decodeTokens := func(body []byte) integrationTokens {
		t.Helper()
		var result struct {
			Tokens integrationTokens `json:"tokens"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatal("invalid token response")
		}
		if result.Tokens.AccessToken == "" || result.Tokens.RefreshToken == "" {
			t.Fatal("missing issued tokens")
		}
		return result.Tokens
	}
	login := func(email string) integrationTokens {
		t.Helper()
		return decodeTokens(callJSON(http.MethodPost, "/api/v1/tenant/auth/login", "", map[string]string{"email": email, "password": os.Getenv("TEST_CATALOG_SEED_PASSWORD")}, http.StatusOK))
	}
	refresh := func(tokens integrationTokens) integrationTokens {
		t.Helper()
		return decodeTokens(callJSON(http.MethodPost, "/api/v1/tenant/auth/refresh", "", map[string]string{"refresh_token": tokens.RefreshToken}, http.StatusOK))
	}

	const organization = "10000000-0000-4000-8000-000000000001"
	const publishedVenue = "20000000-0000-4000-8000-000000000001"
	const otherVenue = "20000000-0000-4000-8000-000000000002"
	const draftVenue = "20000000-0000-4000-8000-000000000003"
	owner, staff, venueStaff := login("owner@badmintonhub.local"), login("staff@badmintonhub.local"), login("venue-staff@badmintonhub.local")
	courtsPath := "/api/v1/tenant/venues/" + publishedVenue + "/courts"
	callJSON(http.MethodGet, courtsPath, "", nil, http.StatusUnauthorized)
	callJSON(http.MethodGet, courtsPath, owner.AccessToken, nil, http.StatusOK)
	callJSON(http.MethodGet, courtsPath, staff.AccessToken, nil, http.StatusOK)
	callJSON(http.MethodGet, courtsPath, venueStaff.AccessToken, nil, http.StatusOK)
	callJSON(http.MethodGet, "/api/v1/tenant/venues/"+otherVenue+"/courts", venueStaff.AccessToken, nil, http.StatusForbidden)
	callJSON(http.MethodPost, courtsPath, staff.AccessToken, map[string]any{"name": "Denied", "slot_interval_minutes": 30}, http.StatusForbidden)
	callJSON(http.MethodPost, courtsPath, owner.AccessToken, map[string]any{"name": "HTTP " + uuid.NewString(), "slot_interval_minutes": 30}, http.StatusCreated)

	// Newly created venues need a refreshed snapshot before granting Catalog access.
	venueBody := callJSON(http.MethodPost, "/api/v1/tenant/"+organization+"/venues", owner.AccessToken,
		map[string]string{"name": "Snapshot venue", "slug": "snapshot-" + uuid.NewString()}, http.StatusCreated)
	var createdVenue struct {
		Venue struct {
			ID string `json:"id"`
		} `json:"venue"`
	}
	if err := json.Unmarshal(venueBody, &createdVenue); err != nil || createdVenue.Venue.ID == "" {
		t.Fatal("missing created venue")
	}
	newCourts := "/api/v1/tenant/venues/" + createdVenue.Venue.ID + "/courts"
	callJSON(http.MethodGet, newCourts, owner.AccessToken, nil, http.StatusForbidden)
	owner = refresh(owner)
	callJSON(http.MethodGet, newCourts, owner.AccessToken, nil, http.StatusOK)

	var imageContent bytes.Buffer
	if err := png.Encode(&imageContent, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	upload := func(venueID string) string {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		file, err := writer.CreateFormFile("file", "venue.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(imageContent.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		result := call(http.MethodPost, "/api/v1/tenant/venues/"+venueID+"/images", owner.AccessToken, writer.FormDataContentType(), body.Bytes(), http.StatusCreated)
		var image struct {
			Image struct {
				ID string `json:"id"`
			} `json:"image"`
		}
		if err := json.Unmarshal(result, &image); err != nil || image.Image.ID == "" {
			t.Fatal("missing uploaded image")
		}
		return image.Image.ID
	}
	privateImage := upload(draftVenue)
	callJSON(http.MethodGet, "/api/v1/venue-images/"+privateImage, "", nil, http.StatusNotFound)
	callJSON(http.MethodGet, "/api/v1/tenant/venue-images/"+privateImage, owner.AccessToken, nil, http.StatusOK)
	publicImage := upload(publishedVenue)
	if body := callJSON(http.MethodGet, "/api/v1/venue-images/"+publicImage, "", nil, http.StatusOK); !bytes.Equal(body, imageContent.Bytes()) {
		t.Fatal("public image content changed")
	}
	callJSON(http.MethodGet, "/api/v1/venues", "", nil, http.StatusOK)

	// The accepted snapshot remains valid until refresh, which removes the revoked grant.
	callJSON(http.MethodDelete, "/api/v1/tenant/"+organization+"/staff/00000000-0000-4000-8000-000000000004", owner.AccessToken, nil, http.StatusNoContent)
	callJSON(http.MethodGet, courtsPath, staff.AccessToken, nil, http.StatusOK)
	staff = refresh(staff)
	callJSON(http.MethodGet, courtsPath, staff.AccessToken, nil, http.StatusForbidden)

	// Publication remains live data even when the owner still has a valid access snapshot.
	callJSON(http.MethodDelete, "/api/v1/tenant/venues/"+publishedVenue, owner.AccessToken, nil, http.StatusNoContent)
	callJSON(http.MethodGet, "/api/v1/venue-images/"+publicImage, "", nil, http.StatusNotFound)
}
