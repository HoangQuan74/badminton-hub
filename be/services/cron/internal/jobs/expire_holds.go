// Package jobs contains scheduled commands. Each job calls the owning service;
// Cron keeps no business state.
package jobs

import (
	"context"
	"log/slog"
	"time"
)

// HoldExpirer is Booking's ExpireHolds command. Booking takes the job lock and
// expires rows with SKIP LOCKED, so overlapping runs are harmless.
type HoldExpirer interface {
	ExpireHolds(ctx context.Context, limit int32) (expired int32, skipped bool, err error)
}

type ExpireHolds struct {
	booking HoldExpirer
	batch   int32
	logger  *slog.Logger
}

func NewExpireHolds(booking HoldExpirer, batch int32, logger *slog.Logger) *ExpireHolds {
	if batch <= 0 {
		batch = 200
	}
	return &ExpireHolds{booking: booking, batch: batch, logger: logger}
}

// RunOnce drains overdue holds batch by batch.
func (j *ExpireHolds) RunOnce(ctx context.Context) (int32, error) {
	var total int32
	for {
		expired, skipped, err := j.booking.ExpireHolds(ctx, j.batch)
		total += expired
		if err != nil || skipped || expired < j.batch {
			return total, err
		}
	}
}

// Run executes the job every interval until ctx ends.
func (j *ExpireHolds) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		expired, err := j.RunOnce(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			j.logger.Warn("expire holds failed; retrying next tick", "error", err)
		case expired > 0:
			j.logger.Info("holds expired", "count", expired)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
