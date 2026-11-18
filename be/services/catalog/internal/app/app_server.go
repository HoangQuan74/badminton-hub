package app

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kainguyen/badminton-hub/be/platform/database"
	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	grpcServer "github.com/kainguyen/badminton-hub/be/platform/grpc/server"
	"github.com/kainguyen/badminton-hub/be/platform/logger"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	catalogConfig "github.com/kainguyen/badminton-hub/be/services/catalog/config"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	readinessPostgres "github.com/kainguyen/badminton-hub/be/services/catalog/internal/repository/postgres/readiness"
	"google.golang.org/grpc"
)

type Server struct {
	config         catalogConfig.Config
	pool           *pgxpool.Pool
	register       grpcServer.Register
	authentication *authcontext.Codec
	logger         *slog.Logger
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

	authentication, err := authcontext.NewCodec(cfg.GatewayContextSecret, platformService.UserGateway, platformService.Catalog)
	if err != nil {
		pool.Close()
		return nil, err
	}

	return &Server{
		config:         cfg,
		pool:           pool,
		register:       register,
		authentication: authentication,
		logger:         logger.New(platformService.Catalog),
	}, nil
}

func (s *Server) Run(ctx context.Context) error {
	defer s.pool.Close()
	return grpcServer.RunWithOptions(
		ctx,
		s.config.GRPCAddr,
		s.register,
		s.config.ShutdownTimeout,
		grpcServer.Options{UnaryInterceptors: []grpc.UnaryServerInterceptor{s.authentication.UnaryServerInterceptor()}},
		s.logger,
	)
}
