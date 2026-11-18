package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kainguyen/badminton-hub/be/gateways/user/transport/exception"
	accessMiddleware "github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

type CatalogDependencies struct {
	Venues       identityV1.IdentityVenueServiceClient
	Courts       catalogV2.CatalogCourtServiceClient
	Images       catalogV2.CatalogImageServiceClient
	JWTSecret    string
	ContextCodec *authcontext.Codec
	Timeout      time.Duration
}

type CatalogHandler struct {
	venues       identityV1.IdentityVenueServiceClient
	courts       catalogV2.CatalogCourtServiceClient
	images       catalogV2.CatalogImageServiceClient
	contextCodec *authcontext.Codec
}

type courtRequest struct {
	Name                string `json:"name" binding:"required"`
	SlotIntervalMinutes int32  `json:"slot_interval_minutes"`
	Status              string `json:"status"`
}

func RegisterCatalog(engine *gin.Engine, dependencies CatalogDependencies) {
	handler := &CatalogHandler{venues: dependencies.Venues, courts: dependencies.Courts, images: dependencies.Images, contextCodec: dependencies.ContextCodec}
	authentication := accessMiddleware.NewAccessTokenAuthenticator(dependencies.JWTSecret)
	routes := engine.Group("")
	routes.Use(catalogRequestBudget(dependencies.Timeout))

	routes.GET("/api/v1/venues", handler.ListPublicVenues)
	routes.GET("/api/v1/venues/:venue_id", handler.GetPublicVenue)
	routes.GET("/api/v1/venues/:venue_id/courts", handler.ListPublicVenueCourts)
	routes.GET("/api/v1/venues/:venue_id/images", handler.ListPublicVenueImages)
	routes.GET("/api/v1/venue-images/:image_id", handler.GetPublicVenueImage)

	tenant := routes.Group("/api/v1/tenant")
	tenant.Use(authentication.RequireAccessToken)
	tenant.GET("/venues", handler.ListTenantVenues)
	tenant.GET("/venues/:venue_id", handler.GetTenantVenue)
	tenant.GET("/courts/:court_id", handler.GetTenantCourt)
	tenant.GET("/venues/:venue_id/courts", handler.ListTenantCourts)
	tenant.GET("/venues/:venue_id/images", handler.ListTenantVenueImages)
	tenant.POST("/venues/:venue_id/images", handler.UploadVenueImage)
	tenant.GET("/venue-images/:image_id", handler.GetTenantVenueImage)
	tenant.POST("/venues/:venue_id/courts", handler.CreateCourt)
	tenant.PATCH("/courts/:court_id", handler.UpdateCourt)
	tenant.DELETE("/courts/:court_id", handler.ArchiveCourt)
}

func requireTenantBearer(c *gin.Context) {
	if request.BearerToken(c) == "" {
		exception.AbortUnauthorized(c)
		return
	}

	c.Next()
}

func (h *CatalogHandler) ListPublicVenues(c *gin.Context) {
	venues, err := h.venues.ListPublicVenues(request.RPCContext(c, platformService.UserGateway), &identityV1.TenantListPublicVenuesRequest{})
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.VenueErrors)
		return
	}

	h.writeVenueList(c, venues.GetItems(), true)
}

func (h *CatalogHandler) ListTenantVenues(c *gin.Context) {
	venues, err := h.venues.ListVenues(request.RPCContext(c, platformService.UserGateway), &identityV1.TenantListVenuesRequest{AccessToken: request.BearerToken(c)})
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.VenueErrors)
		return
	}

	h.writeVenueList(c, venues.GetItems(), false)
}

func (h *CatalogHandler) ListPublicVenueCourts(c *gin.Context) {
	venue, err := h.venues.GetPublicVenueByID(request.RPCContext(c, platformService.UserGateway), &identityV1.TenantGetPublicVenueByIDRequest{VenueId: c.Param("venue_id")})
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.VenueErrors)
		return
	}

	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK, exception.VenueErrors)
		return
	}
	result, err := h.courts.ListActiveVenueCourts(ctx, &catalogV2.ListActiveVenueCourtsRequest{VenueId: venue.GetVenue().GetId(), OrganizationId: venue.GetVenue().GetOrganizationId()})
	exception.WriteGRPC(c, result, err, http.StatusOK, exception.VenueErrors)
}

func (h *CatalogHandler) ListTenantCourts(c *gin.Context) {
	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK)
		return
	}

	result, err := h.courts.ListTenantCourts(ctx, &catalogV2.ListTenantCourtsRequest{
		VenueId: c.Param("venue_id"),
	})
	exception.WriteGRPC(
		c,
		result,
		err,
		http.StatusOK,
	)
}

func (h *CatalogHandler) CreateCourt(c *gin.Context) {
	var input courtRequest
	if request.BindJSON(c, &input) {
		return
	}

	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK)
		return
	}

	result, err := h.courts.CreateCourt(ctx, &catalogV2.CreateCourtRequest{
		VenueId:             c.Param("venue_id"),
		Name:                input.Name,
		SlotIntervalMinutes: input.SlotIntervalMinutes,
	})
	exception.WriteGRPC(
		c,
		result,
		err,
		http.StatusCreated,
		exception.CourtErrors,
	)
}

func (h *CatalogHandler) UpdateCourt(c *gin.Context) {
	var input courtRequest
	if request.BindJSON(c, &input) {
		return
	}

	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK)
		return
	}

	result, err := h.courts.UpdateCourt(ctx, &catalogV2.UpdateCourtRequest{
		CourtId:             c.Param("court_id"),
		Name:                input.Name,
		SlotIntervalMinutes: input.SlotIntervalMinutes,
		Status:              input.Status,
	})
	exception.WriteGRPC(
		c,
		result,
		err,
		http.StatusOK,
		exception.CourtErrors,
	)
}

func (h *CatalogHandler) ArchiveCourt(c *gin.Context) {
	ctx, err := h.rpcContext(c)
	if err != nil {
		exception.WriteGRPC(c, nil, err, http.StatusOK)
		return
	}

	result, err := h.courts.ArchiveCourt(ctx, &catalogV2.ArchiveCourtRequest{
		CourtId: c.Param("court_id"),
	})
	exception.WriteGRPC(
		c,
		result,
		err,
		http.StatusNoContent,
		exception.CourtErrors,
	)
}
