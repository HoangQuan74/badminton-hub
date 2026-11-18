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
	CatalogContextSecret string        `env:"BOOKING_CATALOG_CONTEXT_SECRET,required"`
	CatalogGRPCTarget    string        `env:"BOOKING_CATALOG_GRPC_TARGET,required"`
	HoldTTL              time.Duration `env:"BOOKING_HOLD_TTL" envDefault:"15m"`
	// Optional service callers: Cron (ExpireHolds) and Payment (payment RPCs).
	CronContextSecret    string `env:"BOOKING_CRON_CONTEXT_SECRET"`
	PaymentContextSecret string `env:"BOOKING_PAYMENT_CONTEXT_SECRET"`
	// Optional: Admin Gateway context for the commission rule RPCs.
	AdminContextSecret string `env:"BOOKING_ADMIN_CONTEXT_SECRET"`
	// Empty brokers disable the relay; events stay pending in the outbox.
	KafkaBrokers       []string      `env:"BOOKING_KAFKA_BROKERS" envSeparator:","`
	KafkaClientID      string        `env:"BOOKING_KAFKA_CLIENT_ID" envDefault:"badminton-hub-booking"`
	OutboxPollInterval time.Duration `env:"BOOKING_OUTBOX_POLL_INTERVAL" envDefault:"1s"`
	OutboxBatchSize    int32         `env:"BOOKING_OUTBOX_BATCH_SIZE" envDefault:"100"`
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
	for _, optional := range []string{cfg.CronContextSecret, cfg.PaymentContextSecret, cfg.AdminContextSecret} {
		if optional != "" && (len(optional) < 32 || optional == cfg.GatewayContextSecret || optional == cfg.CatalogContextSecret) {
			return Config{}, bookingException.ErrContextSecretReused
		}
	}
	if cfg.HoldTTL < time.Minute || cfg.HoldTTL > 30*time.Minute {
		return Config{}, bookingException.ErrHoldTTLInvalid
	}
	return cfg, nil
}
