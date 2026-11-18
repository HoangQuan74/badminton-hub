package cronConfig

import (
	"errors"
	"time"

	"github.com/caarlos0/env/v10"
)

var (
	ErrContextSecretTooShort = errors.New("CRON_*_CONTEXT_SECRET values must contain at least 32 characters")
	ErrContextSecretReused   = errors.New("CRON_BOOKING_CONTEXT_SECRET and CRON_PAYMENT_CONTEXT_SECRET must differ")
	ErrPaymentConfigPartial  = errors.New("CRON_PAYMENT_GRPC_TARGET and CRON_PAYMENT_CONTEXT_SECRET must be set together")
)

type Config struct {
	BookingGRPCTarget    string        `env:"CRON_BOOKING_GRPC_TARGET,required"`
	BookingContextSecret string        `env:"CRON_BOOKING_CONTEXT_SECRET,required"`
	HoldExpiryInterval   time.Duration `env:"CRON_HOLD_EXPIRY_INTERVAL" envDefault:"30s"`
	HoldExpiryBatch      int32         `env:"CRON_HOLD_EXPIRY_BATCH" envDefault:"200"`
	DependencyTimeout    time.Duration `env:"CRON_DEPENDENCY_TIMEOUT" envDefault:"5s"`
	// Optional: retries payment decisions Booking has not acknowledged.
	PaymentGRPCTarget    string        `env:"CRON_PAYMENT_GRPC_TARGET"`
	PaymentContextSecret string        `env:"CRON_PAYMENT_CONTEXT_SECRET"`
	PaymentSyncInterval  time.Duration `env:"CRON_PAYMENT_SYNC_INTERVAL" envDefault:"30s"`
	PaymentSyncBatch     int32         `env:"CRON_PAYMENT_SYNC_BATCH" envDefault:"50"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	if len(cfg.BookingContextSecret) < 32 {
		return Config{}, ErrContextSecretTooShort
	}
	if (cfg.PaymentGRPCTarget == "") != (cfg.PaymentContextSecret == "") {
		return Config{}, ErrPaymentConfigPartial
	}
	if cfg.PaymentContextSecret != "" && len(cfg.PaymentContextSecret) < 32 {
		return Config{}, ErrContextSecretTooShort
	}
	if cfg.PaymentContextSecret == cfg.BookingContextSecret {
		return Config{}, ErrContextSecretReused
	}
	return cfg, nil
}
