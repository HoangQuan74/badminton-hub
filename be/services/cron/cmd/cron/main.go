package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	cronConfig "github.com/kainguyen/badminton-hub/be/services/cron/config"
	"github.com/kainguyen/badminton-hub/be/services/cron/internal/app"
)

func main() {
	cfg, err := cronConfig.Load()
	if err != nil {
		slog.Error("cron stopped", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, cfg); err != nil {
		slog.Error("cron stopped", "error", err)
		os.Exit(1)
	}
}
