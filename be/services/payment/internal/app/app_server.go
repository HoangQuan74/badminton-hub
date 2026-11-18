// Package app composes the Payment process.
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
	paymentConfig "github.com/kainguyen/badminton-hub/be/services/payment/config"
	bookingClient "github.com/kainguyen/badminton-hub/be/services/payment/internal/client/booking"
	"github.com/kainguyen/badminton-hub/be/services/payment/internal/constant"
	paymentDomain "github.com/kainguyen/badminton-hub/be/services/payment/internal/domain/payment"
	paymentPostgres "github.com/kainguyen/badminton-hub/be/services/payment/internal/repository/postgres/payment"
	grpcHelper "github.com/kainguyen/badminton-hub/be/services/payment/internal/transport/grpc/helper"
	paymentGRPC "github.com/kainguyen/badminton-hub/be/services/payment/internal/transport/grpc/payment"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
	"google.golang.org/grpc"
)

type Server struct {
	config  paymentConfig.Config
	pool    *pgxpool.Pool
	booking *grpc.ClientConn
	logger  *slog.Logger
}

func NewServer(ctx context.Context, cfg paymentConfig.Config) (*Server, error) {
	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DatabasePingTimeout)
	if err != nil {
		return nil, err
	}
	// Non-blocking dial: Booking outages fail individual requests, not startup.
	booking, err := grpcClient.Dial(ctx, cfg.BookingGRPCTarget, grpcClient.Options{DialTimeout: cfg.DependencyTimeout, ServiceIdentity: platformService.Payment})
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &Server{config: cfg, pool: pool, booking: booking, logger: logger.New(platformService.Payment)}, nil
}

func (s *Server) Run(ctx context.Context) error {
	defer s.pool.Close()
	defer func() { _ = s.booking.Close() }()

	bookingCodec, err := authcontext.NewCodec(s.config.BookingContextSecret, platformService.Payment, platformService.Booking)
	if err != nil {
		return err
	}
	gateway, err := authcontext.NewCodec(s.config.GatewayContextSecret, platformService.UserGateway, platformService.Payment)
	if err != nil {
		return err
	}
	codecs := []*authcontext.Codec{gateway}
	if s.config.CronContextSecret != "" {
		cron, err := authcontext.NewCodec(s.config.CronContextSecret, platformService.Cron, platformService.Payment)
		if err != nil {
			return err
		}
		codecs = append(codecs, cron)
	}

	bookings := bookingClient.New(bookingV1.NewBookingServiceClient(s.booking), bookingCodec, s.config.DependencyTimeout)
	service := paymentDomain.NewService(paymentPostgres.NewRepository(s.pool), bookings, uuid.NewString)
	server := paymentGRPC.NewPaymentServer(service, grpcHelper.NewAuthorizer())

	return grpcServer.RunWithOptions(ctx, s.config.GRPCAddr, func(registrar *grpc.Server) {
		paymentV1.RegisterPaymentServiceServer(registrar, server)
	}, s.config.ShutdownTimeout, grpcServer.Options{
		UnaryInterceptors: []grpc.UnaryServerInterceptor{authcontext.UnaryServerInterceptor(codecs...)},
		// Evidence and QR images are up to 5 MiB, above gRPC's 4 MiB default.
		MaxRecvMsgSize: constant.MaxMessageBytes,
		MaxSendMsgSize: constant.MaxMessageBytes,
	}, s.logger)
}
