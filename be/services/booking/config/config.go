package bookingConfig

import (
	"time"

	"github.com/caarlos0/env/v10"
	bookingException "github.com/kainguyen/badminton-hub/be/services/booking/internal/exception"
)

type Config struct {
	GRPCAddr            string        `env:"BOOKING_GRPC_ADDR" envDefault:":9095"`
	DatabaseURL         string        `env:"BOOKING_DATABASE_URL,required"`
	ShutdownTimeout     time.Duration `env:"BOOKING_SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DatabasePingTimeout time.Duration `env:"BOOKING_DATABASE_PING_TIMEOUT" envDefault:"5s"`
	DependencyTimeout   time.Duration `env:"BOOKING_DEPENDENCY_TIMEOUT" envDefault:"3s"`
	// Verifies context the User Gateway signs for Booking.
	GatewayContextSecret string `env:"BOOKING_GATEWAY_CONTEXT_SECRET,required"`
	// Signs Booking's service context for Catalog; Catalog verifies it with
	// CATALOG_BOOKING_CONTEXT_SECRET.
	CatalogContextSecret string `env:"BOOKING_CATALOG_CONTEXT_SECRET,required"`
	CatalogGRPCTarget    string `env:"BOOKING_CATALOG_GRPC_TARGET,required"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	if len(cfg.GatewayContextSecret) < 32 || len(cfg.CatalogContextSecret) < 32 {
		return Config{}, bookingException.ErrContextSecretTooShort
	}
	if cfg.GatewayContextSecret == cfg.CatalogContextSecret {
		return Config{}, bookingException.ErrContextSecretReused
	}
	return cfg, nil
}
