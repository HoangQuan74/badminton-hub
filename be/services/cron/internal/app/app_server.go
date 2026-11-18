package app

import (
	"context"
	"sync"
	"time"

	"github.com/kainguyen/badminton-hub/be/platform/grpc/authcontext"
	grpcClient "github.com/kainguyen/badminton-hub/be/platform/grpc/client"
	"github.com/kainguyen/badminton-hub/be/platform/logger"
	platformService "github.com/kainguyen/badminton-hub/be/platform/service"
	cronConfig "github.com/kainguyen/badminton-hub/be/services/cron/config"
	"github.com/kainguyen/badminton-hub/be/services/cron/internal/jobs"
	bookingV1 "github.com/kainguyen/badminton-hub/contracts/gen/booking/v1"
	paymentV1 "github.com/kainguyen/badminton-hub/contracts/gen/payment/v1"
)

// bookingClient signs Cron's service context for each call.
type bookingClient struct {
	client  bookingV1.BookingServiceClient
	codec   *authcontext.Codec
	timeout time.Duration
}

func (b *bookingClient) ExpireHolds(ctx context.Context, limit int32) (int32, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	ctx, err := b.codec.OutgoingContext(ctx, platformService.Cron, nil, time.Time{})
	if err != nil {
		return 0, false, err
	}
	response, err := b.client.ExpireHolds(ctx, &bookingV1.ExpireHoldsRequest{Limit: limit})
	if err != nil {
		return 0, false, err
	}
	return response.GetExpired(), response.GetSkipped(), nil
}

// paymentClient signs Cron's service context for Payment.
type paymentClient struct {
	client  paymentV1.PaymentServiceClient
	codec   *authcontext.Codec
	timeout time.Duration
}

func (p *paymentClient) SyncBookingDecisions(ctx context.Context, limit int32) (int32, int32, error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	ctx, err := p.codec.OutgoingContext(ctx, platformService.Cron, nil, time.Time{})
	if err != nil {
		return 0, 0, err
	}
	response, err := p.client.SyncBookingDecisions(ctx, &paymentV1.SyncBookingDecisionsRequest{Limit: limit})
	if err != nil {
		return 0, 0, err
	}
	return response.GetSynced(), response.GetPending(), nil
}

func Run(ctx context.Context, cfg cronConfig.Config) error {
	log := logger.New(platformService.Cron)
	codec, err := authcontext.NewCodec(cfg.BookingContextSecret, platformService.Cron, platformService.Booking)
	if err != nil {
		return err
	}
	connection, err := grpcClient.Dial(ctx, cfg.BookingGRPCTarget, grpcClient.Options{DialTimeout: cfg.DependencyTimeout, ServiceIdentity: platformService.Cron})
	if err != nil {
		return err
	}
	defer func() { _ = connection.Close() }()

	var group sync.WaitGroup
	defer group.Wait()
	if cfg.PaymentGRPCTarget != "" {
		paymentCodec, err := authcontext.NewCodec(cfg.PaymentContextSecret, platformService.Cron, platformService.Payment)
		if err != nil {
			return err
		}
		paymentConnection, err := grpcClient.Dial(ctx, cfg.PaymentGRPCTarget, grpcClient.Options{DialTimeout: cfg.DependencyTimeout, ServiceIdentity: platformService.Cron})
		if err != nil {
			return err
		}
		defer func() { _ = paymentConnection.Close() }()
		syncJob := jobs.NewSyncPaymentDecisions(&paymentClient{client: paymentV1.NewPaymentServiceClient(paymentConnection), codec: paymentCodec, timeout: cfg.DependencyTimeout}, cfg.PaymentSyncBatch, log)
		log.Info("cron started", "job", "sync_payment_decisions", "interval", cfg.PaymentSyncInterval.String())
		group.Add(1)
		go func() {
			defer group.Done()
			syncJob.Run(ctx, cfg.PaymentSyncInterval)
		}()
	}

	job := jobs.NewExpireHolds(&bookingClient{client: bookingV1.NewBookingServiceClient(connection), codec: codec, timeout: cfg.DependencyTimeout}, cfg.HoldExpiryBatch, log)
	log.Info("cron started", "job", "expire_holds", "interval", cfg.HoldExpiryInterval.String())
	job.Run(ctx, cfg.HoldExpiryInterval)
	return nil
}
