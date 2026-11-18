package userConfig

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v10"
	signedToken "github.com/kainguyen/badminton-hub/be/platform/security/token"
)

type Config struct {
	JWTSecret            string        `env:"USER_GATEWAY_JWT_SECRET,required"`
	CatalogContextSecret string        `env:"USER_GATEWAY_CATALOG_CONTEXT_SECRET,required"`
	IdentityGRPCTarget   string        `env:"USER_GATEWAY_IDENTITY_GRPC_TARGET" envDefault:"127.0.0.1:9091"`
	CatalogGRPCTarget    string        `env:"USER_GATEWAY_CATALOG_GRPC_TARGET" envDefault:"127.0.0.1:9094"`
	BookingContextSecret string        `env:"USER_GATEWAY_BOOKING_CONTEXT_SECRET"`
	BookingGRPCTarget    string        `env:"USER_GATEWAY_BOOKING_GRPC_TARGET" envDefault:"127.0.0.1:9095"`
	PaymentContextSecret string        `env:"USER_GATEWAY_PAYMENT_CONTEXT_SECRET"`
	PaymentGRPCTarget    string        `env:"USER_GATEWAY_PAYMENT_GRPC_TARGET" envDefault:"127.0.0.1:9096"`
	Address              string        `env:"USER_GATEWAY_HTTP_ADDR" envDefault:":8081"`
	CORSAllowedOrigins   string        `env:"USER_GATEWAY_CORS_ALLOWED_ORIGINS" envDefault:"http://localhost:3000,http://localhost:5173,http://localhost:5174,http://localhost:5175,http://127.0.0.1:3000,http://127.0.0.1:5173,http://127.0.0.1:5174,http://127.0.0.1:5175"`
	ShutdownTimeout      time.Duration `env:"USER_GATEWAY_SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DependencyTimeout    time.Duration `env:"USER_GATEWAY_DEPENDENCY_TIMEOUT" envDefault:"5s"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, fmt.Errorf("USER_GATEWAY_JWT_SECRET: %w", signedToken.ErrSecretTooShort)
	}
	if len(cfg.CatalogContextSecret) < 32 {
		return Config{}, fmt.Errorf("USER_GATEWAY_CATALOG_CONTEXT_SECRET: %w", signedToken.ErrSecretTooShort)
	}
	if cfg.BookingContextSecret != "" && len(cfg.BookingContextSecret) < 32 {
		return Config{}, fmt.Errorf("USER_GATEWAY_BOOKING_CONTEXT_SECRET: %w", signedToken.ErrSecretTooShort)
	}
	if cfg.PaymentContextSecret != "" && len(cfg.PaymentContextSecret) < 32 {
		return Config{}, fmt.Errorf("USER_GATEWAY_PAYMENT_CONTEXT_SECRET: %w", signedToken.ErrSecretTooShort)
	}
	return cfg, nil
}
