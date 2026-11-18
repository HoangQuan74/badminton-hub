package app

import (
	"context"
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/platform/database"
	grpcServer "github.com/kainguyen/badminton-hub/be/platform/grpc/server"
	platformKafka "github.com/kainguyen/badminton-hub/be/platform/kafka"
	"github.com/kainguyen/badminton-hub/be/platform/logger"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	identityConfig "github.com/kainguyen/badminton-hub/be/services/identity/config"
	"github.com/kainguyen/badminton-hub/be/services/identity/internal/domain/outbox"
	kafkaMessaging "github.com/kainguyen/badminton-hub/be/services/identity/internal/messaging/kafka"
	outboxPostgres "github.com/kainguyen/badminton-hub/be/services/identity/internal/repository/postgres/outbox"
)

type Server struct {
	config identityConfig.Config
	pool   *pgxpool.Pool
	logger *slog.Logger
}

func NewServer(ctx context.Context, cfg identityConfig.Config) (*Server, error) {
	// Open service-owned storage before accepting requests.
	pool, err := database.Open(
		ctx,
		cfg.DatabaseURL,
		cfg.DatabasePingTimeout,
	)
	if err != nil {
		return nil, err
	}

	return &Server{
		config: cfg,
		pool:   pool,
		logger: logger.New(platformService.Identity),
	}, nil
}

func (s *Server) Run(ctx context.Context) error {
	// Release storage after the transport and the outbox relay have stopped.
	defer s.pool.Close()

	relayCtx, stopRelay := context.WithCancel(ctx)
	var relays sync.WaitGroup
	defer func() {
		stopRelay()
		relays.Wait()
	}()
	s.startOutboxRelay(relayCtx, &relays)

	return grpcServer.Run(
		ctx,
		s.config.GRPCAddr,
		RegisterGRPCServices(s.config, s.pool),
		s.config.ShutdownTimeout,
		s.logger,
	)
}

func (s *Server) startOutboxRelay(ctx context.Context, group *sync.WaitGroup) {
	if len(s.config.KafkaBrokers) == 0 {
		s.logger.Warn("IDENTITY_KAFKA_BROKERS is empty; outbox events stay pending")
		return
	}

	publisher := kafkaMessaging.NewPublisher(platformKafka.Config{
		Brokers:  s.config.KafkaBrokers,
		ClientID: s.config.KafkaClientID,
	})
	relay := outbox.NewRelay(
		outboxPostgres.NewRepository(s.pool),
		publisher,
		s.config.OutboxBatchSize,
		s.config.OutboxPollInterval,
		s.logger,
	)

	group.Add(1)
	go func() {
		defer group.Done()
		defer func() { _ = publisher.Close() }()
		relay.Run(ctx)
	}()
}
