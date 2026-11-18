package paymentConfig

import (
	"time"

	"github.com/caarlos0/env/v10"
	paymentException "github.com/kainguyen/badminton-hub/be/services/payment/internal/exception"
)

type Config struct {
	GRPCAddr            string        `env:"PAYMENT_GRPC_ADDR" envDefault:":9096"`
	DatabaseURL         string        `env:"PAYMENT_DATABASE_URL,required"`
	ShutdownTimeout     time.Duration `env:"PAYMENT_SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DatabasePingTimeout time.Duration `env:"PAYMENT_DATABASE_PING_TIMEOUT" envDefault:"5s"`
	DependencyTimeout   time.Duration `env:"PAYMENT_DEPENDENCY_TIMEOUT" envDefault:"3s"`
	// Verifies context the User Gateway signs for Payment.
	GatewayContextSecret string `env:"PAYMENT_GATEWAY_CONTEXT_SECRET,required"`
	// Signs Payment's service context for Booking; Booking verifies it with
	// BOOKING_PAYMENT_CONTEXT_SECRET.
	BookingContextSecret string `env:"PAYMENT_BOOKING_CONTEXT_SECRET,required"`
	BookingGRPCTarget    string `env:"PAYMENT_BOOKING_GRPC_TARGET,required"`
	// Optional: verifies Cron's context for SyncBookingDecisions.
	CronContextSecret string `env:"PAYMENT_CRON_CONTEXT_SECRET"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	if len(cfg.GatewayContextSecret) < 32 || len(cfg.BookingContextSecret) < 32 || (cfg.CronContextSecret != "" && len(cfg.CronContextSecret) < 32) {
		return Config{}, paymentException.ErrContextSecretTooShort
	}
	if cfg.GatewayContextSecret == cfg.BookingContextSecret || cfg.CronContextSecret == cfg.GatewayContextSecret || cfg.CronContextSecret == cfg.BookingContextSecret {
		return Config{}, paymentException.ErrContextSecretReused
	}
	return cfg, nil
}
