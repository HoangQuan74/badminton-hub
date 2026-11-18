package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	bookingConfig "github.com/kainguyen/badminton-hub/be/services/booking/config"
	"github.com/kainguyen/badminton-hub/be/services/booking/internal/app"
)

func main() {
	if err := run(); err != nil {
		slog.Error("booking stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := bookingConfig.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	server, err := app.NewServer(ctx, cfg)
	if err != nil {
		return err
	}
	return server.Run(ctx)
}
