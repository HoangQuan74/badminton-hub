package paymentConfig

import (
	"errors"
	"time"

	"github.com/caarlos0/env/v10"
)

var ErrContextSecretTooShort = errors.New("PAYMENT_GATEWAY_CONTEXT_SECRET must contain at least 32 characters")

type Config struct {
	GRPCAddr            string        `env:"PAYMENT_GRPC_ADDR" envDefault:":9096"`
	DatabaseURL         string        `env:"PAYMENT_DATABASE_URL,required"`
	ShutdownTimeout     time.Duration `env:"PAYMENT_SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DatabasePingTimeout time.Duration `env:"PAYMENT_DATABASE_PING_TIMEOUT" envDefault:"5s"`
	// Verifies context the User Gateway signs for Payment.
	GatewayContextSecret string `env:"PAYMENT_GATEWAY_CONTEXT_SECRET,required"`
	// Signs Payment's service context for Booking.GetPayableBooking (MVP section 5).
	BookingContextSecret string `env:"PAYMENT_BOOKING_CONTEXT_SECRET"`
	BookingGRPCTarget    string `env:"PAYMENT_BOOKING_GRPC_TARGET"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	if len(cfg.GatewayContextSecret) < 32 {
		return Config{}, ErrContextSecretTooShort
	}
	return cfg, nil
}
