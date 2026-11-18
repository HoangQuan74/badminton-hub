package app

import (
	"context"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/platform/database"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	grpcClient "github.com/kainguyen/badminton-hub/be/platform/grpc/client"
	grpcServer "github.com/kainguyen/badminton-hub/be/platform/grpc/server"
	platformKafka "github.com/kainguyen/badminton-hub/be/platform/kafka"
	"github.com/kainguyen/badminton-hub/be/platform/logger"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	bookingConfig "github.com/kainguyen/badminton-hub/be/services/booking/config"
	catalogClient "github.com/kainguyen/badminton-hub/be/services/booking/internal/client/catalog"
	blockDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/block"
	bookingDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/booking"
	commissionDomain "github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/commission"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/domain/outbox"
	kafkaMessaging "github.com/kainguyen/badminton-hub/be/services/booking/internal/messaging/kafka"
	blockPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/block"
	bookingPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/booking"
	commissionPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/commission"
	outboxPostgres "github.com/kainguyen/badminton-hub/be/services/booking/internal/repository/postgres/outbox"
	blockGRPC "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/block"
	bookingGRPC "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/booking"
	commissionGRPC "github.com/kainguyen/badminton-hub/be/services/booking/internal/transport/grpc/commission"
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
	// Release storage after the transport and the outbox relay have stopped.
	defer s.pool.Close()
	defer func() { _ = s.catalog.Close() }()
	relayCtx, stopRelay := context.WithCancel(ctx)
	var relays sync.WaitGroup
	defer func() {
		stopRelay()
		relays.Wait()
	}()
	s.startOutboxRelay(relayCtx, &relays)

	catalogCodec, err := authcontext.NewCodec(s.config.CatalogContextSecret, platformService.Booking, platformService.Catalog)
	if err != nil {
		return err
	}
	directory := catalogClient.NewCourtDirectory(catalogV2.NewCatalogScheduleServiceClient(s.catalog), catalogCodec, s.config.DependencyTimeout)
	blocks := blockDomain.NewService(blockPostgres.NewRepository(s.pool), directory, uuid.NewString)
	commissions := commissionDomain.NewService(commissionPostgres.NewRepository(s.pool), uuid.NewString)
	bookings := bookingDomain.NewService(bookingPostgres.NewRepository(s.pool), directory, commissions, s.config.HoldTTL, uuid.NewString)
	authorizer := grpcHelper.NewAuthorizer()
	blockServer := blockGRPC.NewBlockServer(blocks, authorizer)
	bookingServer := bookingGRPC.NewBookingServer(bookings, authorizer)
	commissionServer := commissionGRPC.NewCommissionServer(commissions, authorizer)

	codecs := []*authcontext.Codec{s.gateway}
	for _, caller := range []struct{ secret, issuer string }{
		{s.config.CronContextSecret, platformService.Cron},
		{s.config.PaymentContextSecret, platformService.Payment},
		{s.config.AdminContextSecret, platformService.AdminGateway},
	} {
		if caller.secret == "" {
			continue
		}
		codec, err := authcontext.NewCodec(caller.secret, caller.issuer, platformService.Booking)
		if err != nil {
			return err
		}
		codecs = append(codecs, codec)
	}

	return grpcServer.RunWithOptions(
		ctx,
		s.config.GRPCAddr,
		func(registrar *grpc.Server) {
			bookingV1.RegisterBookingBlockServiceServer(registrar, blockServer)
			bookingV1.RegisterBookingServiceServer(registrar, bookingServer)
			bookingV1.RegisterBookingCommissionServiceServer(registrar, commissionServer)
		},
		s.config.ShutdownTimeout,
		grpcServer.Options{UnaryInterceptors: []grpc.UnaryServerInterceptor{authcontext.UnaryServerInterceptor(codecs...)}},
		s.logger,
	)
}

func (s *Server) startOutboxRelay(ctx context.Context, group *sync.WaitGroup) {
	if len(s.config.KafkaBrokers) == 0 {
		s.logger.Warn("BOOKING_KAFKA_BROKERS is empty; outbox events stay pending")
		return
	}
	publisher := kafkaMessaging.NewPublisher(platformKafka.Config{Brokers: s.config.KafkaBrokers, ClientID: s.config.KafkaClientID})
	relay := outbox.NewRelay(outboxPostgres.NewRepository(s.pool), publisher, s.config.OutboxBatchSize, s.config.OutboxPollInterval, s.logger)
	group.Add(1)
	go func() {
		defer group.Done()
		defer func() { _ = publisher.Close() }()
		relay.Run(ctx)
	}()
}
