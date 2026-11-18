// Package app composes the Payment process. Business RPCs are reserved by the
// contract and answer Unimplemented until MVP section 5 is built.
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
	paymentConfig "github.com/kainguyen/badminton-hub/be/services/payment/config"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
	"google.golang.org/grpc"
)

// PaymentServer reserves the PaymentService contract.
type PaymentServer struct {
	paymentV1.UnimplementedPaymentServiceServer
}

func Register(server *grpc.Server) {
	paymentV1.RegisterPaymentServiceServer(server, &PaymentServer{})
}

type Server struct {
	config paymentConfig.Config
	pool   *pgxpool.Pool
	codec  *authcontext.Codec
	logger *slog.Logger
}

func NewServer(ctx context.Context, cfg paymentConfig.Config) (*Server, error) {
	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DatabasePingTimeout)
	if err != nil {
		return nil, err
	}
	codec, err := authcontext.NewCodec(cfg.GatewayContextSecret, platformService.UserGateway, platformService.Payment)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &Server{config: cfg, pool: pool, codec: codec, logger: logger.New(platformService.Payment)}, nil
}

func (s *Server) Run(ctx context.Context) error {
	defer s.pool.Close()
	return grpcServer.RunWithOptions(ctx, s.config.GRPCAddr, Register, s.config.ShutdownTimeout,
		grpcServer.Options{UnaryInterceptors: []grpc.UnaryServerInterceptor{s.codec.UnaryServerInterceptor()}}, s.logger)
}
