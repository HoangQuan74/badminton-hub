package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/platform/database"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	grpcClient "github.com/kainguyen/badminton-hub/be/platform/grpc/client"
	grpcServer "github.com/kainguyen/badminton-hub/be/platform/grpc/server"
	"github.com/kainguyen/badminton-hub/be/platform/logger"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingConfig "github.com/kainguyen/badminton-hub/be/services/booking/config"
	catalogClient "github.com/kainguyen/badminton-hub/be/services/booking/internal/client/catalog"
	blockDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/block"
	blockPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/block"
	blockGRPC "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/block"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/helper"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	catalogV2 "github.com/kainguyen/badminton-hub/contracts/gen/catalog/v2"
	"google.golang.org/grpc"
)

type Server struct {
	config  bookingConfig.Config
	pool    *pgxpool.Pool
	catalog *grpc.ClientConn
	gateway *authcontext.Codec
	logger  *slog.Logger
}

func NewServer(ctx context.Context, cfg bookingConfig.Config) (*Server, error) {
	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DatabasePingTimeout)
	if err != nil {
		return nil, err
	}
	gateway, err := authcontext.NewCodec(cfg.GatewayContextSecret, platformService.UserGateway, platformService.Booking)
	if err != nil {
		pool.Close()
		return nil, err
	}
	// Non-blocking dial: Catalog outages fail individual requests, not startup.
	catalog, err := grpcClient.Dial(ctx, cfg.CatalogGRPCTarget, grpcClient.Options{DialTimeout: cfg.DependencyTimeout, ServiceIdentity: platformService.Booking})
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &Server{config: cfg, pool: pool, catalog: catalog, gateway: gateway, logger: logger.New(platformService.Booking)}, nil
}

func (s *Server) Run(ctx context.Context) error {
	defer s.pool.Close()
	defer func() { _ = s.catalog.Close() }()

	catalogCodec, err := authcontext.NewCodec(s.config.CatalogContextSecret, platformService.Booking, platformService.Catalog)
	if err != nil {
		return err
	}
	directory := catalogClient.NewCourtDirectory(catalogV2.NewCatalogScheduleServiceClient(s.catalog), catalogCodec, s.config.DependencyTimeout)
	blocks := blockDomain.NewService(blockPostgres.NewRepository(s.pool), directory, uuid.NewString)
	server := blockGRPC.NewBlockServer(blocks, grpcHelper.NewAuthorizer())

	return grpcServer.RunWithOptions(
		ctx,
		s.config.GRPCAddr,
		func(registrar *grpc.Server) { bookingV1.RegisterBookingBlockServiceServer(registrar, server) },
		s.config.ShutdownTimeout,
		grpcServer.Options{UnaryInterceptors: []grpc.UnaryServerInterceptor{s.gateway.UnaryServerInterceptor()}},
		s.logger,
	)
}
