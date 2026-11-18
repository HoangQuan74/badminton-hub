package app

import (
	"context"
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/platform/database"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	grpcServer "github.com/kainguyen/badminton-hub/be/platform/grpc/server"
	platformKafka "github.com/kainguyen/badminton-hub/be/platform/kafka"
	"github.com/kainguyen/badminton-hub/be/platform/logger"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	catalogConfig "github.com/kainguyen/badminton-hub/be/services/catalog/config"
	scheduleDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/schedule"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	kafkaMessaging "github.com/kainguyen/badminton-hub/be/services/catalog/internal/messaging/kafka"
	readinessPostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/readiness"
	schedulePostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/schedule"
	"google.golang.org/grpc"
)

type Server struct {
	config   catalogConfig.Config
	pool     *pgxpool.Pool
	register grpcServer.Register
	codecs   []*authcontext.Codec
	logger   *slog.Logger
}

func NewServer(ctx context.Context, cfg catalogConfig.Config) (*Server, error) {
	pool, err := database.Open(
		ctx,
		cfg.DatabaseURL,
		cfg.DatabasePingTimeout,
	)
	if err != nil {
		return nil, err
	}

	readiness := readinessPostgres.NewRepository(pool)
	ready, err := readiness.IdentityCutoverReady(ctx)
	if err != nil {
		pool.Close()
		return nil, err
	}

	if !ready {
		pool.Close()
		return nil, catalogException.ErrIdentityCutoverRequired
	}

	register, err := newGRPCServices(ctx, cfg, pool)
	if err != nil {
		pool.Close()
		return nil, err
	}

	gateway, err := authcontext.NewCodec(cfg.GatewayContextSecret, platformService.UserGateway, platformService.Catalog)
	if err != nil {
		pool.Close()
		return nil, err
	}
	codecs := []*authcontext.Codec{gateway}
	if cfg.BookingContextSecret != "" {
		booking, err := authcontext.NewCodec(cfg.BookingContextSecret, platformService.Booking, platformService.Catalog)
		if err != nil {
			pool.Close()
			return nil, err
		}
		codecs = append(codecs, booking)
	}

	return &Server{
		config:   cfg,
		pool:     pool,
		register: register,
		codecs:   codecs,
		logger:   logger.New(platformService.Catalog),
	}, nil
}

func (s *Server) Run(ctx context.Context) error {
	defer s.pool.Close()

	consumerCtx, stopConsumer := context.WithCancel(ctx)
	var consumers sync.WaitGroup
	defer func() {
		stopConsumer()
		consumers.Wait()
	}()
	s.startVenueConsumer(consumerCtx, &consumers)

	return grpcServer.RunWithOptions(
		ctx,
		s.config.GRPCAddr,
		s.register,
		s.config.ShutdownTimeout,
		grpcServer.Options{UnaryInterceptors: []grpc.UnaryServerInterceptor{authcontext.UnaryServerInterceptor(s.codecs...)}},
		s.logger,
	)
}

func (s *Server) startVenueConsumer(ctx context.Context, group *sync.WaitGroup) {
	if len(s.config.KafkaBrokers) == 0 {
		s.logger.Warn("CATALOG_KAFKA_BROKERS is empty; venue projection will not update")
		return
	}
	consumer := kafkaMessaging.NewConsumer(
		platformKafka.Config{Brokers: s.config.KafkaBrokers, ClientID: s.config.KafkaClientID},
		s.config.KafkaGroupID,
		scheduleDomain.NewService(schedulePostgres.NewRepository(s.pool)),
		s.logger,
	)
	group.Add(1)
	go func() {
		defer group.Done()
		consumer.Run(ctx)
	}()
}
