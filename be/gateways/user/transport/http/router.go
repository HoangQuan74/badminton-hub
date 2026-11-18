package http

import (
	"context"

	"github.com/gin-gonic/gin"
	userConfig "github.com/kainguyen/badminton-hub/be/gateways/user/config"
	userDocs "github.com/kainguyen/badminton-hub/be/gateways/user/docs"
	handler "github.com/kainguyen/badminton-hub/be/gateways/user/transport/http/handler"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	grpcClient "github.com/kainguyen/badminton-hub/be/platform/grpc/client"
	httpContext "github.com/kainguyen/badminton-hub/be/platform/http/context"
	httpMiddleware "github.com/kainguyen/badminton-hub/be/platform/http/middleware"
	"github.com/kainguyen/badminton-hub/be/platform/metrics"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	identityV1 "github.com/kainguyen/badminton-hub/contracts/gen/identity/v1"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
)

type Dependencies struct {
	Config userConfig.Config
}

func New(dependencies Dependencies) (*gin.Engine, error) {
	connection, err := grpcClient.Dial(context.Background(), dependencies.Config.IdentityGRPCTarget, grpcClient.Options{DialTimeout: dependencies.Config.DependencyTimeout, ServiceIdentity: platformService.UserGateway, Block: true})
	if err != nil {
		return nil, err
	}
	catalogConnection, err := grpcClient.Dial(context.Background(), dependencies.Config.CatalogGRPCTarget, grpcClient.Options{DialTimeout: dependencies.Config.DependencyTimeout, ServiceIdentity: platformService.UserGateway, Block: true})
	if err != nil {
		return nil, err
	}
	engine := gin.New()
	registry := metrics.New(platformService.UserGateway)
	engine.Use(
		gin.Logger(),
		gin.Recovery(),
		httpMiddleware.CORS(dependencies.Config.CORSAllowedOrigins),
		httpContext.RequestContextHeaders(),
		registry.Middleware(),
	)

	identityClient := identityV1.NewIdentityAuthServiceClient(connection)
	handler.RegisterAuth(engine, identityClient)
	handler.RegisterTenant(engine, identityV1.NewIdentityTenantServiceClient(connection), dependencies.Config.DependencyTimeout)
	handler.RegisterVenue(engine, identityV1.NewIdentityVenueServiceClient(connection))
	handler.RegisterStaff(engine, identityV1.NewIdentityStaffServiceClient(connection))
	handler.RegisterTenantAuth(engine, identityV1.NewIdentityTenantAuthServiceClient(connection))
	contextCodec, err := authcontext.NewCodec(dependencies.Config.CatalogContextSecret, platformService.UserGateway, platformService.Catalog)
	if err != nil {
		return nil, err
	}
	handler.RegisterCatalog(engine, handler.CatalogDependencies{
		Venues:       identityV1.NewIdentityVenueServiceClient(connection),
		Courts:       catalogV2.NewCatalogCourtServiceClient(catalogConnection),
		Images:       catalogV2.NewCatalogImageServiceClient(catalogConnection),
		JWTSecret:    dependencies.Config.JWTSecret,
		ContextCodec: contextCodec,
		Timeout:      dependencies.Config.DependencyTimeout,
	})

	schedule := handler.ScheduleDependencies{
		Venues:       identityV1.NewIdentityVenueServiceClient(connection),
		Schedules:    catalogV2.NewCatalogScheduleServiceClient(catalogConnection),
		CatalogCodec: contextCodec,
		JWTSecret:    dependencies.Config.JWTSecret,
		Timeout:      dependencies.Config.DependencyTimeout,
	}
	bookings := handler.BookingDependencies{
		Venues:    identityV1.NewIdentityVenueServiceClient(connection),
		JWTSecret: dependencies.Config.JWTSecret,
		Timeout:   dependencies.Config.DependencyTimeout,
	}
	if dependencies.Config.BookingContextSecret != "" {
		// Non-blocking: the Gateway serves other routes while Booking is down.
		bookingConnection, err := grpcClient.Dial(context.Background(), dependencies.Config.BookingGRPCTarget, grpcClient.Options{DialTimeout: dependencies.Config.DependencyTimeout, ServiceIdentity: platformService.UserGateway})
		if err != nil {
			return nil, err
		}
		bookingCodec, err := authcontext.NewCodec(dependencies.Config.BookingContextSecret, platformService.UserGateway, platformService.Booking)
		if err != nil {
			return nil, err
		}
		schedule.Blocks = bookingV1.NewBookingBlockServiceClient(bookingConnection)
		schedule.BookingCodec = bookingCodec
		bookings.Bookings = bookingV1.NewBookingServiceClient(bookingConnection)
		bookings.Commissions = bookingV1.NewBookingCommissionServiceClient(bookingConnection)
		bookings.BookingCodec = bookingCodec
	}
	handler.RegisterSchedule(engine, schedule)
	handler.RegisterBooking(engine, bookings)

	payments := handler.PaymentDependencies{JWTSecret: dependencies.Config.JWTSecret, Timeout: dependencies.Config.DependencyTimeout}
	if dependencies.Config.PaymentContextSecret != "" {
		paymentConnection, err := grpcClient.Dial(context.Background(), dependencies.Config.PaymentGRPCTarget, grpcClient.Options{DialTimeout: dependencies.Config.DependencyTimeout, ServiceIdentity: platformService.UserGateway})
		if err != nil {
			return nil, err
		}
		paymentCodec, err := authcontext.NewCodec(dependencies.Config.PaymentContextSecret, platformService.UserGateway, platformService.Payment)
		if err != nil {
			return nil, err
		}
		payments.Payments = paymentV1.NewPaymentServiceClient(paymentConnection)
		payments.PaymentCodec = paymentCodec
	}
	handler.RegisterPayment(engine, payments)

	engine.GET("/health", health)
	engine.GET("/ready", ready)
	engine.GET("/metrics", gin.WrapH(registry.Handler()))
	userDocs.Register(engine)

	return engine, nil
}

func health(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) }
func ready(c *gin.Context)  { c.JSON(200, gin.H{"status": "ready"}) }
