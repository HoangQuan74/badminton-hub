package cronConfig

import (
	"errors"
	"time"

	"github.com/caarlos0/env/v10"
)

var ErrContextSecretTooShort = errors.New("CRON_BOOKING_CONTEXT_SECRET must contain at least 32 characters")

type Config struct {
	BookingGRPCTarget    string        `env:"CRON_BOOKING_GRPC_TARGET,required"`
	BookingContextSecret string        `env:"CRON_BOOKING_CONTEXT_SECRET,required"`
	HoldExpiryInterval   time.Duration `env:"CRON_HOLD_EXPIRY_INTERVAL" envDefault:"30s"`
	HoldExpiryBatch      int32         `env:"CRON_HOLD_EXPIRY_BATCH" envDefault:"200"`
	DependencyTimeout    time.Duration `env:"CRON_DEPENDENCY_TIMEOUT" envDefault:"5s"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	if len(cfg.BookingContextSecret) < 32 {
		return Config{}, ErrContextSecretTooShort
	}
	return cfg, nil
}
