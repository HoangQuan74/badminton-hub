package http

import (
	"context"

	"github.com/gin-gonic/gin"
	adminConfig "github.com/kainguyen/badminton-hub/be/gateways/admin/config"
	adminDocs "github.com/kainguyen/badminton-hub/be/gateways/admin/docs"
	handler "github.com/kainguyen/badminton-hub/be/gateways/admin/transport/http/handler"
	adminMiddleware "github.com/kainguyen/badminton-hub/be/gateways/admin/transport/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	grpcClient "github.com/kainguyen/badminton-hub/be/platform/grpc/client"
	httpContext "github.com/kainguyen/badminton-hub/be/platform/http/context"
	httpMiddleware "github.com/kainguyen/badminton-hub/be/platform/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/metrics"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
)

type Dependencies struct {
	Config adminConfig.Config
}

func New(dependencies Dependencies) (*gin.Engine, error) {
	connection, err := grpcClient.Dial(context.Background(), dependencies.Config.IdentityGRPCTarget, grpcClient.Options{DialTimeout: dependencies.Config.DependencyTimeout, ServiceIdentity: platformService.AdminGateway, Block: true})
	if err != nil {
		return nil, err
	}
	engine := gin.New()
	registry := metrics.New(platformService.AdminGateway)
	engine.Use(
		gin.Logger(),
		gin.Recovery(),
		httpMiddleware.CORS(dependencies.Config.CORSAllowedOrigins),
		httpContext.RequestContextHeaders(),
		registry.Middleware(),
	)
	adminAuthClient := identityV1.NewIdentityAdminAuthServiceClient(connection)
	staffClient := identityV1.NewIdentityStaffServiceClient(connection)
	roleClient := identityV1.NewIdentityRoleServiceClient(connection)

	handler.RegisterAuth(engine, adminAuthClient)
	handler.RegisterStaff(engine, staffClient)
	handler.RegisterRole(engine, roleClient)
	handler.RegisterTenant(engine, identityV1.NewIdentityTenantServiceClient(connection))
	handler.RegisterVenueReview(engine, identityV1.NewIdentityVenueServiceClient(connection))
	handler.RegisterPermission(engine, identityV1.NewIdentityPermissionServiceClient(connection))
	if err := registerBooking(engine, dependencies.Config); err != nil {
		return nil, err
	}

	engine.GET("/health", health)
	engine.GET("/ready", ready)
	engine.GET("/metrics", gin.WrapH(registry.Handler()))

	adminDocs.Register(engine)
	return engine, nil
}

// registerBooking enables the commission routes when Booking is configured.
// The dial does not block, so a Booking outage fails only these routes.
func registerBooking(engine *gin.Engine, cfg adminConfig.Config) error {
	if cfg.BookingContextSecret == "" {
		return nil
	}
	codec, err := authcontext.NewCodec(cfg.BookingContextSecret, platformService.AdminGateway, platformService.Booking)
	if err != nil {
		return err
	}
	connection, err := grpcClient.Dial(context.Background(), cfg.BookingGRPCTarget, grpcClient.Options{DialTimeout: cfg.DependencyTimeout, ServiceIdentity: platformService.AdminGateway})
	if err != nil {
		return err
	}
	handler.RegisterCommission(engine, bookingV1.NewBookingCommissionServiceClient(connection), codec, adminMiddleware.NewAdminTokenAuthenticator(cfg.JWTSecret))
	return nil
}

func health(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) }
func ready(c *gin.Context)  { c.JSON(200, gin.H{"status": "ready"}) }
