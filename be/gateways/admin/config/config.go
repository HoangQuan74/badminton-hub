package config

import (
	"errors"
	"fmt"
	"time"

	"github.com/caarlos0/env/v10"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
)

type Config struct {
	IdentityGRPCTarget string        `env:"ADMIN_GATEWAY_IDENTITY_GRPC_TARGET" envDefault:"127.0.0.1:9091"`
	Address            string        `env:"ADMIN_GATEWAY_HTTP_ADDR" envDefault:":8082"`
	CORSAllowedOrigins string        `env:"ADMIN_GATEWAY_CORS_ALLOWED_ORIGINS" envDefault:"http://localhost:3000,http://localhost:5173,http://localhost:5174,http://localhost:5175,http://127.0.0.1:3000,http://127.0.0.1:5173,http://127.0.0.1:5174,http://127.0.0.1:5175"`
	ShutdownTimeout    time.Duration `env:"ADMIN_GATEWAY_SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DependencyTimeout  time.Duration `env:"ADMIN_GATEWAY_DEPENDENCY_TIMEOUT" envDefault:"5s"`
	// Booking routes (commission rules) are enabled when the Booking context
	// secret is set. The Gateway then verifies admin access tokens itself with
	// the Identity JWT secret and signs a short-lived context for Booking,
	// which verifies it with BOOKING_ADMIN_CONTEXT_SECRET.
	JWTSecret            string `env:"ADMIN_GATEWAY_JWT_SECRET"`
	BookingContextSecret string `env:"ADMIN_GATEWAY_BOOKING_CONTEXT_SECRET"`
	BookingGRPCTarget    string `env:"ADMIN_GATEWAY_BOOKING_GRPC_TARGET" envDefault:"127.0.0.1:9095"`
}

var ErrBookingNeedsJWTSecret = errors.New("ADMIN_GATEWAY_JWT_SECRET is required when ADMIN_GATEWAY_BOOKING_CONTEXT_SECRET is set")

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, cfg.Validate()
}

// Validate checks the optional Booking integration settings.
func (cfg Config) Validate() error {
	if cfg.BookingContextSecret == "" {
		return nil
	}
	if len(cfg.BookingContextSecret) < 32 {
		return fmt.Errorf("ADMIN_GATEWAY_BOOKING_CONTEXT_SECRET: %w", signedToken.ErrSecretTooShort)
	}
	if cfg.JWTSecret == "" {
		return ErrBookingNeedsJWTSecret
	}
	if len(cfg.JWTSecret) < 32 {
		return fmt.Errorf("ADMIN_GATEWAY_JWT_SECRET: %w", signedToken.ErrSecretTooShort)
	}
	return nil
}
