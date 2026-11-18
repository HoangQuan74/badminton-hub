package config

import (
	"time"

	"github.com/caarlos0/env/v10"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
)

type Config struct {
	GatewayContextSecret string        `env:"CATALOG_GATEWAY_CONTEXT_SECRET,required"`
	S3Enabled            bool          `env:"CATALOG_S3_ENABLED" envDefault:"false"`
	S3Bucket             string        `env:"CATALOG_S3_BUCKET"`
	S3Region             string        `env:"CATALOG_S3_REGION" envDefault:"us-east-1"`
	S3Endpoint           string        `env:"CATALOG_S3_ENDPOINT"`
	S3AccessKey          string        `env:"CATALOG_S3_ACCESS_KEY"`
	S3SecretKey          string        `env:"CATALOG_S3_SECRET_KEY"`
	GRPCAddr             string        `env:"CATALOG_GRPC_ADDR" envDefault:":9094"`
	DatabaseURL          string        `env:"CATALOG_DATABASE_URL,required"`
	ShutdownTimeout      time.Duration `env:"CATALOG_SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DatabasePingTimeout  time.Duration `env:"CATALOG_DATABASE_PING_TIMEOUT" envDefault:"5s"`
	// Optional: Booking signs its own context for GetCourtPlacement/QuotePrice.
	BookingContextSecret string `env:"CATALOG_BOOKING_CONTEXT_SECRET"`
	// Empty brokers disable the venue projection consumer.
	KafkaBrokers  []string `env:"CATALOG_KAFKA_BROKERS" envSeparator:","`
	KafkaClientID string   `env:"CATALOG_KAFKA_CLIENT_ID" envDefault:"badminton-hub-catalog"`
	KafkaGroupID  string   `env:"CATALOG_KAFKA_GROUP_ID" envDefault:"catalog"`
}

func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	if cfg.DatabaseURL == "" {
		return Config{}, catalogException.ErrDatabaseURLRequired
	}
	if len(cfg.GatewayContextSecret) < 32 {
		return Config{}, catalogException.ErrGatewayContextSecretTooShort
	}
	if cfg.BookingContextSecret != "" && (len(cfg.BookingContextSecret) < 32 || cfg.BookingContextSecret == cfg.GatewayContextSecret) {
		return Config{}, catalogException.ErrBookingContextSecretInvalid
	}
	return cfg, nil
}
